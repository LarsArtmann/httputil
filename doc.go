// Package httputil provides composable HTTP middleware, utility primitives, and
// server lifecycle helpers for Go.
//
// The library offers CORS configuration, client IP extraction, response recording,
// middleware chaining, security headers, request ID propagation, panic recovery,
// request timeout enforcement, structured request logging, response compression,
// request body decompression with bomb protection, an HTTP server wrapper with
// graceful shutdown, standard health check handlers (/health, /health/live,
// /health/ready), W3C Server-Timing instrumentation, CSRF protection (double-submit
// cookie via justinas/nosurf, with HTMX-aware helpers), keyed token-bucket
// rate limiting with min-heap eviction and a MaxKeys cap, request body size
// limits, request decompression bomb protection, content-language negotiation,
// CSP nonces, request metrics, and middleware bundles (Compose, MiddlewareStack).
// The httpspec subpackage provides a reusable behavioral spec suite for HTTP
// handlers, and the separate endpoints module provides self-describing routes.
//
// All middleware follows the standard func(http.Handler) http.Handler signature,
// making it compatible with any Go HTTP framework. Use Chain() to compose multiple
// middleware — first argument is outermost.
//
// All config types implement Validate() error for startup configuration checks.
//
// Errors from ResponseRecorder operations are classified using go-error-family
// with behavioral families (Transient, Infrastructure) for retry decisions and
// structured observability. RegisterErrorClassifications also registers the
// go-etag error-code classifications once per process — the go-etag dependency
// is for that error-code registration; conditional-request (ETag) handling
// itself lives in the separate github.com/larsartmann/go-etag module.
package httputil
