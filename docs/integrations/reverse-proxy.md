# Behind a reverse proxy: who may set which header

A reverse proxy rewrites the request before your service sees it. Three
httputil features read the headers a proxy sets, and each one is safe only
under a specific rule. This page states the rules, shows the configuration,
and ends with the checklist the [consumer lint](../review/lint/000-index.md)
filings 004, 006 and 007 add up to.

Every statement about httputil below is read from its source and covered by
its tests. Statements about nginx and Caddy come from their documentation,
read on 2026-11-27 and linked in place.

## The three trust boundaries

| Feature                                   | Header it reads                                       | Trusts the header when                                     | Without configuration                                                               |
| ----------------------------------------- | ----------------------------------------------------- | ---------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| `ClientIP(r)`                             | `X-Forwarded-For` (first entry), then `X-Real-IP`     | Always                                                     | Blind trust                                                                         |
| `TrustedProxySet` (`ParseTrustedProxies`) | `X-Forwarded-For` (walked right to left), `X-Real-IP` | The direct peer (`RemoteAddr`) is inside the trusted CIDRs | `nil` means loopback only (`127.0.0.0/8`, `::1/128`); the zero value trusts nothing |
| `CSRFMiddleware`                          | `X-Forwarded-Proto`                                   | `TrustedProxies` or `TrustedProxiesCIDR` names the peer    | The header is ignored; the scheme comes from `r.TLS` or is `http`                   |

The one-line rule: **`ClientIP` is for display; a `TrustedProxySet` is for
decisions.** Logging "your IP" with `ClientIP` is fine. Keying a rate limiter,
a vote guard or an audit record on it is not, unless the proxy in front
strips the client's `X-Forwarded-For`.

## What your proxy must do

The proxy has to be the only party that writes the forwarding headers. Two
behaviors are acceptable:

- **Overwrite.** The proxy replaces `X-Forwarded-For` with the client
  address. Then the first entry is always the client, and `ClientIP` is
  correct.
- **Append.** The proxy adds the address it saw to the right of what the
  client sent. Then the left entries are attacker-controlled. Use a
  `TrustedProxySet`, which walks the list from the right and skips trusted
  proxies.

What the popular proxies do by default:

- **nginx** redefines only `Host` and `Connection` on the way upstream. Every
  other request header, including a client-supplied `X-Forwarded-For`,
  passes through unchanged unless you add `proxy_set_header` lines
  ([ngx_http_proxy_module](https://nginx.org/en/docs/http/ngx_http_proxy_module.html),
  `proxy_set_header`). Set them explicitly:

  ```nginx
  proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for; # appends the client address
  proxy_set_header X-Forwarded-Proto $scheme;
  ```

- **Caddy** sets or augments `X-Forwarded-For` and sets `X-Forwarded-Proto`
  and `X-Forwarded-Host`, and ignores the incoming values of those headers
  unless `trusted_proxies` names the sender
  ([reverse_proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy),
  "Defaults"). With defaults, an appended chain is the normal case.

In both cases your service sees the proxy as its peer, so the proxy's
address is the CIDR you list.

## Rate limiting keyed by the real client

```go
proxies := []string{"10.0.0.0/8"} // the network your proxy connects from

extractor, err := httputil.KeyExtractorFromTrustedClientIP(proxies)
if err != nil {
	return fmt.Errorf("parse trusted proxies: %w", err)
}

limiter := httputil.DefaultKeyedRateLimiterConfig()
limiter.KeyExtractor = extractor
limiter.MaxKeys = 10000
limiter.TTL = 15 * time.Minute

handler := httputil.Chain(mux,
	httputil.CORS(httputil.DefaultCORSConfig()),
	httputil.KeyedRateLimiterMiddleware(limiter),
)
```

`KeyExtractorFromTrustedClientIP` fails construction when a CIDR is invalid
(`ratelimit.trusted_proxy_cidr_invalid`); a typo never narrows the trust set
silently. `MaxKeys` and `TTL` cap the key table; without them it grows with
every distinct client.

For a security decision outside the limiter, use the set directly:

```go
trusted, err := httputil.ParseTrustedProxies([]string{"10.0.0.0/8"})
if err != nil {
	return fmt.Errorf("parse trusted proxies: %w", err)
}
clientIP := trusted.ClientIP(r) // RemoteAddr when the peer is not trusted
```

## CSRF behind TLS termination

The service receives plain HTTP from the proxy while the browser is on
HTTPS. `CSRFMiddleware` compares the request's `Origin` with its own scheme
and host, so it must learn that the connection was `https`. It trusts
`X-Forwarded-Proto` only from a listed proxy:

```go
csrf := httputil.CSRFConfig{
	Secure:   true,
	SameSite: http.SameSiteLaxMode,
	// The proxy that terminates TLS and sets X-Forwarded-Proto.
	TrustedProxies: []string{"10.0.0.0/8"},
	// Warn at startup when TrustedProxies is empty behind a TLS-terminating proxy.
	BootLogUntrustedForwardedProto: true,
}
handler := httputil.Chain(mux, httputil.CSRFMiddleware(csrf))
```

Without `TrustedProxies`, the middleware ignores `X-Forwarded-Proto`. The
browser's `Origin: https://app.example.com` is then compared with `http://`,
reads as cross-origin, and state-changing requests fail with `403` and
nothing in the logs explains why. `BootLogUntrustedForwardedProto: true`
turns that silence into one warning at construction.

## Timeouts and streams through the proxy

The proxy holds the connection to the client and a second one to your
service, and each has its own timeout. For a streaming route, all three
must be open-ended:

| Setting                              | Default           | For a stream                                              |
| ------------------------------------ | ----------------- | --------------------------------------------------------- |
| `httputil.ServerConfig.WriteTimeout` | 30s               | `0`; see the [streaming guide](streaming.md)              |
| nginx `proxy_read_timeout`           | 60s               | raise it for the location                                 |
| Caddy `reverse_proxy`                | no stream timeout | nothing to change; `text/event-stream` is flushed at once |

nginx also buffers proxied responses by default (`proxy_buffering on`). An
`X-Accel-Buffering: no` response header disables buffering for that
response (same nginx documentation page).

## Checklist

- [ ] The proxy overwrites or appends `X-Forwarded-For`; you know which.
- [ ] The proxy's address range is in `TrustedProxies` for CSRF when it terminates TLS.
- [ ] Rate-limit keys and security decisions use `ParseTrustedProxies` or `KeyExtractorFromTrustedClientIP`, not `ClientIP` or `KeyExtractorFromClientIP`.
- [ ] `KeyedRateLimiterConfig` sets `MaxKeys` and `TTL`.
- [ ] The service port is reachable only from the proxy, so the peer address really is the proxy.
- [ ] Streaming locations have raised proxy timeouts and disabled proxy buffering.
