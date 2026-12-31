# httputil

[![Go Reference](https://pkg.go.dev/badge/github.com/larsartmann/httputil.svg)](https://pkg.go.dev/github.com/larsartmann/httputil)
[![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8)](https://go.dev)
![Coverage](https://img.shields.io/badge/coverage-98.3%25-green)
![govulncheck](https://img.shields.io/badge/govulncheck-clean-brightgreen)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Every Go HTTP service needs the same pieces before its first route: panic recovery, request IDs, structured logging, a timeout and security headers. httputil gives them to you in one import, with configs validated at construction and every middleware checked by a behavioral spec suite. Around that core it ships the browser-facing set as opt-in middleware: CORS, CSRF protection, CSP nonces, rate limiting, response compression, request decompression with bomb protection, body-size limits, ETag conditional requests (via go-etag), content-language negotiation, health checks and graceful shutdown. Utility primitives such as client IP extraction, response recording and middleware chaining round it off, and three stdlib-only companions cover W3C Server-Timing, a self-describing `/endpoints` route listing and the `httpspec` test suite.

Start with a [recipe by service shape](#recipes-by-service-shape); it is a complete, tested chain you can copy.

## Contents

- [Who it is for](#who-it-is-for)
- [Why httputil](#why-httputil)
- [Modules and dependencies](#modules-and-dependencies)
- [Install](#install)
- [Quick Start](#quick-start)
- [Recipes by service shape](#recipes-by-service-shape)
- [Before you hand-roll](#before-you-hand-roll)
- [Not included](#not-included)
- [Production checklist](#production-checklist)
- Features: [CORS Middleware](#cors-middleware), [Client IP Extraction](#client-ip-extraction), [Response Recording](#response-recording), [Middleware Chaining](#middleware-chaining), [Behavioral Spec Suite](#behavioral-spec-suite), [Security Headers](#security-headers), [CSP Nonce](#csp-nonce), [Request ID](#request-id), [Panic Recovery](#panic-recovery), [Request Timeout](#request-timeout), [Structured Logging](#structured-logging), [Response Compression](#response-compression), [Request Body Decompression](#request-body-decompression), [ETag / Conditional Requests](#etag--conditional-requests), [HTTP Server](#http-server), [Health Checks](#health-checks), [CSRF Protection](#csrf-protection), [Server-Timing](#server-timing), [Endpoints Listing](#endpoints-listing), [Rate Limiting](#rate-limiting), [Content Language Negotiation](#content-language-negotiation), [Error Classification](#error-classification)
- [What's new since your pin](#whats-new-since-your-pin)
- [API](#api)
- [Handling errors from httputil](#handling-errors-from-httputil)
- [Design](#design)
- [Quality Gates](#quality-gates)
- [Development](#development)

## Who it is for

Use httputil when you run a `net/http` server and want the standard pieces without adopting a framework:

- A JSON API, a server-rendered or HTMX application, or an internal service on `http.ServeMux` or any router built on `http.Handler`. Every middleware has the signature `func(http.Handler) http.Handler`.
- A loopback tool, daemon or job with a local HTTP endpoint. The [loopback recipe](#loopback-tool-daemon-or-internal-job) is five lines of middleware.
- A team that wants misconfiguration caught at startup: every config has `Validate()`, every error is classified, and the API is frozen by an `apidiff` gate.
- An agent writing a service from scratch: the [recipes](#recipes-by-service-shape) are executed examples, and the [production checklist](#production-checklist) names the known traps.

Do not use it when:

- The project has no `net/http` server: a CLI, a library, a worker. Nothing here applies.
- The project only makes outgoing requests. httputil is server-side; it has no `http.Client` or `RoundTripper` helpers.
- The service already runs on [go-appkit](https://github.com/LarsArtmann/go-appkit). Its preset installs the core chain (Recovery, RequestID, Logging, Timeout, SecurityHeaders) for you; add only what is missing through `ServiceConfig.ExtraMiddlewares`, and do not add the core chain a second time.

The name is unrelated to Go's standard `net/http/httputil` package; this module lives at `github.com/larsartmann/httputil`.

## Why httputil

Four claims, each backed by something you can check in this repository:

- **Misconfiguration is caught before traffic.** Every config has `Validate()`, and the errors carry a code, a family and a fix (`cors.credentials_with_wildcard_origin`, Rejection). See [Handling errors](#handling-errors-from-httputil).
- **The chain is tested as a chain.** `httpspec.Run(t, handler)` runs 19 standard specs against your composed handler, and the four [recipes](#recipes-by-service-shape) are examples that `go test` executes.
- **The security-critical pieces are included, not left to you.** CSRF (nosurf), CSP nonces, trusted-proxy client IP, decompression bomb protection and body limits ship in the one import.
- **The v1 surface is frozen mechanically.** An `apidiff` gate compares every push against the released export data ([stability contract](docs/v1-stability.md)), and response-transforming middleware carries round-trip fuzz invariants.

How it compares, from each project's own README (read 2026-11-27; cells not stated there are left out):

| Need                                         | Standard library `net/http`       | `go-chi/chi` (`chi/middleware`)                                 | httputil                                                                  |
| -------------------------------------------- | --------------------------------- | --------------------------------------------------------------- | ------------------------------------------------------------------------- |
| Middleware signature                         | `func(http.Handler) http.Handler` | Same, "100% compatible with net/http"                           | Same                                                                      |
| Router                                       | `http.ServeMux`                   | Pattern router (chi's core)                                     | None; use `http.ServeMux` or any router                                   |
| Panic recovery, request ID, timeout, logging | Hand-write                        | `Recoverer`, `RequestID`, `Timeout`, `Logger`                   | `Recovery`, `RequestID`, `Timeout`, `Logging`                             |
| Response compression                         | Hand-write                        | `Compress` (gzip)                                               | `Compression` (gzip and deflate, q-value negotiation, pluggable encoders) |
| Rate limiting                                | Hand-write                        | `Throttle`: a ceiling on concurrent requests                    | `KeyedRateLimiterMiddleware`: per-key budget with `Retry-After`           |
| Client IP behind a proxy                     | Hand-write                        | `ClientIPFromXFF` and related; `RealIP` deprecated as spoofable | `ClientIP`, plus `ParseTrustedProxies` for decisions                      |
| CORS                                         | Hand-write                        | Not listed in its middleware table                              | `CORS` with preflights and a validated config                             |
| CSRF protection                              | Hand-write                        | Not listed                                                      | `CSRFMiddleware` (nosurf) with HTMX helpers                               |
| Security headers, CSP nonce                  | Hand-write                        | Not listed                                                      | `SecurityHeaders`, `Nonce`                                                |
| Request decompression, body size limit       | Hand-write                        | `AllowContentType`; no decompression                            | `Decompression` with bomb protection, `MaxBodySize`                       |
| Health endpoints                             | Hand-write                        | `Heartbeat`                                                     | `/health`, `/health/live`, `/health/ready` with a readiness probe         |
| Server lifecycle with graceful shutdown      | Hand-write                        | Not listed                                                      | `NewServer`, `Shutdown`                                                   |
| Behavioral spec suite for your tests         | None                              | None listed                                                     | `httpspec.Run` (19 standard and 15 opt-in specs)                          |
| Config validation with classified errors     | None                              | None listed                                                     | `Validate()` on every config, typed error codes                           |
| Dependencies                                 | None                              | "No external dependencies"                                      | Four (see below)                                                          |

Choose chi when you want its router. Choose httputil when you want the browser-facing and safety pieces next to the standard `ServeMux`, or next to any router; the two compose, since both use the standard middleware signature.

## Modules and dependencies

| Import path                                     | What it gives you                                               | Third-party code it compiles                                                         | Stability                                  |
| ----------------------------------------------- | --------------------------------------------------------------- | ------------------------------------------------------------------------------------ | ------------------------------------------ |
| `github.com/larsartmann/httputil`               | The middleware, server lifecycle, health and utility primitives | `justinas/nosurf`, `go-error-family`, `go-etag`, `golang.org/x/time`                 | v1, frozen by the `apidiff` gate           |
| `github.com/larsartmann/httputil/httpspec`      | The behavioral spec suite for your own tests                    | None in its own code (standard library only), but it is a package of the root module | v1, part of the root module                |
| `github.com/larsartmann/httputil/server_timing` | W3C `Server-Timing` header instrumentation                      | None (its own module)                                                                | v1, frozen by the `apidiff` gate           |
| `github.com/larsartmann/httputil/endpoints`     | Route registration plus a content-negotiated `GET /endpoints`   | None (its own module)                                                                | v0.x: breaking changes ship as minor bumps |

Minimal footprint: four dependencies (`go-error-family` + `go-etag` same-author, `golang.org/x/time`, `justinas/nosurf`). Everything runs on the standard library's `net/http`; no router, no framework. A fifth line in `go.mod` is this repository's own `server_timing` module, imported only by tests, examples and a doc-check script. Because `httpspec` is a package of the root module, importing it alone still puts the four root requirements into your `go.mod`; `server_timing` and `endpoints` are separate modules and add none of them.

Go 1.27+ (the `go` directive requires 1.27.1+ since go-etag v0.5.0).

## Install

```bash
go get github.com/larsartmann/httputil
```

Build with Go 1.27.4 or later. Earlier 1.27 patch releases carry GO-2026-6859 / CVE-2026-97054 in `http.MaxBytesReader`, which `MaxBodySize` wraps.

## Quick Start

```go
package main

import (
    "log/slog"
    "net/http"
    "time"

    "github.com/larsartmann/httputil"
)

func main() {
    mux := http.NewServeMux()
    mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        requestID, _ := httputil.RequestIDFromContext(r.Context())
        slog.Info("handled", "path", r.URL.Path, "request_id", requestID)
        w.WriteHeader(http.StatusOK)
    })

    handler := httputil.Chain(
        mux,
        httputil.Recovery(slog.Default()),
        httputil.RequestID(httputil.DefaultRequestIDConfig()),
        httputil.Logging(slog.Default()),
        httputil.Timeout(30 * time.Second),
        httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()),
        httputil.CORS(httputil.DefaultCORSConfig()),
    )

    http.ListenAndServe(":8080", handler)
}
```

`RequestID` comes before `Logging` so the log line carries `request_id`. For a complete chain for your kind of service, start from the [recipes by service shape](#recipes-by-service-shape).

### Recipes by service shape

Each recipe below is a complete middleware chain. They are godoc examples (`Example_recipes_*`) that `go test` executes: every chain passes `MiddlewareStack.Validate()` and its log line carries `request_id`. A test pins these blocks to the examples, so copy them as they are. `Add` order is outermost first.

To check a handler against standard HTTP behavior, wrap it in `httpspec.Run(t, handler)` (see [Behavioral Spec Suite](#behavioral-spec-suite)).

#### Loopback tool, daemon or internal job

Use when: the only callers are this process or localhost. Nothing is browser-facing, so there is no CORS, CSRF or nonce.

<!-- mirrors: Example_recipes_loopbackTool -->

```go
var logs bytes.Buffer
logger := slog.New(slog.NewTextHandler(&logs, nil))

stack := httputil.NewMiddlewareStack()
err := errors.Join(
	// Recovery first: MiddlewareStack.Validate() rejects any other position.
	stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger)),
	// RequestID inside Recovery and outside Logging, so every log line carries request_id.
	stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig())),
	stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger)),
	// Timeout bounds handler work; it writes no response itself.
	stack.Add(httputil.MiddlewareTimeout, httputil.Timeout(30*time.Second)),
	stack.Add(
		httputil.MiddlewareSecurityHeaders,
		httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()),
	),
)
if err != nil {
	fmt.Println("add:", err)
}

if err = stack.Validate(); err != nil {
	fmt.Println("validate:", err)
}

handler := stack.Build(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}))

rec := httptest.NewRecorder()
handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

fmt.Println("status:", rec.Code)
fmt.Println("request_id_logged:", strings.Contains(logs.String(), "request_id="))
```

#### Server-rendered or HTMX application

Use when: the loopback core plus everything a browser sends: cross-origin policy, CSP nonce, rate limit, body decompression and cap, CSRF, compression.

<!-- mirrors: Example_recipes_browserApp -->

```go
var logs bytes.Buffer
logger := slog.New(slog.NewTextHandler(&logs, nil))

cors := httputil.DefaultCORSConfig()
// The default allows every origin; listing origins does not switch that off.
cors.AllowAllOrigins = false
cors.AllowedOrigins = []string{"https://app.example.com"}

limiter := httputil.DefaultKeyedRateLimiterConfig()
limiter.MaxKeys = recipeTrackedKeys
limiter.TTL = recipeKeyTTL

csrf := httputil.CSRFConfig{
	Secure:   true,
	SameSite: http.SameSiteLaxMode,
	// A TLS-terminating proxy sets X-Forwarded-Proto; naming it lets the origin check trust that header.
	TrustedProxies: []string{"127.0.0.1"},
}

stack := httputil.NewMiddlewareStack()
err := errors.Join(
	stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger)),
	stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig())),
	stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger)),
	stack.Add(httputil.MiddlewareTimeout, httputil.Timeout(30*time.Second)),
	stack.Add(
		httputil.MiddlewareSecurityHeaders,
		httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()),
	),
	// Nonce inside SecurityHeaders, so the nonce-bearing CSP replaces any static policy.
	stack.Add(httputil.MiddlewareNonce, httputil.Nonce(httputil.DefaultNonceConfig())),
	// CORS outside the limiter and CSRF, so preflights are answered without spending a token.
	stack.Add(httputil.MiddlewareCORS, httputil.CORS(cors)),
	stack.Add(httputil.MiddlewareKeyedRateLimit, httputil.KeyedRateLimiterMiddleware(limiter)),
	// Decompression outside MaxBodySize, so the cap applies to the decompressed bytes.
	stack.Add(httputil.MiddlewareDecompression, httputil.Decompression(httputil.DefaultDecompressionConfig())),
	// MaxBodySize outside CSRF, so oversized bodies are rejected before any token check reads them.
	stack.Add("max-body-size", httputil.MaxBodySize(recipeMaxBodyBytes)),
	stack.Add(httputil.MiddlewareCSRF, httputil.CSRFMiddleware(csrf)),
	stack.Add(httputil.MiddlewareCompression, httputil.Compression(httputil.DefaultCompressionConfig())),
)
if err != nil {
	fmt.Println("add:", err)
}

if err = stack.Validate(); err != nil {
	fmt.Println("validate:", err)
}

handler := stack.Build(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}))

req := httptest.NewRequest(http.MethodGet, "/", nil)
req.Header.Set("Origin", "https://app.example.com")
rec := httptest.NewRecorder()
handler.ServeHTTP(rec, req)

fmt.Println("status:", rec.Code)
fmt.Println("allow_origin:", rec.Header().Get("Access-Control-Allow-Origin"))
fmt.Println("request_id_logged:", strings.Contains(logs.String(), "request_id="))
```

#### JSON API called cross-origin by browsers

Use when: no HTML, so no nonce and no cookie-based CSRF; clients are keyed by the IP behind the trusted proxy.

<!-- mirrors: Example_recipes_jsonApi -->

```go
var logs bytes.Buffer
logger := slog.New(slog.NewTextHandler(&logs, nil))

cors := httputil.DefaultCORSConfig()
// The default allows every origin; listing origins does not switch that off.
cors.AllowAllOrigins = false
cors.AllowedOrigins = []string{"https://app.example.com"}

security := httputil.DefaultSecurityHeadersConfig()
security.StrictTransportSecurity = httputil.RecommendedHSTS

// Forwarded headers are honored only when they come from these proxies.
clientKey, keyErr := httputil.KeyExtractorFromTrustedClientIP([]string{"10.0.0.0/8"})
if keyErr != nil {
	fmt.Println("key:", keyErr)
}

limiter := httputil.DefaultKeyedRateLimiterConfig()
limiter.KeyExtractor = clientKey

stack := httputil.NewMiddlewareStack()
err := errors.Join(
	stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger)),
	stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig())),
	stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger)),
	stack.Add(httputil.MiddlewareTimeout, httputil.Timeout(30*time.Second)),
	stack.Add(httputil.MiddlewareSecurityHeaders, httputil.SecurityHeaders(security)),
	stack.Add(httputil.MiddlewareCORS, httputil.CORS(cors)),
	stack.Add(httputil.MiddlewareKeyedRateLimit, httputil.KeyedRateLimiterMiddleware(limiter)),
	stack.Add(httputil.MiddlewareDecompression, httputil.Decompression(httputil.DefaultDecompressionConfig())),
	stack.Add("max-body-size", httputil.MaxBodySize(recipeMaxBodyBytes)),
	stack.Add(httputil.MiddlewareCompression, httputil.Compression(httputil.DefaultCompressionConfig())),
)
if err != nil {
	fmt.Println("add:", err)
}

if err = stack.Validate(); err != nil {
	fmt.Println("validate:", err)
}

handler := stack.Build(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}))

req := httptest.NewRequest(http.MethodGet, "/", nil)
req.Header.Set("Origin", "https://app.example.com")
rec := httptest.NewRecorder()
handler.ServeHTTP(rec, req)

fmt.Println("status:", rec.Code)
fmt.Println("hsts:", rec.Header().Get("Strict-Transport-Security"))
fmt.Println("request_id_logged:", strings.Contains(logs.String(), "request_id="))
```

#### Server-sent events and other long-lived responses

Use when: no `Timeout` (a deadline would end the stream), `WriteTimeout` zero, `text/event-stream` kept out of compression. The [streaming guide](docs/integrations/streaming.md) explains each choice and lists what every middleware does to a stream.

<!-- mirrors: Example_recipes_streaming -->

```go
var logs bytes.Buffer
logger := slog.New(slog.NewTextHandler(&logs, nil))

// DefaultServerConfig sets WriteTimeout to 30s; zero lets a stream run.
server := httputil.DefaultServerConfig()
server.WriteTimeout = 0

cors := httputil.DefaultCORSConfig()
// The default allows every origin; listing origins does not switch that off.
cors.AllowAllOrigins = false
cors.AllowedOrigins = []string{"https://app.example.com"}

compression := httputil.DefaultCompressionConfig()
compression.IncompressibleTypes = append(httputil.DefaultIncompressibleTypes(), "text/event-stream")

stack := httputil.NewMiddlewareStack()
err := errors.Join(
	stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger)),
	stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig())),
	stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger)),
	stack.Add(
		httputil.MiddlewareSecurityHeaders,
		httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()),
	),
	stack.Add(httputil.MiddlewareCORS, httputil.CORS(cors)),
	stack.Add(httputil.MiddlewareCompression, httputil.Compression(compression)),
)
if err != nil {
	fmt.Println("add:", err)
}

if err = stack.Validate(); err != nil {
	fmt.Println("validate:", err)
}

handler := stack.Build(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, event := range []string{"first", "second"} {
		fmt.Fprintf(w, "data: %s\n\n", event)
		w.(http.Flusher).Flush()
	}
}))

req := httptest.NewRequest(http.MethodGet, "/events", nil)
req.Header.Set("Accept-Encoding", "gzip")
rec := httptest.NewRecorder()
handler.ServeHTTP(rec, req)

fmt.Println("write_timeout:", server.WriteTimeout)
fmt.Println("content_type:", rec.Header().Get("Content-Type"))
fmt.Println("body:", strings.ReplaceAll(strings.TrimSpace(rec.Body.String()), "\n", " | "))
fmt.Println("request_id_logged:", strings.Contains(logs.String(), "request_id="))
```

## Before you hand-roll

If the code you are about to write is in this column, the library already has it. Each symbol is in the [API table](#api).

| You are about to write                               | Use instead                                                                  | Notes                                                               |
| ---------------------------------------------------- | ---------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| A writer wrapper that records the status code        | `NewResponseRecorder(w)`                                                     | Keeps `Flush`/`Hijack`/`Push`; `ResponseController` passes through  |
| A per-request random string for inline `<script>`    | `Nonce(cfg)`, `NonceAttr(r)`, `NonceFromContext(ctx)`                        | Sets the CSP header and stores the nonce                            |
| `http.MaxBytesReader` plus a 413 path                | `MaxBodySize(n)` or `MaxBodySizeMiddleware(cfg)`                             | No unlimited option; `0` rejects any non-empty body                 |
| `X-Request-ID` reading and a UUID call               | `RequestID(cfg)`, `RequestIDFromContext(ctx)`                                | Propagates an incoming ID or generates a time-ordered one           |
| `defer recover()` in a handler                       | `Recovery(logger)`                                                           | Logs the stack and returns 500; re-panics `http.ErrAbortHandler`    |
| A goroutine that reads a header and closes the body  | `Timeout(d)`                                                                 | Sets a context deadline; the handler must honor it                  |
| A response-recording logging middleware              | `Logging(logger)`                                                            | Method, path, status, duration, client IP, `request_id`             |
| `gzip.NewWriter` in a handler                        | `Compression(cfg)`                                                           | Negotiates `Accept-Encoding`, skips small and incompressible bodies |
| A `gzip.NewReader` around `r.Body`                   | `Decompression(cfg)`                                                         | With a decompression-bomb limit (16 MiB by default)                 |
| `strconv.ParseUint(r.URL.Query().Get(...))`          | `ParseUintQuery(r, key)`                                                     | Returns `0` on a missing, empty or invalid value                    |
| An `X-CSRF-Token` header check for HTMX              | `CSRFResponseHeaderMiddleware`, `CSRFTokenHXHeaders`, `TranslateCSRFHeaders` | Pairs with `CSRFMiddleware`                                         |
| A test helper that asserts CORS or 429 behavior      | `httpspec.Run(t, handler)` and the `httpspec.Expect*` checks                 | Runs the standard HTTP specs as subtests                            |
| `Access-Control-Allow-*` lines in a handler          | `CORS(cfg)`                                                                  | Answers preflights; validates the config                            |
| A `x/time/rate` map keyed by IP                      | `KeyedRateLimiterMiddleware(cfg)`                                            | Per-key budget, `Retry-After`, `MaxKeys` and `TTL` eviction         |
| A login-failure or one-time-code-send counter per IP | `NewKeyedWindowCounter(cfg)`                                                 | Counts the events you choose; peeks the budget; resets on success   |
| `w.Header().Set("X-Frame-Options", ...)`             | `SecurityHeaders(cfg)`                                                       | `nosniff`, frame options, referrer policy, HSTS, CSP                |
| Timing logs around a handler section                 | `servertiming.MeasureServerTiming(ctx, name)`                                | The `server_timing` module; W3C `Server-Timing` header              |
| A `/health` handler with a JSON body                 | `RegisterHealth(mux)`, `ReadyHandlerWithProbe(fn)`                           | `/health`, `/health/live`, `/health/ready`                          |
| `http.Server` shutdown plumbing                      | `NewServer(cfg, handler)`, `srv.Shutdown(ctx)`                               | Graceful drain; `NewServerListener` for a listener you bind         |
| A switch over `Accept-Language`                      | `Language(cfg)`                                                              | Declared spellings preserved; `Content-Language` and `Vary` set     |
| A hand-maintained route list for humans              | `endpoints.NewRegistry()`, `endpoints.Register(mux, registry)`               | The `endpoints` module; a `GET /endpoints` listing                  |

## Not included

These are asked for often and deliberately absent. The pointer names what to reach for.

| Not in httputil                                              | Use instead                                                                                                                                                    |
| ------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Client-side helpers (`http.Client`, `RoundTripper`, retries) | `net/http` itself; httputil is server-side only                                                                                                                |
| Basic-auth or bearer-token gates, lockout policy             | Your auth library or framework; `NewKeyedWindowCounter` is the counting primitive a lockout needs, `CSRFMiddleware` covers request forgery, not authentication |
| A JSON response writer, `Accept` negotiation                 | `encoding/json`; `endpoints` negotiates only its own listing; the [Huma integration](#framework-integration) shows an API framework                            |
| Per-route `Timeout`                                          | Wrap the route's handler with `Timeout(d)` before registering it; `Timeout` is an ordinary middleware                                                          |
| Aggregated health checks                                     | [go-health](https://github.com/LarsArtmann/go-health); see the [guide](docs/integrations/go-health.md)                                                         |
| CSP Report-Only headers                                      | `SecurityHeadersConfig.Custom`; see [ROADMAP](ROADMAP.md)                                                                                                      |
| HSTS that switches on with TLS                               | Set `StrictTransportSecurity` yourself when you serve TLS; see [Security Headers](#security-headers)                                                           |
| Metrics backends                                             | Implement `MetricsRecorder`; the [Prometheus example](docs/integrations/prometheus-metrics.md) shows one                                                       |
| Log backends other than `log/slog`                           | an `slog.Handler` bridge for your logger; every constructor takes a `*slog.Logger`                                                                             |
| Brotli and zstd encoders                                     | Plug them in through `WriterFactory`; see [Compression Extensibility](#compression-extensibility)                                                              |
| ETag generation                                              | [go-etag](https://github.com/Larsartmann/go-etag): `etag.New(cfg)` composes with `Chain`                                                                       |

## Features

### CORS Middleware

Configurable Cross-Origin Resource Sharing with sensible defaults.

```go
// Permissive config for local development (allows all origins)
handler := httputil.CORS(httputil.DefaultCORSConfig())(mux)

// Restrict to specific origins in production
cfg := httputil.CORSConfig{
    AllowedOrigins:   []string{"https://myapp.com", "*.example.com"},
    AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE"},
    AllowedHeaders:   []string{"Content-Type", "Authorization"},
    AllowCredentials: true,
    MaxAge:           3600,
}
handler := httputil.CORS(cfg)(mux)
```

Preflight `OPTIONS` requests receive `204 No Content` automatically. Set `OptionsPassthrough` to forward them to your handler instead. Wildcard patterns like `*.example.com` match subdomains. Set `AllowPrivateNetwork: true` to answer Chrome's Local Network Access preflights with `Access-Control-Allow-Private-Network: true` (needed when pages from a less-private network fetch LAN or localhost subresources).

Use `cfg.Validate()` to catch invalid configurations at startup: it rejects `AllowCredentials: true` with a wildcard origin in either form, the `AllowAllOrigins` field or a `"*"` entry in `AllowedOrigins` (the middleware reflects every origin in both cases, so any site could make credentialed requests), an empty `AllowedMethods`, and a negative `MaxAge`.

### Client IP Extraction

Extracts the real client IP behind reverse proxies using standard header precedence.

```go
func handler(w http.ResponseWriter, r *http.Request) {
    ip := httputil.ClientIP(r)
    fmt.Fprintf(w, "Your IP: %s", ip)
}
```

Resolution order: `X-Forwarded-For` (first entry) → `X-Real-IP` → `RemoteAddr`.

> **Security:** `ClientIP` trusts proxy headers without validation. Only use behind a reverse proxy that strips or overwrites these headers. For rate-limit keys or security decisions, use `ParseTrustedProxies(cidrs).ClientIP(r)` instead. The [reverse-proxy guide](docs/integrations/reverse-proxy.md) walks through the trust chain.

Context helpers are available for downstream access:

```go
handler := httputil.ClientIPMiddleware(next)
// In downstream handler:
ip := httputil.ClientIPFromContext(r.Context())
```

### Response Recording

Wraps `http.ResponseWriter` to capture the status code for logging, metrics, or auditing.

```go
func loggingMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        rec := httputil.NewResponseRecorder(w)
        next.ServeHTTP(rec, r)
        log.Printf("%s %s → %d", r.Method, r.URL.Path, rec.Status())
    })
}
```

`ResponseRecorder` transparently supports `http.Flusher`, `http.Hijacker`, and `http.Pusher` when the underlying writer implements them (a `Push` against a writer without `http.Pusher` returns a classified `http.push_unsupported` error instead of silently dropping the capability). Write errors carry classified error codes via [go-error-family](https://github.com/larsartmann/go-error-family) for retry decisions.

The recorder is also transparent to `http.ResponseController`: `Unwrap()` exposes the wrapped writer, so `SetReadDeadline`, `SetWriteDeadline` and `EnableFullDuplex` work through it, and `FlushError()` reports a failed flush (the error-less `Flush()` discards it). A writer chain without any `http.Flusher` answers a classified `http.flush_unsupported` error, a failing flush `http.flush_failed`:

`HeaderSnapshot()` returns an isolated copy of response headers for inspection:

```go
headers := rec.HeaderSnapshot()
```

### Middleware Chaining

Compose multiple middleware into a single handler. First middleware in the list is outermost.

```go
handler := httputil.Chain(
    mux,
    httputil.CORS(httputil.DefaultCORSConfig()),
    authMiddleware,
    loggingMiddleware,
)
// Execution: CORS → auth → logging → mux
```

Which tool to reach for:

- A local closure (`func(next http.Handler) http.Handler`) for one handler or one route.
- `Chain(handler, ...)` for a fixed list you write once, as above.
- `Compose(...)` when the same bundle is applied to several handlers or nested inside another chain.
- `NewMiddlewareStack().Add(name, middleware)` + `Validate()` + `Build(handler)` when the list is assembled from several places or you want the ordering check. The [recipes](#recipes-by-service-shape) use this form.

### Behavioral Spec Suite

One call proves that a handler, with its whole middleware chain, behaves like an HTTP server should. `httpspec.Run(t, handler)` runs the standard specs as parallel subtests with human-readable names, so a broken `SecurityHeaders` or a 500 on `HEAD` fails in `go test` instead of in a consumer's review. It is the suite this repository runs against its own examples.

`httpspec` is a package of the root module: its code imports only the standard library, but importing it puts the four root requirements into your `go.mod` (see [Modules and dependencies](#modules-and-dependencies)).

```go
import "github.com/larsartmann/httputil/httpspec"

func TestHTTPBehavior(t *testing.T) {
    t.Parallel()
    httpspec.Run(t, handler)
}
```

**Spec packs.** `Run` applies the standard pack; add the others with `WithExtraSpecs` when the feature is in your chain. The counts are pinned to the source by a test.

| Pack                    | Specs | What it proves                                                                                                                                                                                                                                                 | Add when your chain has      |
| ----------------------- | ----- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------- |
| standard (`Run`)        | 19    | Routing (`404`, redirects, long URLs), method safety (`HEAD`, `OPTIONS`, `TRACE`, `CONNECT`), `Content-Type` on bodies and errors, `Accept` handling, no duplicate headers, `X-Content-Type-Options: nosniff`, no version leak, no reflected injection headers | always                       |
| `CORSSpecs()`           | 5     | `Access-Control-Allow-Origin` present, matches the requested origin, `Vary: Origin`, credentials policy, never `*` with credentials                                                                                                                            | `CORS`                       |
| `RateLimitSpecs()`      | 3     | `Retry-After` on 429, as a non-negative integer; `X-RateLimit-*` hints when present                                                                                                                                                                            | `KeyedRateLimiterMiddleware` |
| `PrivateNetworkSpecs()` | 1     | A private-network preflight gets `204` and `Access-Control-Allow-Private-Network`                                                                                                                                                                              | `AllowPrivateNetwork: true`  |
| `LanguageSpecs()`       | 2     | `Content-Language` present, `Vary: Accept-Language`                                                                                                                                                                                                            | `Language`                   |
| `TracingSpecs()`        | 4     | A valid or malformed `traceparent`/`tracestate` never causes a 5xx                                                                                                                                                                                             | any tracing instrumentation  |

**Checks for your own specs.** A `Spec` is a name, a category and a `Check`; the `Expect*` helpers cover the common cases:

| Check                                                       | Passes when                                            |
| ----------------------------------------------------------- | ------------------------------------------------------ |
| `ExpectStatus(method, path, code)`                          | The response has that status code                      |
| `ExpectNotStatus(method, path, code)`                       | The response has any other status code                 |
| `ExpectHeader(method, path, header, value)`                 | The header has that value                              |
| `ExpectHeaderAbsent(method, path, header)`                  | The header is missing                                  |
| `ExpectBodyContains(method, path, substring)`               | The body contains the text                             |
| `ExpectJSON(method, path, contentType)` / `ExpectHTML(...)` | The body parses as JSON or HTML with that content type |
| `ExpectVaryContains(method, path, field)`                   | `Vary` lists the field                                 |
| `ExpectNotModifiedWithETag(method, path, etag)`             | `If-None-Match` with that ETag yields `304`            |
| `ExpectNotModifiedDynamic(method, path)`                    | The ETag from a first GET yields `304` on a second one |

Skip a spec that does not apply and add your own:

```go
httpspec.Run(t, handler,
    httpspec.SkipSpec(httpspec.SpecNameUnknownPathReturns404), // SPA fallback
    httpspec.WithExtraSpecs(httpspec.Spec{
        Name:     "GET /health returns 200",
        Category: httpspec.CategoryRouting,
        Check:    httpspec.ExpectStatus(http.MethodGet, "/health", http.StatusOK),
    }),
)
```

### Security Headers

Sets common security response headers with sensible defaults.

```go
handler := httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig())(mux)
```

Headers set by default: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`.

### CSP Nonce

With templ, pass the nonce as a raw string (`nonce={ nonce }`), not through `NonceAttr`, which returns a complete `nonce="..."` attribute for hand-built HTML. The [templ and HTMX guide](docs/integrations/templ-htmx.md) has the full setup.

Generates a per-request cryptographic nonce for Content Security Policy, allowing specific inline `<script>` and `<style>` elements to execute while blocking all others — no `'unsafe-inline'` needed.

```go
handler := httputil.Nonce(httputil.DefaultNonceConfig())(mux)
```

Retrieve the nonce in handlers or templates:

```go
// In a handler:
nonce := httputil.NonceFromRequest(r)

// In a Go template:
//   <script {{ NonceAttr }}>...</script>
//   <style {{ NonceAttr }}>...</style>
attr := httputil.NonceAttr(r) // returns nonce="abc123"
```

Two built-in CSP builders:

- `RecommendedCSPWithNonce` (default): `script-src` and `style-src` with nonce.
- `ProductionCSPWithNonce`: adds `object-src 'none'`, `base-uri 'self'`, `frame-ancestors 'none'`.

```go
cfg := httputil.DefaultNonceConfig()
cfg.CSPBuilder = httputil.ProductionCSPWithNonce // stricter policy
handler := httputil.Nonce(cfg)(mux)
```

Use a custom CSP by setting `CSPBuilder`, or set it to `nil` to disable the header entirely (context-only mode for when you set CSP elsewhere).

> **Ordering:** Place `Nonce` **after** `SecurityHeaders` in the chain so the nonce-bearing CSP overwrites any static CSP. The default `SecurityHeadersConfig` does not set a CSP, so there is no conflict unless you explicitly set `ContentSecurityPolicy` in both.

> **Caching:** Responses with per-request nonces **must not be cached** — a cached page would serve a stale nonce that no longer matches the CSP header. Set `Cache-Control: no-store` in your handler or caching middleware when using nonce-based CSP.

### Request ID

Propagates or generates a request ID per request.

```go
handler := httputil.RequestID(httputil.DefaultRequestIDConfig())(mux)
// Access in downstream handlers:
id := httputil.RequestIDFromContext(r.Context())
```

### Panic Recovery

Catches panics, logs the stack trace, and returns `500 Internal Server Error`.

```go
handler := httputil.Recovery(slog.Default())(mux)
```

`RecoveryWithConfig` adds a nil-default `OnPanic` hook for observability integrations. It runs after the panic is logged and before the 500 is written — late enough to know the panic happened, early enough for the span to still be recording:

```go
handler := httputil.RecoveryWithConfig(httputil.RecoveryConfig{
	Logger: logger,
	OnPanic: func(r *http.Request, recovered any) {
		span := trace.SpanFromContext(r.Context())
		span.RecordError(fmt.Errorf("panic: %v", recovered))
		span.SetStatus(codes.Error, "panic")
	},
})(mux)
```

A hook that panics is logged and swallowed, so a buggy integration cannot replace the recovery path. `Recovery(logger)` is exactly `RecoveryWithConfig{Logger: logger}` and is unchanged. Full OpenTelemetry wiring: [docs/integrations/otel.md](docs/integrations/otel.md).

### Request Timeout

Do not use it on routes that stream (SSE, long-lived bodies): the deadline ends the stream. See the [streaming guide](docs/integrations/streaming.md).

Enforces a deadline on the request context. The handler must respect context cancellation.

```go
handler := httputil.Timeout(30 * time.Second)(mux)
```

### Structured Logging

Logs each request with method, path, status, duration, and client IP.

```go
handler := httputil.Logging(slog.Default())(mux)
```

For per-request loggers (per tenant, per trace), resolve the logger from the request context instead; requests whose context carries no logger fall back to the given logger, and requests with neither are served without a log line:

```go
handler := httputil.LoggingFromContext(slog.Default(), LoggerFromContext)(mux)
```

### Response Compression

Streamed responses work through `Compression`; `Flush` is forwarded. Details and the `text/event-stream` choice are in the [streaming guide](docs/integrations/streaming.md).

Transparent response compression negotiated from the client's `Accept-Encoding` header. Supports gzip and deflate out of the box, respects RFC 7231 q-values, and leaves small responses, non-2xx statuses, and already-encoded responses uncompressed. Requests without an `Accept-Encoding` header are served uncompressed by default (minimal clients and probes may not decompress); set `AbsentEncoding: httputil.AbsentEncodingFirstConfigured` to restore the pre-v1.2 behavior of compressing for header-less clients. `Vary: Accept-Encoding` is added to every response — compressed or not — so shared caches key on the negotiation instead of serving a compressed representation to a client that cannot decode it. Requests carrying a `Range` header always pass through uncompressed — byte-offset responses must be the verbatim representation, so compressing them would break range semantics.

```go
handler := httputil.Compression(httputil.DefaultCompressionConfig())(mux)
```

Use `cfg.Validate()` to catch invalid configurations at startup (e.g., invalid compression levels or negative minimum sizes).

To add encodings not bundled with this package (brotli, zstd, lz4), register a `WriterFactory`:

```go
cfg := httputil.DefaultCompressionConfig()
cfg.WriterFactories["br"] = func(dst io.Writer) (io.WriteCloser, error) {
    return brotli.NewWriterLevel(dst, brotli.DefaultCompression), nil
}
handler := httputil.Compression(cfg)(mux)
```

`DefaultWriterFactories()` returns a fresh map with gzip, deflate, and identity entries so you can extend rather than replace the built-ins.

### Request Body Decompression

Transparently decompresses request bodies based on the `Content-Encoding` header. Supports gzip and deflate. The middleware replaces `r.Body` with a decompressing reader and removes `Content-Encoding` and `Content-Length` headers so downstream handlers see the decompressed body transparently.

```go
handler := httputil.Decompression(httputil.DefaultDecompressionConfig())(mux)
```

**Bomb protection:** The decompressed body is limited to `MaxDecompressionSize` bytes (default: 16 MiB) to prevent decompression bomb attacks. When the limit is exceeded, reads return an error and the underlying reader is closed immediately. `0` is not an off switch: it selects the same 16 MiB default, so bomb protection cannot be accidentally disabled.

Restrict which encodings are accepted by setting `Encodings`:

```go
cfg := httputil.DecompressionConfig{
    Encodings:            []string{"gzip"}, // deflate-only servers skip this
    MaxDecompressionSize: 1 << 20,           // 1 MiB limit
}
handler := httputil.Decompression(cfg)(mux)
```

Use `cfg.Validate()` to catch invalid configurations at startup (e.g., negative `MaxDecompressionSize`).

### Request Body Size Limit

Rejects request bodies over a limit by wrapping `http.MaxBytesReader`. Reads past the limit return an error that the handler turns into `413 Request Entity Too Large`. There is no unlimited option: a limit of `0` rejects any non-empty body, and a negative limit fails `Validate()`.

```go
handler := httputil.MaxBodySize(1 << 20)(mux) // 1 MiB

cfg := httputil.DefaultMaxBodySizeConfig() // MaxBytes: 1 MiB
handler = httputil.MaxBodySizeMiddleware(cfg)(mux)
```

Place it outside `Decompression` when you want the limit to apply to the decompressed size. Build on **go1.27.4+** when you use it: see the [security note under Middleware Ordering](#middleware-ordering).

### Request Metrics

Records method, path, status and duration for every request through a recorder you supply. The library ships no metrics backend; the [Prometheus example](docs/integrations/prometheus-metrics.md) shows one.

```go
cfg := httputil.DefaultMetricsConfig()
cfg.Recorder = prometheusRecorder
cfg.PathFunc = func(r *http.Request) string { return r.Pattern } // record the route, not the raw path
handler := httputil.Metrics(cfg)(mux)
```

`Recorder` is required; without it the constructor logs `metrics.nil_recorder` and serves requests without recording.

### ETag / Conditional Requests

ETag generation and `If-None-Match` handling via the [go-etag](https://github.com/larsartmann/go-etag) module. The middleware buffers GET/HEAD response bodies, computes an FNV-64a hash, and returns 304 Not Modified when the client's `If-None-Match` matches.

> Pair ETags with explicit `Cache-Control`; without `Vary` on negotiated representations, caches may serve mismatched bodies. Cache policy belongs to the application (or a header middleware), conditional-request semantics to go-etag.

```go
import "github.com/larsartmann/go-etag"

handler := etag.New(etag.DefaultETagConfig())(mux)
```

For domain types (`etag.ETag`, `etag.ParseETag`, `etag.MatchesIfNoneMatch`, etc.), import go-etag directly. `etag.New` returns `func(http.Handler) http.Handler`, which composes directly with `Chain` and `MiddlewareStack`.

Ready-made counters for go-etag's observability hooks (`OnETagGenerated`, `On304`, `OnBufferOverflow`) live in go-etag itself: [`github.com/larsartmann/go-etag/metrics`](https://github.com/larsartmann/go-etag/tree/master/metrics) (`metrics.Attach(cfg)` returns the config plus atomic counters with a `HitRatio()` accessor). The package moved out of this repo (it shipped here briefly as the `etagmetrics` sub-module in v1.3.0) to live next to the hooks it counts.

### HTTP Server

The default `WriteTimeout` is 30 seconds. A server that streams needs `WriteTimeout: 0`; see the [streaming guide](docs/integrations/streaming.md). Behind a reverse proxy, start with the [reverse-proxy guide](docs/integrations/reverse-proxy.md).

A configurable `http.Server` wrapper with sensible timeout defaults and lifecycle helpers. Errors from `Start`/`StartTLS` arrive only after the failure is fully settled (listener closed, `ListenerAddr` reports not-listening), so restarting the same server after a failure is always safe; starting a listening server returns the classified `server.already_started` error instead of binding an orphan listener.

```go
cfg := httputil.DefaultServerConfig()
cfg.Addr = ":8080"

srv, err := httputil.NewServer(cfg, handler)
if err != nil {
    log.Fatal(err)
}

errChan := srv.Start()

// Wait for shutdown signal, then call srv.Shutdown(ctx).

// HTTPS: srv.StartTLS("cert.pem", "key.pem") applies cfg.TLSConfig (TLS 1.2+ enforced).
```

Wrappers that need to own the bind (synchronous bind-failure classification,
readiness observable before serving, socket-activated or unix-socket listeners)
inject an already-bound listener instead:

```go
ln, err := net.Listen("tcp", "127.0.0.1:0") // bind failures classify HERE, synchronously
if err != nil {
    log.Fatal(err)
}

srv, err := httputil.NewServerListener(ln, cfg, handler) // Addr is derived from ln
if err != nil {
    log.Fatal(err)
}

errChan := srv.Start() // serves on ln, never binds; StartTLS wraps it for HTTPS
```

The injected listener is owned by the `Server` from construction (`ListenerAddr`
reports it before `Start`): `net/http` closes it when serving ends, so a
`NewServerListener` server is single-serve — a restart after `Shutdown` returns
the classified `server.listener_consumed` error. Bind a fresh listener and build
a new `Server` to serve again.

Default timeouts match production recommendations:

- `ReadTimeout`: 10s
- `ReadHeaderTimeout`: 5s
- `WriteTimeout`: 30s
- `IdleTimeout`: 60s

> **Stdlib pass-through boundary:** `ServerConfig` wraps the common timeouts and TLS settings; other `http.Server` knobs (for example Go 1.27's new `MaxHeaderValueCount` request-header cap) are not exposed — construct a plain `http.Server` when you need one.

### Health Checks

Standard Kubernetes-compatible health handlers.

```go
mux := http.NewServeMux()
httputil.RegisterHealth(mux)

// Registers:
//   GET /health
//   GET /health/live
//   GET /health/ready
```

Or use individual handlers:

```go
mux.HandleFunc("GET /health", httputil.HealthHandler())
```

For dependency-based readiness (e.g., database connectivity):

```go
mux.HandleFunc("GET /health/ready", httputil.ReadyHandlerWithProbe(db.Ping))
```

These handlers are the zero-dependency floor. For real probes — critical/non-critical classification, background caching, shutdown-aware readiness, aggregate and federation — pair httputil with [go-health](https://github.com/larsartmann/go-health) behind the same middleware; see [Using httputil with go-health](docs/integrations/go-health.md).

### CSRF Protection

For templ and HTMX, the [templ and HTMX guide](docs/integrations/templ-htmx.md) shows where the token goes.

Behind a TLS-terminating proxy, name it in `TrustedProxies`; see the [reverse-proxy guide](docs/integrations/reverse-proxy.md).

Double-submit cookie CSRF protection via [justinas/nosurf](https://github.com/justinas/nosurf) with HTMX-aware helpers.

```go
handler := httputil.CSRFMiddleware(httputil.CSRFConfig{
    Secure:   true,
    SameSite: http.SameSiteLaxMode,
})(mux)
```

The zero value `CSRFConfig{}` sets `Secure: false`. Use it only for a plain-HTTP loopback service; a browser on HTTPS drops the cookie and every state-changing request fails.

For HTMX, pair with `CSRFResponseHeaderMiddleware` to automatically set the token in response headers:

```go
handler := httputil.Chain(mux,
    httputil.CSRFMiddleware(httputil.CSRFConfig{}), // plain-HTTP loopback only; see above
    httputil.CSRFResponseHeaderMiddleware,
)
```

Token helpers for templates: `CSRFTokenFormField` (hidden input), `CSRFTokenHTMLMeta` (meta tag), `CSRFTokenHXHeaders` (hx-headers attribute).

Call `InvalidateCSRFCookie(w, cfg)` on login/logout to rotate the token.

**Origin attestation trust model.** nosurf (verified at v1.2.0) skips Origin/Referer validation whenever a request carries a literal `Sec-Fetch-Site: same-origin` header. Browsers set that header truthfully and JavaScript cannot forge it (forbidden header name), so it is reliable against the classic cross-site attacker — but any non-browser client can send it manually. Two deliberate consequences:

- A client-supplied attestation (or the plaintext-proxy bypass, `SetPlaintextHTTPOrigin`) skips only the origin check; the masked-token check still gates every state-changing request. This is what lets non-browser API clients — which cannot pass Origin/Referer validation on plain HTTP — work with valid tokens.
- A client-supplied attestation contradicted by an `Origin` header from a different, untrusted origin is rejected with `ErrCSRFAttestationConflict` before nosurf sees the request. Browsers never produce that combination, so it can only be forged. The `null` origin is exempt (nosurf treats it as absent).

**Migrating (behavior change in v1.0.0):** a non-browser client that sent a forged `Sec-Fetch-Site: same-origin` alongside an `Origin` from a different host previously slipped past nosurf's origin validation (the attestation short-circuit) and only had to pass the token check. Such requests now get `403` with the `csrf.origin_attestation_conflict` error code before nosurf runs. Fix the client, not the middleware: send no `Sec-Fetch-Site` header at all (nosurf then applies normal Origin/Referer validation), or send a truthful attestation, or add the client's real origin to `CSRFConfig.TrustedOrigins`.

Plaintext-HTTP origin bypass: requests with no `Origin`/`Referer`/`Sec-Fetch-Site` header are auto-marked same-origin only when they arrive from loopback or `TrustedProxies` (or from everywhere with `AllowPlaintextBypass`, which logs a warning — it is insecure for internet-facing plain HTTP).

### Server-Timing

W3C Server-Timing header with per-request sub-metrics. Lives in the `server_timing` sub-module (`github.com/larsartmann/httputil/server_timing`, package `servertiming`), which is MIT-licensed and has its own [README](server_timing/README.md).

```go
import "github.com/larsartmann/httputil/server_timing"

handler := servertiming.ServerTimingMiddleware()(mux)

// In a handler:
stop := servertiming.MeasureServerTiming(r.Context(), "db")
result, err := db.Query(ctx)
stop()
```

Gate behind a predicate to expose only for admin/debug requests:

```go
handler := servertiming.ServerTimingMiddlewareWhen(func(r *http.Request) bool {
    return r.URL.Query().Has("debug")
})(mux)
```

### Endpoints Listing

A `GET /endpoints` listing of every route the server serves — JSON for API clients, an HTML table for browsers, picked by content negotiation on the `Accept` header. Lives in the `endpoints` sub-module (`github.com/larsartmann/httputil/endpoints`), which is MIT-licensed, stdlib-only with zero dependencies, and has its own [README](endpoints/README.md).

`*http.ServeMux` cannot enumerate the patterns registered on it, so the listing needs its own source of truth: every route registered through a `Registry` is mounted on the mux AND recorded in one declaration, so the listing cannot drift from what is actually served.

```go
import "github.com/larsartmann/httputil/endpoints"

routes := endpoints.NewRegistry()
mux := http.NewServeMux()

// One declaration: mounts "GET /users/{id}" AND records it for the listing.
err := routes.HandleFunc(mux, "GET /users/{id}", getUser, "Fetch one user")
if err != nil {
    return err // wiring errors are values: nil mux, empty or duplicate pattern, non-UTF-8 summary
}

// Mount the listing itself — it lists itself too.
if err := endpoints.Register(mux, routes); err != nil {
    return err
}
```

Negotiation never 406s: an absent, unknown, or garbage `Accept` header serves JSON (json/v2); `text/html` or `text/*` serves the HTML table; `q=0` excludes a representation and ties go to JSON. Both representations carry `Vary: Accept` + `Cache-Control: no-store`; methods other than GET/HEAD get `405` with `Allow`. The HTML is CSP-clean (no inline styles or scripts; every field escaped), so it composes with `SecurityHeaders` and `Nonce`. A route listing documents the attack surface — mount it deliberately if the service is internet-facing.

### Rate Limiting

Behind a reverse proxy, read the [reverse-proxy guide](docs/integrations/reverse-proxy.md) first: the default key extractor trusts spoofable headers.

Token-bucket rate limiting per client key with O(log n) min-heap eviction and monitoring.

```go
handler := httputil.KeyedRateLimiterMiddleware(httputil.DefaultKeyedRateLimiterConfig())(mux)
```

For monitoring active keys:

```go
rl := httputil.NewKeyedRateLimiter(httputil.DefaultKeyedRateLimiterConfig())
fmt.Println(rl.ActiveKeys())
handler := rl.Middleware()(mux)
```

Rejected requests receive `429 Too Many Requests` with a `Retry-After` header.

Behind a reverse proxy that **appends** to `X-Forwarded-For` (rather than stripping it), `KeyExtractorFromClientIP()` lets clients forge their rate-limit key. Use the trust-gated extractor instead — forwarded headers are honored only when the socket peer is inside the trusted CIDR set, and the list is walked right-to-left so a forged leftmost entry cannot outrank the honest one:

```go
extractor, err := httputil.KeyExtractorFromTrustedClientIP([]string{"10.0.0.0/8"})
if err != nil {
	return err // invalid CIDR, fix the configuration
}

cfg := httputil.DefaultKeyedRateLimiterConfig()
cfg.KeyExtractor = extractor
```

`ParseTrustedProxies(nil)` builds the same value with the loopback-only default (local proxies and tests work with zero config); the returned `TrustedProxySet` also exposes `ClientIP(r)` and `Contains(ip)` for non-rate-limit consumers (vote guards, logging).

#### Counting failures instead of requests

`KeyedRateLimiterMiddleware` gates every request. A sign-in lockout or a one-time-code send budget counts a subset of events and decides afterwards, and that is what `KeyedWindowCounter` is for: the handler records failures itself, peeks the budget before attempting, and resets on success.

```go
failures := httputil.NewKeyedWindowCounter(httputil.KeyedWindowCounterConfig{
    Limit:  3,
    Window: time.Minute,
})

func signIn(w http.ResponseWriter, r *http.Request) {
    key := clientAddress(r)
    if retryAfter, blocked := failures.Blocked(key); blocked {
        w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
        http.Error(w, "too many failed sign-ins", http.StatusTooManyRequests)

        return
    }

    if !credentialsValid(r) {
        decision := failures.Record(key)
        if decision.Remaining == 0 {
            // This attempt used the last unit of the budget: it still gets the
            // 401 below, and the next attempt gets the 429 above.
            log.Printf("sign-in budget exhausted for %s", key)
        }

        http.Error(w, "invalid credentials", http.StatusUnauthorized)

        return
    }

    failures.Reset(key) // a successful sign-in clears earlier failures
    serveDashboard(w, r)
}
```

A window starts at a key's first recorded event and the budget returns in full when it expires; a refused event leaves the count and the window unchanged. Keys are plain strings, so the handler decides what a key is (the example keys on the socket address, not on the spoofable `X-Forwarded-For`). `Remaining(key)` is the read-only counterpart for a "sends left" display. There is no `TTL`: an expired window carries no state, so expiry is the only eviction, lazy, when a key starts a new window. `MaxKeys` caps the table and drops the window closest to expiry. The runnable version is `ExampleNewKeyedWindowCounter`.

### Content Language Negotiation

Negotiates the response language from `Accept-Language` (or a query param, cookie, or URL path prefix) against the app's supported tags, then stamps `Content-Language` and `Vary: Accept-Language` and exposes the served tag to handlers via the request context:

```go
cfg := httputil.DefaultLanguageConfig()
cfg.SupportedTags = []string{"en", "de"}

handler := httputil.Language(cfg)(mux)
```

The default matcher falls back by primary subtag (`de-AT` serves `de`); supply a `TagMatcher` for full BCP 47 matching via `golang.org/x/text`. Extractors compose with `LanguageExtractorChain` — the first extractor producing a supported tag wins, so a cookie or path-prefix leg can outrank the header.

> **Ordering:** Place `Language` **outside** `CSRFMiddleware` (the 403 page can localize, which needs the language context resolved) and **inside** `CORS` (CORS must stay outermost to answer preflights). Declared tag spellings are preserved — `zh-Hans` is served as `zh-Hans`; only comparisons are case-insensitive. **ETag** must also sit inside (after) `Language`: an ETag computed before language selection would let a cache serve language A's body to language B's conditional request.

```go
handler := httputil.Chain(
    mux,
    httputil.CORS(httputil.DefaultCORSConfig()), // outermost: answers preflights
    httputil.CSRFMiddleware(httputil.CSRFConfig{Secure: true, SameSite: http.SameSiteLaxMode}),
    httputil.Language(cfg),
    etagMiddleware, // innermost of the pair: hashes AFTER language selection
)
```

### Error Classification

`ResponseRecorder`, `compressWriter`, and `CSRFMiddleware` errors are classified with behavioral families via [go-error-family](https://github.com/larsartmann/go-error-family):

| Source       | Error Code                                  | Family         | Retryable | When                                                                                                                             |
| ------------ | ------------------------------------------- | -------------- | --------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `Write`      | `http.write_failed`                         | Transient      | Yes       | Underlying ResponseWriter.Write fails                                                                                            |
| `Hijack`     | `http.hijack_unsupported`                   | Infrastructure | No        | Underlying writer doesn't implement Hijacker                                                                                     |
| `Hijack`     | `http.hijack_failed`                        | Transient      | Yes       | Underlying Hijack call fails                                                                                                     |
| `Push`       | `http.push_unsupported`                     | Infrastructure | No        | Underlying writer doesn't implement `http.Pusher` (HTTP/1, httptest recorders)                                                   |
| `Push`       | `http.push_failed`                          | Transient      | Yes       | Underlying Push call fails (stream reset, connection going away)                                                                 |
| `FlushError` | `http.flush_unsupported`                    | Infrastructure | No        | No writer behind `ResponseRecorder` implements `http.Flusher`                                                                    |
| `FlushError` | `http.flush_failed`                         | Transient      | Yes       | Underlying flush fails (client disconnected)                                                                                     |
| `Compress`   | `http.compress_write_failed`                | Transient      | Yes       | Compression writer Write/Close fails                                                                                             |
| `CSRF`       | `csrf_invalid`                              | Rejection      | No        | CSRF token missing, malformed, or mismatched                                                                                     |
| `CSRF`       | `csrf.origin_attestation_conflict`          | Rejection      | No        | `Sec-Fetch-Site: same-origin` attestation contradicted by a cross-origin `Origin` header (forged attestation)                    |
| `CSRF`       | `csrf_config`                               | Infrastructure | No        | CSRF configuration invalid                                                                                                       |
| `CSRF`       | `csrf.max_age_negative`                     | Rejection      | No        | CSRFConfig.MaxAge is negative                                                                                                    |
| `CSRF`       | `csrf.trusted_origin_invalid`               | Rejection      | No        | TrustedOrigins entry is not a usable scheme://host origin                                                                        |
| `CORS`       | `cors.methods_empty`                        | Rejection      | No        | CORSConfig.AllowedMethods is empty                                                                                               |
| `CORS`       | `cors.credentials_with_wildcard_origin`     | Rejection      | No        | AllowCredentials=true with a "*" entry in AllowedOrigins                                                                         |
| `Language`   | `language.*`                                | Rejection      | No        | LanguageConfig invalid (empty tags, invalid tag charset, unsupported default, nil extractor)                                     |
| `Compress`   | `compression.incompressible_prefix_invalid` | Rejection      | No        | IncompressibleTypes entry is empty or lacks a slash                                                                              |
| `Compress`   | `compression.absent_encoding_invalid`       | Rejection      | No        | AbsentEncoding is not a known AbsentEncodingPolicy constant                                                                      |
| `Decompress` | `decompression.encoding_unrecognized`       | Rejection      | No        | Encodings entry other than gzip/deflate                                                                                          |
| `Decompress` | `decompression.encoding_duplicate`          | Rejection      | No        | Same encoding listed twice                                                                                                       |
| `Ratelimit`  | `ratelimit.*`                               | Rejection      | No        | KeyedRateLimiterConfig or KeyedWindowCounterConfig invalid (zero limit/window, negative TTL, Burst or Limit above math.MaxInt32) |

Call `RegisterErrorClassifications()` at startup to enable classification of stdlib HTTP errors and register error message templates.

Conditional-request outcomes have upstream classification guidance in [go-error-family](https://github.com/larsartmann/go-error-family) (README, "Conditional Requests"): 428 Precondition Required is a `Rejection` (an omitted precondition is incomplete input), 412 Precondition Failed is a `Conflict` via `NewConflict(...).WithHTTPStatus(412)` (a state clash — refresh and reapply), and 304 Not Modified is a success-path response, not an error — which is how the ETag middleware above produces it.

### What's new since your pin

The [CHANGELOG](CHANGELOG.md) has every entry. What matters when you upgrade an older pin:

| Since      | What you get                                                                                                                                                                                                                                                                                           |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| v1.7.0     | `NewServerListener` to serve a listener you bound yourself; `Shutdown` before `Start` is a no-op; no filesystem `replace` in the published `go.mod`                                                                                                                                                    |
| v1.8.0     | The `apidiff` gate that freezes the v1 API; `Nonce` logs a double-CSP writer                                                                                                                                                                                                                           |
| v1.9.0     | `http.Pusher` delegation through the writer wrappers; `KeyedRateLimiterConfig.Now` clock seam; CSRF treats `QUERY` as safe; Compression keeps Content-Type sniffing                                                                                                                                    |
| endpoints  | The `endpoints` sub-module (`v0.1.0`, 2026-11-06): route registration plus a `GET /endpoints` listing                                                                                                                                                                                                  |
| Unreleased | CI toolchain pins at go1.27.4 (GO-2026-6859, relevant to `MaxBodySize`); the `endpoints` listing honors every `Accept` header line; `ResponseRecorder` is transparent to `http.ResponseController` (`Unwrap`, `FlushError`); `KeyedWindowCounter` counts failures or sends per key with peek and reset |

Removed earlier: `TokenBucketLimiter` and `RateLimit()` left in v1.1.0 (see the [migration guide](docs/migrating-to-keyed-rate-limiter.md)); the `ETag()` adapter left in v1.1.0, use `etag.New` from go-etag. The [v1 migration guide](docs/migrating-to-v1.2.md) covers the move to v1.

Further reading: [benchmarks](docs/benchmarks.md), [the v1 stability contract](docs/v1-stability.md), [composing middleware bundles](docs/integrations/compose-bundles.md), and the guides for [x/text language matching](docs/integrations/x-text.md) and [go-i18n](docs/integrations/go-i18n.md).

## API

| Function                            | Signature                                                                              | Purpose                                                                       | Guide                                               |
| ----------------------------------- | -------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- | --------------------------------------------------- |
| CORS                                | `func(CORSConfig) func(http.Handler) http.Handler`                                     | CORS middleware factory                                                       | [CORS](#cors-middleware)                            |
| DefaultCORSConfig                   | `func() CORSConfig`                                                                    | Permissive dev config (allows all origins)                                    | [CORS](#cors-middleware)                            |
| ClientIP                            | `func(*http.Request) string`                                                           | Extract client IP from proxied request                                        | [Reverse proxy](docs/integrations/reverse-proxy.md) |
| ClientIPMiddleware                  | `func(http.Handler) http.Handler`                                                      | Store client IP in request context                                            | [Reverse proxy](docs/integrations/reverse-proxy.md) |
| ClientIPFromContext                 | `func(context.Context) string`                                                         | Retrieve stored client IP                                                     | [Reverse proxy](docs/integrations/reverse-proxy.md) |
| WithClientIP                        | `func(context.Context, string) context.Context`                                        | Store client IP in context                                                    | [Reverse proxy](docs/integrations/reverse-proxy.md) |
| NewResponseRecorder                 | `func(http.ResponseWriter) *ResponseRecorder`                                          | Wrap writer to capture status                                                 | [Recording](#response-recording)                    |
| Chain                               | `func(http.Handler, ...func(http.Handler) http.Handler) http.Handler`                  | Compose middleware                                                            | [Chaining](#middleware-chaining)                    |
| Compose                             | `func(...Middleware) Middleware`                                                       | Reusable middleware bundle (first = outermost)                                | [Chaining](#middleware-chaining)                    |
| SecurityHeaders                     | `func(SecurityHeadersConfig) func(http.Handler) http.Handler`                          | Security response headers                                                     | [Security headers](#security-headers)               |
| DefaultSecurityHeadersConfig        | `func() SecurityHeadersConfig`                                                         | Sensible security defaults                                                    | [Security headers](#security-headers)               |
| RequestID                           | `func(RequestIDConfig) func(http.Handler) http.Handler`                                | Request ID propagation/generation                                             |                                                     |
| DefaultRequestIDConfig              | `func() RequestIDConfig`                                                               | Default X-Request-ID config                                                   |                                                     |
| RequestIDFromContext                | `func(context.Context) string`                                                         | Retrieve stored request ID                                                    |                                                     |
| Recovery                            | `func(*slog.Logger) func(http.Handler) http.Handler`                                   | Panic recovery                                                                | [Recovery](#panic-recovery)                         |
| RecoveryWithConfig                  | `func(RecoveryConfig) Middleware`                                                      | Panic recovery with an `OnPanic` observability hook                           | [Recovery](#panic-recovery)                         |
| Timeout                             | `func(time.Duration) func(http.Handler) http.Handler`                                  | Request deadline enforcement                                                  | [Timeout](#request-timeout)                         |
| Logging                             | `func(*slog.Logger) func(http.Handler) http.Handler`                                   | Structured request logging                                                    | [Logging](#structured-logging)                      |
| LoggingFromContext                  | `func(*slog.Logger, func(context.Context) *slog.Logger) Middleware`                    | Request logging with the logger resolved per request from context             | [Logging](#structured-logging)                      |
| MaxBodySize                         | `func(int64) func(http.Handler) http.Handler`                                          | Request body size limit                                                       | [Body size limit](#request-body-size-limit)         |
| `MaxBodySizeMiddleware`             | `func(MaxBodySizeConfig) Middleware`                                                   | Body size limit from a validated config                                       | [Body size limit](#request-body-size-limit)         |
| `DefaultMaxBodySizeConfig`          | `func() MaxBodySizeConfig`                                                             | 1 MiB limit                                                                   | [Body size limit](#request-body-size-limit)         |
| Compression                         | `func(CompressionConfig) func(http.Handler) http.Handler`                              | Negotiated response compression                                               | [Compression](#response-compression)                |
| DefaultCompressionConfig            | `func() CompressionConfig`                                                             | gzip/deflate defaults                                                         | [Compression](#response-compression)                |
| DefaultWriterFactories              | `func() map[string]WriterFactory`                                                      | Built-in gzip/deflate/identity factories                                      | [Compression](#response-compression)                |
| DefaultWriterFactoriesForLevel      | `func(int) map[string]WriterFactory`                                                   | Built-in factories at a given compression level                               | [Compression](#response-compression)                |
| GzipWriterFactory                   | `func(int) WriterFactory`                                                              | Stdlib gzip factory at a given level                                          | [Compression](#response-compression)                |
| DeflateWriterFactory                | `func(int) WriterFactory`                                                              | Stdlib flate/raw-deflate factory                                              | [Compression](#response-compression)                |
| DefaultIncompressibleTypes          | `func() []string`                                                                      | Default content-type deny-list for compression                                | [Compression](#response-compression)                |
| Decompression                       | `func(DecompressionConfig) func(http.Handler) http.Handler`                            | Request body decompression + bomb protection                                  | [Decompression](#request-body-decompression)        |
| DefaultDecompressionConfig          | `func() DecompressionConfig`                                                           | gzip/deflate defaults                                                         | [Decompression](#request-body-decompression)        |
| KeyedRateLimiterMiddleware          | `func(KeyedRateLimiterConfig) func(http.Handler) http.Handler`                         | Per-key rate limiting with eviction                                           | [Rate limiting](#rate-limiting)                     |
| Language                            | `func(LanguageConfig) func(http.Handler) http.Handler`                                 | Content-language negotiation (Content-Language + Vary stamping)               | [Language](#content-language-negotiation)           |
| `DefaultLanguageConfig`             | `func() LanguageConfig`                                                                | Default language config (Accept-Language only)                                | [Language](#content-language-negotiation)           |
| `LanguageExtractorFromAcceptHeader` | `func() LanguageExtractor`                                                             | Extract candidate tags from `Accept-Language`                                 | [Language](#content-language-negotiation)           |
| `LanguageExtractorFromCookie`       | `func(name string) LanguageExtractor`                                                  | Extract the tag from a cookie                                                 | [Language](#content-language-negotiation)           |
| `LanguageExtractorFromQuery`        | `func(param string) LanguageExtractor`                                                 | Extract the tag from a query parameter                                        | [Language](#content-language-negotiation)           |
| `LanguageExtractorFromPathPrefix`   | `func(prefixes map[string]string) LanguageExtractor`                                   | Extract the tag from a path prefix map                                        | [Language](#content-language-negotiation)           |
| `LanguageFromRequest`               | `func(*http.Request) string`                                                           | Negotiated tag for the request                                                | [Language](#content-language-negotiation)           |
| `LanguageFromContext`               | `func(context.Context) string`                                                         | Negotiated tag stored in the context                                          | [Language](#content-language-negotiation)           |
| `WithLanguage`                      | `func(context.Context, string) context.Context`                                        | Store a negotiated tag in a context                                           | [Language](#content-language-negotiation)           |
| NewKeyedRateLimiter                 | `func(KeyedRateLimiterConfig) *KeyedRateLimiter`                                       | Rate limiter with monitoring API                                              | [Rate limiting](#rate-limiting)                     |
| DefaultKeyedRateLimiterConfig       | `func() KeyedRateLimiterConfig`                                                        | Default per-key rate limit config                                             | [Rate limiting](#rate-limiting)                     |
| NewKeyedWindowCounter               | `func(KeyedWindowCounterConfig) *KeyedWindowCounter`                                   | Per-key event counting in fixed windows, with peek and reset                  | [Rate limiting](#rate-limiting)                     |
| KeyExtractorFromTrustedClientIP     | `func([]string) (KeyExtractor, error)`                                                 | Client-IP keying gated by trusted-proxy CIDRs                                 | [Reverse proxy](docs/integrations/reverse-proxy.md) |
| `KeyExtractorFromRemoteAddr`        | `func() KeyExtractor`                                                                  | Rate-limit key from `RemoteAddr`, ignoring proxy headers                      | [Reverse proxy](docs/integrations/reverse-proxy.md) |
| ParseTrustedProxies                 | `func([]string) (TrustedProxySet, error)`                                              | Parsed, immutable trusted-proxy set (`.ClientIP`/`.Contains`/`.KeyExtractor`) | [Reverse proxy](docs/integrations/reverse-proxy.md) |
| CSRFMiddleware                      | `func(CSRFConfig) func(http.Handler) http.Handler`                                     | CSRF protection middleware                                                    | [CSRF](#csrf-protection)                            |
| CSRFResponseHeaderMiddleware        | `func(http.Handler) http.Handler`                                                      | Auto-set CSRF token in response header                                        | [CSRF](#csrf-protection)                            |
| `CSRFTestToken`                     | `func(func(http.Handler) http.Handler) (string, *http.Cookie)`                         | Token and cookie a test can present to the CSRF middleware                    | [CSRF](#csrf-protection)                            |
| `CSRFTokenFromRequest`              | `func(*http.Request) string`                                                           | Token from the request header or cookie                                       | [CSRF](#csrf-protection)                            |
| `CSRFTokenFromContext`              | `func(context.Context) string`                                                         | Token stored in the request context                                           | [CSRF](#csrf-protection)                            |
| `WithCSRFToken`                     | `func(context.Context, string) context.Context`                                        | Store a CSRF token in a context                                               | [CSRF](#csrf-protection)                            |
| `TranslateCSRFHeaders`              | `func(*http.Request, CSRFConfig)`                                                      | Map HTMX-style CSRF headers to the configured header name                     | [CSRF](#csrf-protection)                            |
| `ConfigureNosurfHandler`            | `func(*nosurf.CSRFHandler, CSRFConfig)`                                                | Verbatim low-level nosurf configuration                                       | [CSRF](#csrf-protection)                            |
| `ForbiddenHandler`                  | `func(http.ResponseWriter, *http.Request, error)`                                      | Default 403 failure handler for rejected CSRF requests                        | [CSRF](#csrf-protection)                            |
| Nonce                               | `func(NonceConfig) func(http.Handler) http.Handler`                                    | Per-request CSP nonce (context + optional CSP header)                         | [CSP nonce](#csp-nonce)                             |
| DefaultNonceConfig                  | `func() NonceConfig`                                                                   | Default CSP nonce config (20 bytes)                                           | [CSP nonce](#csp-nonce)                             |
| NonceAttr                           | `func(*http.Request) string`                                                           | Ready-to-use `nonce="..."` HTML attribute                                     | [CSP nonce](#csp-nonce)                             |
| `NonceFromContext`                  | `func(context.Context) string`                                                         | CSP nonce stored in the context                                               | [CSP nonce](#csp-nonce)                             |
| ValidateCSRF                        | `func(*http.Request, CSRFConfig) (bool, *httptest.ResponseRecorder)`                   | Standalone CSRF validation                                                    | [CSRF](#csrf-protection)                            |
| ServerTimingMiddleware              | `func() func(http.Handler) http.Handler`                                               | W3C Server-Timing middleware (`server_timing` module)                         | [Server](#http-server)                              |
| ServerTimingMiddlewareWhen          | `func(func(*http.Request) bool) func(http.Handler) http.Handler`                       | Conditional Server-Timing (`server_timing` module)                            | [Server](#http-server)                              |
| endpoints.NewRegistry               | `func() *endpoints.Registry`                                                           | Route registry for the `/endpoints` listing (`endpoints` module)              | [Endpoints](#endpoints-listing)                     |
| endpoints.Registry.Handle           | `func(*http.ServeMux, string, http.Handler, string) error`                             | Mount a handler on the mux AND record its route                               | [Endpoints](#endpoints-listing)                     |
| endpoints.Registry.HandleFunc       | `func(*http.ServeMux, string, func(http.ResponseWriter, *http.Request), string) error` | `Handle` for a bare handler function                                          | [Endpoints](#endpoints-listing)                     |
| endpoints.Registry.Routes           | `func() []endpoints.Route`                                                             | Registered routes, sorted defensive copy                                      | [Endpoints](#endpoints-listing)                     |
| endpoints.Registry.Handler          | `func() http.Handler`                                                                  | The content-negotiated listing handler (GET/HEAD, 405 otherwise)              | [Endpoints](#endpoints-listing)                     |
| endpoints.Register                  | `func(*http.ServeMux, *endpoints.Registry) error`                                      | Mount the listing at `DefaultPattern` (`GET /endpoints`)                      | [Endpoints](#endpoints-listing)                     |
| endpoints.Route                     | `struct { Method, Pattern, Summary string }`                                           | One recorded route                                                            | [Endpoints](#endpoints-listing)                     |
| endpoints.Response                  | `struct { Endpoints []endpoints.Route }`                                               | Listing payload rendered as JSON or HTML                                      | [Endpoints](#endpoints-listing)                     |
| endpoints.DefaultPattern            | `const "GET /endpoints"`                                                               | Pattern `Register` mounts by default                                          | [Endpoints](#endpoints-listing)                     |
| ParseUintQuery                      | `func(*http.Request, string) uint`                                                     | Parse uint from query param                                                   | —                                                   |
| Metrics                             | `func(MetricsConfig) func(http.Handler) http.Handler`                                  | Request metrics recording                                                     | [Metrics](#request-metrics)                         |
| DefaultMetricsConfig                | `func() MetricsConfig`                                                                 | Default metrics config                                                        | [Metrics](#request-metrics)                         |
| NewMiddlewareStack                  | `func() *MiddlewareStack`                                                              | Named middleware stack builder                                                | [Chaining](#middleware-chaining)                    |
| MiddlewareStack.Middleware()        | `func() Middleware`                                                                    | Nest the whole stack as one middleware                                        | [Chaining](#middleware-chaining)                    |
| `MiddlewareStack.Add`               | `func(string, Middleware) error`                                                       | Append a named middleware; rejects duplicates and empty names                 | [Chaining](#middleware-chaining)                    |
| `MiddlewareStack.Names`             | `func() []string`                                                                      | Middleware names in order                                                     | [Chaining](#middleware-chaining)                    |
| `MiddlewareStack.Validate`          | `func() error`                                                                         | Ordering check: Recovery first when present                                   | [Chaining](#middleware-chaining)                    |
| `MiddlewareStack.Build`             | `func(http.Handler) http.Handler`                                                      | Apply the stack to a handler, outermost first                                 | [Chaining](#middleware-chaining)                    |
| MiddlewareFunc.Then                 | `func(http.Handler) http.Handler`                                                      | Value-level chaining; nil wires a 500-stub handler                            | [Chaining](#middleware-chaining)                    |
| DetectCapabilities                  | `func(http.ResponseWriter) Capabilities`                                               | Report Hijacker/Flusher/Pusher support                                        | [Recording](#response-recording)                    |
| RegisterErrorClassifications        | `func()`                                                                               | Register stdlib error sentinels + templates                                   | [Errors](#handling-errors-from-httputil)            |
| `CodeOf`                            | `func(error) (Code, bool)`                                                             | Error code of a classified error                                              | [Errors](#handling-errors-from-httputil)            |
| `DomainOf`                          | `func(error) (Domain, bool)`                                                           | Component domain of a classified error                                        | [Errors](#handling-errors-from-httputil)            |
| `InDomain`                          | `func(error, Domain) bool`                                                             | Report whether an error belongs to a component                                | [Errors](#handling-errors-from-httputil)            |
| NewServer                           | `func(ServerConfig, http.Handler) (*Server, error)`                                    | Configurable HTTP server with timeouts                                        | [Server](#http-server)                              |
| NewServerListener                   | `func(net.Listener, ServerConfig, http.Handler) (*Server, error)`                      | Serve on a caller-bound listener (wrappers own the bind)                      | [Server](#http-server)                              |
| Server.ListenerAddr()               | `func() (net.Addr, bool)`                                                              | Resolved listener address (`:0` → real port); false when not listening        | [Server](#http-server)                              |
| DefaultServerConfig                 | `func() ServerConfig`                                                                  | Sensible server timeout defaults                                              | [Server](#http-server)                              |
| RegisterHealth                      | `func(*http.ServeMux)`                                                                 | Register `/health`, `/health/live`, `/health/ready`                           | [Health](#health-checks)                            |
| HealthHandler                       | `func() http.HandlerFunc`                                                              | Simple `{"status":"up"}` handler                                              | [Health](#health-checks)                            |
| LiveHandler                         | `func() http.HandlerFunc`                                                              | Kubernetes liveness probe handler                                             | [Health](#health-checks)                            |
| ReadyHandler                        | `func() http.HandlerFunc`                                                              | Kubernetes readiness probe handler                                            | [Health](#health-checks)                            |
| ReadyHandlerWithProbe               | `func(func() bool) http.HandlerFunc`                                                   | Readiness with dependency probe (200/503)                                     | [Health](#health-checks)                            |
| `httpspec.Run`                      | `func(*testing.T, http.Handler, ...Option)`                                            | Run the standard HTTP behavior specs as parallel subtests                     | [Spec suite](#behavioral-spec-suite)                |
| `httpspec.RunSerial`                | `func(*testing.T, http.Handler, ...Option)`                                            | Same specs, run serially                                                      | [Spec suite](#behavioral-spec-suite)                |
| `httpspec.RunTracing`               | `func(*testing.T, func(http.Handler) http.Handler)`                                    | Prove a middleware propagates trace context                                   | [Spec suite](#behavioral-spec-suite)                |

### `CORSConfig` fields

| Field                 | Type       | Default                                                | Description                                                                                                                                         |
| --------------------- | ---------- | ------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `AllowedOrigins`      | `[]string` | `["*"]`                                                | Origins permitted in CORS responses (supports `*.example.com`); a literal `"*"` entry reflects every origin and is rejected with `AllowCredentials` |
| `AllowedMethods`      | `[]string` | `["GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"]` | Allowed HTTP methods                                                                                                                                |
| `AllowedHeaders`      | `[]string` | `["Content-Type", "Authorization", "X-Request-ID"]`    | Accepted request headers                                                                                                                            |
| `ExposedHeaders`      | `[]string` | `[]`                                                   | Headers the browser may access                                                                                                                      |
| `AllowCredentials`    | `bool`     | `false`                                                | Whether to send credentials; rejected with a wildcard origin in either form                                                                         |
| `MaxAge`              | `int`      | `86400`                                                | Preflight cache duration in seconds                                                                                                                 |
| `AllowAllOrigins`     | `bool`     | `true`                                                 | Respond with `*` for any origin; cannot be combined with `AllowCredentials` (rejected by `Validate()`)                                              |
| `OptionsPassthrough`  | `bool`     | `false`                                                | Forward OPTIONS to the next handler                                                                                                                 |
| `DenyUnmatched`       | `bool`     | `true`                                                 | Withhold `Allow-Origin` for origins not in `AllowedOrigins` (secure by default)                                                                     |
| `AllowPrivateNetwork` | `bool`     | `false`                                                | Answer Chrome Local Network Access preflights (preflight responses only)                                                                            |

`AllowPrivateNetwork` is independent of origin matching: a denied-origin preflight (`DenyUnmatched`, no `Allow-Origin`) still carries the header — the browser already fails that response at the missing `Allow-Origin`, so no capability is granted. Note the `MaxAge` interplay: browsers cache preflight results (including the LNA grant) for `Access-Control-Max-Age` seconds, so lowering `MaxAge` also shortens how long an LNA allowance survives a config rollback.

### `ResponseRecorder` methods

| Method                            | Returns                                | Description                                                                                                                      |
| --------------------------------- | -------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `Status()`                        | `int`                                  | Captured status code (0 if `WriteHeader` not called)                                                                             |
| `WroteHeader()`                   | `bool`                                 | Whether `WriteHeader` was called                                                                                                 |
| `HeaderSnapshot()`                | `http.Header`                          | Isolated copy of response headers                                                                                                |
| `WriteHeader(int)`                | —                                      | Capture status and delegate                                                                                                      |
| `Write([]byte)`                   | `(int, error)`                         | Write body, implicitly set 200                                                                                                   |
| `Flush()`                         | —                                      | Delegate if underlying writer supports `http.Flusher`; the outcome is discarded                                                  |
| `FlushError()`                    | `error`                                | Flush through the wrapped chain and report the failure: `http.flush_failed` (Transient), `http.flush_unsupported` (no `Flusher`) |
| `Hijack()`                        | `(net.Conn, *bufio.ReadWriter, error)` | Delegate if underlying writer supports `http.Hijacker`                                                                           |
| `Push(string, *http.PushOptions)` | `error`                                | Delegate an HTTP/2 server push; classified `http.push_unsupported` when the underlying writer lacks `http.Pusher`                |
| `Unwrap()`                        | `http.ResponseWriter`                  | Expose the wrapped writer, so `http.ResponseController` reaches its deadlines and `EnableFullDuplex`                             |

### `CompressionConfig` fields

| Field                 | Type                       | Default                        | Description                                                                                     |
| --------------------- | -------------------------- | ------------------------------ | ----------------------------------------------------------------------------------------------- |
| `MinSize`             | `int`                      | `512`                          | Minimum response body size before compression is attempted                                      |
| `Level`               | `int`                      | `gzip.DefaultCompression`      | Compression level used when `WriterFactories` is not supplied; applies to both gzip and deflate |
| `WriterFactories`     | `map[string]WriterFactory` | gzip, deflate, identity        | Encoding-name → factory map; replace or extend                                                  |
| `IncompressibleTypes` | `[]string`                 | `DefaultIncompressibleTypes()` | Content-types to skip (nil = defaults, empty = compress all)                                    |

### `DecompressionConfig` fields

| Field                  | Type       | Default       | Description                                                                                                           |
| ---------------------- | ---------- | ------------- | --------------------------------------------------------------------------------------------------------------------- |
| `Encodings`            | `[]string` | gzip, deflate | Request body encodings to decompress; empty = both defaults                                                           |
| `MaxDecompressionSize` | `int64`    | `16777216`    | Max decompressed body size in bytes to prevent zip bombs (16 MiB); 0 selects the 16 MiB default (no unlimited option) |

### `KeyedRateLimiterConfig` fields

| Field              | Type                          | Default                      | Description                                                                                                                   |
| ------------------ | ----------------------------- | ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `Limit`            | `uint`                        | `100`                        | Maximum requests per `Window` per key                                                                                         |
| `Window`           | `time.Duration`               | `1m`                         | Time window for the limit                                                                                                     |
| `Burst`            | `uint`                        | `0` (= Limit)                | Maximum burst size (can exceed Limit)                                                                                         |
| `KeyExtractor`     | `KeyExtractor`                | `KeyExtractorFromClientIP()` | Extracts the rate-limit key from the request                                                                                  |
| `TTL`              | `time.Duration`               | `10m`                        | How long idle entries are kept before eviction                                                                                |
| `MaxKeys`          | `uint`                        | `0` (unbounded)              | Caps tracked keys; oldest evicted at capacity                                                                                 |
| `OnAllowed`        | `func(*http.Request)`         | `nil`                        | Callback when a request passes                                                                                                |
| `OnRejected`       | `func(*http.Request, string)` | `nil`                        | Callback when rejected (receives retryAfter)                                                                                  |
| `RejectionHandler` | `func(w, r, retryAfter)`      | `nil` (429 + Retry-After)    | Custom handler for rejected requests                                                                                          |
| `Now`              | `func() time.Time`            | `nil` (= `time.Now`)         | Injected clock: controls refill, last-use stamps, and TTL eviction — tests advance time deterministically instead of sleeping |

### `KeyedWindowCounterConfig` fields

| Field     | Type               | Default              | Description                                                                                                   |
| --------- | ------------------ | -------------------- | ------------------------------------------------------------------------------------------------------------- |
| `Limit`   | `uint`             | `100`                | Maximum events counted per `Window` per key; above `math.MaxInt32` is logged and clamped                      |
| `Window`  | `time.Duration`    | `1m`                 | Fixed period a count lives in, anchored at the key's first recorded event; the budget returns in full         |
| `MaxKeys` | `uint`             | `0` (unbounded)      | Caps tracked keys; at capacity the window closest to expiry is evicted                                        |
| `Now`     | `func() time.Time` | `nil` (= `time.Now`) | Injected clock: anchors windows, decides expiry, drives the lazy sweep — tests advance time deterministically |

### `KeyedWindowCounter` methods

| Method           | Returns                 | Description                                                                                                       |
| ---------------- | ----------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `Record(key)`    | `CountDecision`         | Count one event: `Allowed`, `Remaining` (0 also for the event that uses the last unit), `RetryAfter` when refused |
| `Remaining(key)` | `int`                   | Events the key may still record; the full `Limit` with no live window; records nothing                            |
| `Blocked(key)`   | `(time.Duration, bool)` | Whether the window is exhausted, and how long until it expires; records nothing                                   |
| `Reset(key)`     | —                       | Discard the key's window, so the next event starts fresh with the full budget                                     |
| `ActiveKeys()`   | `int`                   | Tracked keys, including expired windows not yet swept                                                             |

### `CSRFConfig` fields

| Field                            | Type            | Default            | Description                                                                                                                                       |
| -------------------------------- | --------------- | ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| `CookieName`                     | `string`        | `"csrf_token"`     | Name of the CSRF cookie                                                                                                                           |
| `HeaderName`                     | `string`        | `"X-Csrf-Token"`   | Request header containing the CSRF token (canonical MIME spelling; header names are case-insensitive on the wire)                                 |
| `FieldName`                      | `string`        | `"csrf_token"`     | Form field name for the CSRF token                                                                                                                |
| `MaxAge`                         | `time.Duration` | `24h`              | Cookie max age                                                                                                                                    |
| `Secure`                         | `bool`          | `false`            | Sets the Secure flag on the cookie (set `true` in production; with `SameSite=None` the constructor falls back to `Secure=true`)                   |
| `SameSite`                       | `http.SameSite` | `SameSiteLaxMode`  | SameSite attribute on the cookie                                                                                                                  |
| `Domain`                         | `string`        | `""` (host-only)   | Cookie domain                                                                                                                                     |
| `Path`                           | `string`        | `"/"`              | Cookie path                                                                                                                                       |
| `TrustedOrigins`                 | `[]string`      | `nil`              | Origins allowed for cross-domain CSRF (each must be a `scheme://host` origin; parsing is all-or-nothing — one bad entry means no trusted origins) |
| `TrustedProxies`                 | `[]string`      | `nil`              | IP/CIDR of reverse proxies that may strip origin headers                                                                                          |
| `AllowPlaintextBypass`           | `bool`          | `false`            | Allow plaintext-HTTP origin bypass for all non-TLS requests (insecure)                                                                            |
| `BootLogUntrustedForwardedProto` | `bool`          | `false`            | Opt-in boot warning when `TrustedProxies` is empty (XFP trust path silently inactive behind a TLS-terminating proxy)                              |
| `AllowInsecureSameSiteNone`      | `bool`          | `false`            | Keep `SameSite=None` without `Secure` instead of the `Secure=true` fallback (legacy clients only; browsers refuse to store the cookie)            |
| `ErrorHandler`                   | `ErrorHandler`  | `nil` (403 + body) | Custom handler for CSRF validation failures                                                                                                       |

When `SameSite` is `None` and `Secure` is false, `CSRFMiddleware` (and `InvalidateCSRFCookie`) fall back to `Secure=true` at construction instead of honoring the combination verbatim: rfc6265bis §5.7 makes such cookies unstorable in current browsers, so the previously-honored misconfiguration meant every state-changing browser request failed CSRF validation. The fallback keeps the `None` intent (cross-site cookies still work on HTTPS deployments), logs `csrf_samesite_insecure`, and is skipped verbatim with `AllowInsecureSameSiteNone: true` for legacy-client deployments. `ConfigureNosurfHandler` applies no fallback — it is the verbatim low-level configurator.

### `MetricsConfig` fields

| Field      | Type                         | Default              | Description                                     |
| ---------- | ---------------------------- | -------------------- | ----------------------------------------------- |
| `Recorder` | `MetricsRecorder`            | `nil`                | Receives one observation per request (required) |
| `PathFunc` | `func(*http.Request) string` | `nil` (`r.URL.Path`) | Extracts the path to record from the request    |

### `SecurityHeadersConfig` fields

| Field                     | Type     | Default                             | Description                                         |
| ------------------------- | -------- | ----------------------------------- | --------------------------------------------------- |
| `ContentTypeNosniff`      | `bool`   | `true`                              | Set `X-Content-Type-Options: nosniff`               |
| `FrameOptions`            | `string` | `"DENY"`                            | `X-Frame-Options` value (empty = header omitted)    |
| `StrictTransportSecurity` | `string` | `""`                                | `Strict-Transport-Security` value (empty = omitted) |
| `ReferrerPolicy`          | `string` | `"strict-origin-when-cross-origin"` | `Referrer-Policy` value (empty = omitted)           |
| `ContentSecurityPolicy`   | `string` | `""`                                | `Content-Security-Policy` value (empty = omitted)   |

### `RequestIDConfig` fields

| Field            | Type            | Default          | Description                                             |
| ---------------- | --------------- | ---------------- | ------------------------------------------------------- |
| `ResponseHeader` | `string`        | `"X-Request-ID"` | Response header to set with the resolved request ID     |
| `GenerateID`     | `func() string` | Time-ordered hex | ID generator invoked when no incoming header is present |
| `IncomingHeader` | `string`        | `"X-Request-ID"` | Incoming request header to read the upstream ID from    |

### `ServerConfig` fields

| Field               | Type            | Default   | Description                                                                                                                                                        |
| ------------------- | --------------- | --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `Addr`              | `string`        | `":8080"` | Listen address                                                                                                                                                     |
| `ReadTimeout`       | `time.Duration` | `10s`     | Maximum duration for reading the entire request                                                                                                                    |
| `ReadHeaderTimeout` | `time.Duration` | `5s`      | Maximum duration for reading request headers; keep non-zero on internet-facing servers (slow clients otherwise hold connections open)                              |
| `WriteTimeout`      | `time.Duration` | `30s`     | Maximum duration for a response write; ends SSE and other streams, so set `0` on a server that streams (see the [streaming guide](docs/integrations/streaming.md)) |
| `IdleTimeout`       | `time.Duration` | `60s`     | Maximum time to wait for the next request on a connection                                                                                                          |

## Handling errors from httputil

Every error this package produces is classified via [go-error-family](https://github.com/larsartmann/go-error-family): it carries a machine-readable code (`cors.max_age_negative`), a behavioral family (`Rejection`, `Transient`, ...), and factual context (the offending field value). Three questions cover every consumer need:

```go
// 1. Which component failed? Match by domain (the code's prefix).
if httputil.InDomain(err, httputil.Domain("cors")) {
    // a CORS misconfiguration, not a network failure
}

// Route a CSRF rejection by its exact code — e.g. a 403 carrying
// csrf.origin_attestation_conflict means a client sent a forged
// Sec-Fetch-Site: same-origin attestation next to a cross-origin Origin.
// That is forged client input (Rejection family): fix or block the client,
// never retry.
if httputil.InDomain(err, httputil.Domain("csrf")) {
    if coded, ok := errors.AsType[errorfamily.Coded](err); ok &&
        coded.ErrorCode() == "csrf.origin_attestation_conflict" {
        log.Printf("forged CSRF attestation from %s", r.RemoteAddr)
    }
}

// 2. What is the exact failure? Read the code via the Coded interface.
if coded, ok := errors.AsType[errorfamily.Coded](err); ok {
    log.Printf("code=%s", coded.ErrorCode()) // e.g. "server.timeout_ordering"
}

// 3. Should I retry? Ask the family.
if errorfamily.IsRetryable(err) { backoffAndRetry(err) }
```

Conventions:

- **Codes are hierarchical**: `domain.specific_failure` (e.g. `compression.qvalue_too_large`). Config-validation codes are `Rejection` (fix the config, never retry); runtime write/hijack failures are `Transient`; shutdown and pool-contract violations are `Infrastructure`.
- **Sentinels still work**: `errors.Is(err, ErrCSRFInvalid)` matches by code and family, including through wrapped chains.
- **Message templates**: call `httputil.RegisterErrorClassifications()` once at startup to register user-facing `what/why/fix/escape` templates for every code; retrieve them with `errorfamily.TemplateForCode`.
- **Constructor logging**: middleware constructors log invalid configs (validate-and-log, not abort) with structured `code`, `family`, and `domain` fields, so log pipelines can route misconfigurations without parsing messages.

## Design

- **Stdlib-first** — all middleware uses `func(http.Handler) http.Handler`, compatible with any Go HTTP framework
- **Round-trip fuzz invariants** — every response-transforming middleware ships a decode-and-compare fuzz invariant (e.g. `FuzzCompression` gunzips every negotiated-gzip response and compares bytes); the invariant caught a real exact-fill duplication bug that 96.9% line coverage had missed. The nightly fuzz workflow runs all 30 of the repo's fuzz targets at 5 minutes each in CI.
- **Classified errors** — `ResponseRecorder` errors carry behavioral families (Transient, Infrastructure) and structured context via [go-error-family](https://github.com/larsartmann/go-error-family) for observability and retry logic
- **Minimal dependencies** — `go-error-family` (same author, zero transitive deps), `go-etag` (same author, ETag conditional requests), `golang.org/x/time` (canonical Go rate-limit extension), and `justinas/nosurf` (CSRF protection). Brotli and zstd are kept out of the dependency set; plug them in through `WriterFactory` (see [Compression Extensibility](#compression-extensibility)). See [Modules and dependencies](#modules-and-dependencies) for what each import compiles.

### Middleware Ordering

`Chain` applies middleware in **reverse declaration order** so the first argument is outermost:

```go
handler := Chain(mux,
    Recovery(logger),                  // outermost: the position MiddlewareStack.Validate() requires
    RequestID(DefaultRequestIDConfig()), // before Logging: the log line carries request_id
    Logging(logger),
    Timeout(30*time.Second),           // enforces deadline
    SecurityHeaders(DefaultSecurityHeadersConfig()),
    Nonce(DefaultNonceConfig()),       // after SecurityHeaders so nonce CSP wins
    CORS(DefaultCORSConfig()),
)
```

Two facts behind the first three lines, both pinned by the `Example_recipes_*` tests: `MiddlewareStack.Validate()` rejects any chain in which `Recovery` is not first (`stack.recovery_not_first`), and `Logging` only logs `request_id` when `RequestID` runs outside it, because the ID travels on the inner request.

**Ordering at a glance** (outermost first):

```mermaid
flowchart LR
    A[Recovery] --> B[RequestID] --> C[Logging] --> D[Timeout] --> E[SecurityHeaders]
    E --> F[Nonce] --> G[CORS] --> H[KeyedRateLimiter] --> I[Decompression] --> J[MaxBodySize]
    J --> K[CSRF] --> L[Compression] --> M[ETag] --> N[Mux]
```

**Placement rules:**

- `Recovery` is outermost. `RequestID` sits directly inside it, outside `Logging`.
- `Nonce` runs inside `SecurityHeaders`, so the nonce-bearing CSP replaces any static policy.
- `CORS` stays outside the limiter and `CSRF`, so preflights are answered without spending a token.
- `Decompression` runs outside `MaxBodySize`, so the cap applies to decompressed bytes.
- `MaxBodySize` runs outside `CSRF`, so oversized bodies are rejected before a token check reads them.
- `ETag` runs inside `Compression` (see below) and inside `Language` (see [Content Language Negotiation](#content-language-negotiation)).
- Leave out `Timeout` on streaming routes; a deadline ends the stream.

**Decompression** should be placed outer so downstream middleware (e.g., `MaxBodySize`) sees the decompressed body size:

```go
// Decompression outer: handlers see decompressed bytes.
// MaxBodySize limits the decompressed size, not the compressed size.
handler := Chain(mux, Decompression(cfg), MaxBodySize(1<<20))
```

> **Security:** `MaxBodySize` wraps `http.MaxBytesReader`. Go < 1.27.4 ships GO-2026-6859 / CVE-2026-97054 (HTTP/1 crash from an unsynchronized `Connection: close` write in `MaxBytesReader` under concurrent body reads and header writes). Build on **go1.27.4+** when using `MaxBodySize`; this repo's CI pins enforce that for its own pipelines.

**ETag** must be placed inside (after) `Compression` so it hashes the uncompressed body. If placed before `Compression`, the ETag would be computed over the compressed bytes — different content encodings on the wire would yield different ETags for the same logical resource, defeating conditional caching:

```go
// Compression outer, ETag inner: ETag hashes the body the handler produced,
// not the bytes that left over the wire. All clients see the same ETag value
// regardless of which Accept-Encoding they negotiated.
handler := Chain(mux, Compression(cfg), etag.New(etag.DefaultETagConfig()))
```

### Compression Extensibility

The default configuration supports **gzip and deflate**. Brotli, zstd, and other modern encodings are supported via the `WriterFactory` plugin interface without adding dependencies to the core library.

```go
cfg := httputil.DefaultCompressionConfig()
cfg.WriterFactories["zstd"] = func(dst io.Writer) (io.WriteCloser, error) {
    return zstd.NewWriter(dst)
}
handler := httputil.Compression(cfg)(mux)
```

This keeps the core package dependency-free while allowing you to plug in any encoder that implements `io.WriteCloser`.

For a complete guide including pool reuse and brotli/zstd patterns, see the [compression extensibility example](docs/integrations/brotli-zstd.md).

### Framework Integration

httputil composes cleanly with declarative API frameworks like [Huma](https://huma.rocks/), which generates OpenAPI 3.1 + JSON Schema from Go types but deliberately ships no middleware. Both target the same Go 1.22+ `http.ServeMux` via the [`humago`](https://pkg.go.dev/github.com/danielgtaylor/huma/v2/adapters/humago) adapter — no third-party router required:

```go
router := http.NewServeMux()
api := humago.New(router, huma.DefaultConfig("My API", "1.0.0"))
huma.Get(api, "/things/{id}", getThing) // huma: types, validation, OpenAPI

handler := httputil.Chain(router, // httputil: compression, security, logging
    httputil.Recovery(slog.Default()),
    httputil.RequestID(httputil.DefaultRequestIDConfig()),
    httputil.Logging(slog.Default()),
    httputil.Compression(httputil.DefaultCompressionConfig()),
    httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()),
    httputil.CORS(httputil.DefaultCORSConfig()),
)
```

See the [full integration example](docs/integrations/huma.md) and the [detailed comparison](docs/research/2026-07-05_httputil-vs-huma.md).

If your service starts on [go-appkit](https://github.com/LarsArtmann/go-appkit), its preset already applies the core chain (Recovery, RequestID, Logging, Timeout, SecurityHeaders). Add the rest through `ServiceConfig.ExtraMiddlewares`; the browser recipe above lists what a web-facing service still needs.

For dependency injection and graceful lifecycle management, pair httputil with [samber/do](https://do.samber.dev/) — `httputil.Server.Shutdown(context.Context) error` satisfies `do.ShutdownerWithContextAndError` structurally, so the container discovers and shuts down the HTTP server automatically. See the [composition-root example](docs/integrations/samber-do.md).

For observability, see the [Prometheus MetricsRecorder example](docs/integrations/prometheus-metrics.md). To build a secure middleware baseline once and apply it to many handlers (or nest whole stacks), see [Composing Middleware Bundles](docs/integrations/compose-bundles.md).

## Production Checklist

Each row is a misconfiguration found in real consumers (the [consumer lint filings](docs/review/lint/000-index.md) carry the evidence). Check the list once before a service takes outside traffic.

| Check                                     | Safe form                                                                                                                                                 | Explained in                                                  |
| ----------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------- |
| Validate at startup                       | Constructors call `Validate()` and only log the problem; call `cfg.Validate()` yourself and fail fast on the error                                        | [Handling errors](#handling-errors-from-httputil)             |
| Recovery first, RequestID before Logging  | Any other order fails `MiddlewareStack.Validate()` or loses `request_id` in the log line                                                                  | [Middleware Ordering](#middleware-ordering)                   |
| `CORS` is allow-all by default            | `DefaultCORSConfig()` sets `AllowAllOrigins: true`; set it to `false` when you list `AllowedOrigins`                                                      | [CORS Middleware](#cors-middleware)                           |
| No wildcard origin with credentials       | Neither `AllowAllOrigins: true` nor a `"*"` entry in `AllowedOrigins` together with `AllowCredentials: true`; list the origins instead                    | [CORS Middleware](#cors-middleware)                           |
| `CSRFConfig{}` is not a production config | The zero value sets `Secure: false`; set `Secure: true` and `SameSite` on anything served over HTTPS                                                      | [CSRF Protection](#csrf-protection)                           |
| CSRF behind TLS termination               | Name the proxy in `CSRFConfig.TrustedProxies`, or the forwarded scheme is never trusted; set `BootLogUntrustedForwardedProto: true` to get a boot warning | [Reverse proxy guide](docs/integrations/reverse-proxy.md)     |
| Proxy headers are attacker-controlled     | `ClientIP` trusts `X-Forwarded-For` and `X-Real-IP` blindly; for keys or security decisions use `ParseTrustedProxies(cidrs).ClientIP(r)`                  | [Client IP Extraction](#client-ip-extraction)                 |
| Limiter key spoofing                      | Key on `KeyExtractorFromTrustedClientIP(cidrs)` when a proxy sits in front; `KeyExtractorFromClientIP` reads spoofable headers                            | [Rate Limiting](#rate-limiting)                               |
| Limiter memory growth                     | Set `MaxKeys` and `TTL` on `KeyedRateLimiterConfig`; without them the key table grows with every distinct client                                          | [Rate Limiting](#rate-limiting)                               |
| Login and one-time-code throttling        | `NewKeyedWindowCounter` gives the count, the peek and the reset; the 401-vs-429 decision stays in the handler                                             | [Rate Limiting](#rate-limiting)                               |
| Nonce placement and caching               | `Nonce` inside `SecurityHeaders`; nonce-bearing responses get `Cache-Control: no-store`                                                                   | [CSP Nonce](#csp-nonce)                                       |
| Streamed responses and timeouts           | No `Timeout` on SSE or long-lived routes; `DefaultServerConfig()` sets `WriteTimeout` to 30s, so set it to `0` on a server that streams                   | [Streaming guide](docs/integrations/streaming.md)             |
| Header timeouts                           | Keep `ReadHeaderTimeout` non-zero on anything reachable from the internet; `DefaultServerConfig()` sets it                                                | [`ServerConfig` fields](#serverconfig-fields)                 |
| Body limits need go1.27.4                 | `MaxBodySize` wraps `http.MaxBytesReader`, affected by GO-2026-6859 before go1.27.4                                                                       | [Request Body Size Limit](#request-body-size-limit)           |
| Shutdown context                          | Pass `Shutdown` a fresh context with a deadline, never one derived from the request being cancelled                                                       | [HTTP Server](#http-server)                                   |
| Language and ETag order                   | `ETag` inside `Language`, or a cache serves one language's body for another                                                                               | [Content Language Negotiation](#content-language-negotiation) |
| Test the chain, not only the handler      | Wrap the fully composed handler in `httpspec.Run(t, handler)`                                                                                             | [Behavioral Spec Suite](#behavioral-spec-suite)               |
| Stale pin                                 | Compare your pinned version with [What's new since your pin](#whats-new-since-your-pin)                                                                   | CHANGELOG                                                     |

## Quality Gates

This project maintains strict quality standards enforced in CI:

Used by 65 repositories in the owner's own fleet (same author, counted 2026-11-27 by `scripts/consumer-audit/run-audit.sh`: 65 consumers, 258 module pins, 1,835 call sites). Independent adoption is not counted here. Numbers come from [docs/benchmarks.md](docs/benchmarks.md), a committed 3s × 5 baseline with a `benchstat` comparison in CI.

| Gate             | Command                                  | Status                                                                                                     |
| ---------------- | ---------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| Tests            | `go test -race -count=1 ./...`           | Passing                                                                                                    |
| Race stress      | `go test -race -count=10 ./...`          | Passing                                                                                                    |
| Coverage         | `go test -race -coverprofile` per module | 98.3% httputil, 97.3% httpspec, 100% server_timing (measured 2026-11-27 on go1.27.3; badge = root package) |
| Lint             | `golangci-lint run` (~70 linters)        | 0 issues                                                                                                   |
| Vet              | `go vet ./...`                           | Clean                                                                                                      |
| Vulnerabilities  | `govulncheck ./...`                      | None found                                                                                                 |
| Nix flake        | `nix flake check`                        | All checks passed                                                                                          |
| Module integrity | `go mod verify`                          | All modules verified                                                                                       |
| Doc links        | `TestReadme_LinksAndAnchorsResolve`      | README and guide anchors resolve on every test run                                                         |
| README recipes   | `TestReadme_RecipeBlocksMirrorExamples`  | README code blocks equal the executed examples                                                             |

## Development

```bash
go test ./...               # Run tests
go test -race ./...         # Race detection (REQUIRED for t.Parallel())
go test -race -count=10 ./...  # Stress race detection
go vet ./...                # Vet
go test -bench=. ./...      # Benchmarks
golangci-lint run           # Lint (~70 linters)
golangci-lint fmt           # Format (gofumpt + golines@120 + gci)
govulncheck ./...           # Vulnerability scan
nix flake check             # Nix flake validation
```

## License

MIT — see [LICENSE](LICENSE). The [`server_timing`](server_timing/) and [`endpoints`](endpoints/) sub-modules are MIT-licensed as well, each with its own [LICENSE](server_timing/LICENSE)/[LICENSE](endpoints/LICENSE) and [README](server_timing/README.md)/[README](endpoints/README.md).
