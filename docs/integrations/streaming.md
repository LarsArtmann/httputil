# Streaming responses: SSE, long-lived bodies and what each middleware does to them

A streaming response sends bytes before the handler returns and stays open for
minutes or days. Most HTTP middleware assumes the opposite, so this page
answers one question per middleware: is it safe on a streaming route?

Every row below is either executed by a test in this repository
(`streaming_guide_test.go`, named in the row) or restates the middleware's
own documented behavior. Rows without one of those bases are marked
**UNVERIFIED**; there are none today.

## The chain

Use the [streaming recipe](../../README.md#server-sent-events-and-other-long-lived-responses)
from the README. It is a godoc example that `go test` executes. The three
decisions behind it:

1. **No `Timeout`.** The deadline cancels the request context, and a handler
   that honors the context stops there. If a route must never run longer
   than N seconds, it is not a streaming route.
2. **`WriteTimeout: 0` on the server.** `DefaultServerConfig()` sets
   `WriteTimeout` to 30 seconds, so an idle SSE connection is closed after
   30 seconds no matter what the middleware does.
3. **`text/event-stream` stays out of compression**, so every event uses the
   same wire format.

```go
server := httputil.DefaultServerConfig()
server.WriteTimeout = 0 // the default, 30s, would cut the stream

cors := httputil.DefaultCORSConfig()
cors.AllowAllOrigins = false
cors.AllowedOrigins = []string{"https://app.example.com"}

compression := httputil.DefaultCompressionConfig()
compression.IncompressibleTypes = append(httputil.DefaultIncompressibleTypes(), "text/event-stream")

stack := httputil.NewMiddlewareStack()
stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger))
stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig()))
stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger))
stack.Add(httputil.MiddlewareSecurityHeaders, httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()))
stack.Add(httputil.MiddlewareCORS, httputil.CORS(cors))
stack.Add(httputil.MiddlewareCompression, httputil.Compression(compression))
```

The handler flushes after every event; `Flush` is forwarded through every
writer wrapper in the chain:

```go
func events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-nextEvent():
			fmt.Fprintf(w, "data: %s\n\n", event)
			w.(http.Flusher).Flush()
		}
	}
}
```

Always select on `r.Context().Done()`. The client disconnecting is the only
clean way a stream ends, and a handler blocked on a channel never notices it.

## Verdict per middleware

| Middleware                                       | On a streaming route                                    | Why                                                                                                                                                                                                                               | Basis                                                                                                                                                                       |
| ------------------------------------------------ | ------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Recovery`                                       | Safe                                                    | Keeps the chain valid; after the first flush a recovered panic can no longer replace the body, and the write error is discarded by design                                                                                         | `Recovery` godoc                                                                                                                                                            |
| `RequestID`                                      | Safe                                                    | Sets its header before the handler runs                                                                                                                                                                                           | `RequestID` godoc                                                                                                                                                           |
| `Logging`                                        | Safe                                                    | Wraps the writer in a `ResponseRecorder` that forwards `Flush` (and `Unwrap`/`FlushError`, so `http.ResponseController` keeps working); the log line is written when the handler returns, so it carries the whole stream duration | `TestStreamingGuide_LoggingChainDeliversEvents`                                                                                                                             |
| `Timeout`                                        | Do not use                                              | Cancels the request context at the deadline; a context-honoring handler ends the stream there                                                                                                                                     | `Timeout` godoc                                                                                                                                                             |
| `SecurityHeaders`, `Nonce`, `CORS`               | Safe                                                    | They only touch headers, before the handler runs                                                                                                                                                                                  | `SecurityHeaders`, `Nonce` and `CORS` godoc                                                                                                                                 |
| `KeyedRateLimiterMiddleware`                     | Safe                                                    | Decides before the handler runs; a rejected request never starts a stream                                                                                                                                                         | `KeyedRateLimiterMiddleware` godoc                                                                                                                                          |
| `Decompression`, `MaxBodySize`, `CSRFMiddleware` | Not relevant                                            | They read the request, not the response                                                                                                                                                                                           | their godoc                                                                                                                                                                 |
| `Compression`                                    | Works; exclude the content type to keep one wire format | A flushed event arrives at once, compressed or not. An event below `MinSize` (512 bytes by default) goes out uncompressed; a larger one is gzipped                                                                                | `TestStreamingGuide_LargeEventIsCompressedAndArrivesOnFlush`, `TestStreamingGuide_SmallEventPassesUncompressed`, `TestStreamingGuide_ExcludedContentTypePassesUncompressed` |
| `servertiming.ServerTimingMiddleware`            | Works with one limit                                    | The header is stamped when the response commits, so a metric recorded after the first write does not reach the client; record before the first flush                                                                              | the `server_timing` README, "The One Gotcha: Measure Before You Write"                                                                                                      |
| `etag.New` (go-etag)                             | Exclude the route                                       | It buffers GET and HEAD bodies to hash them; a stream never finishes buffering                                                                                                                                                    | go-etag: `Skip` excludes a request from buffering (see the [ETag section](../../README.md#etag--conditional-requests))                                                      |
| `Server` with the default config                 | Set `WriteTimeout` to `0`                               | The default of 30 seconds closes the connection mid-stream                                                                                                                                                                        | `TestStreamingGuide_DefaultWriteTimeoutIsThirtySeconds`                                                                                                                     |

About `Compression`: `text/event-stream` is not in `DefaultIncompressibleTypes()`,
so a stream with large events is compressed by default. That works, because
the compression writer forwards `Flush` and the gzip reader in the browser
delivers each flushed block. Adding the content type is a choice, not a fix:
it saves the CPU and keeps small and large events on the same wire format.
One proxy fact, from the primary documentation (nginx `ngx_http_proxy_module`,
read 2026-11-27): `proxy_buffering` is `on` by default, and an
`X-Accel-Buffering: no` response header turns it off for that response.
Caddy's `reverse_proxy` flushes immediately when the response Content-Type
is `text/event-stream` (Caddy docs, read 2026-11-27).

## Checklist

- [ ] No `Timeout` on the route.
- [ ] `ServerConfig.WriteTimeout` is `0` on the server that streams.
- [ ] The handler selects on `r.Context().Done()`.
- [ ] `Content-Type: text/event-stream` is set before the first write.
- [ ] `Flush` is called after every event.
- [ ] `Compression` either has `text/event-stream` in `IncompressibleTypes`, or you accept mixed encodings.
- [ ] The route is excluded from `etag.New` through its `Skip` option.
- [ ] Server-Timing metrics that must reach the client are recorded before the first flush.
