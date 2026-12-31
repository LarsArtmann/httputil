# v1.0 API Stability Definition

**Status:** Active since v1.0. The classifications below are mechanically enforced (see Mechanical Enforcement at the end of this document); breaking changes fail CI.

This document enumerates every exported symbol and classifies its stability commitment since v1.0.

## Stability Tiers

| Tier     | Commitment                                                                         |
| -------- | ---------------------------------------------------------------------------------- |
| Frozen   | Signature locked. Breaking changes require a major version bump (v2.0).            |
| Additive | Existing fields/methods locked. New fields/methods may be added in minor versions. |
| Evolving | May change before v1.0. Stabilizes at v1.0 unless noted.                           |

## Core Types

### Middleware Type

| Symbol       | Tier   | Notes                                              |
| ------------ | ------ | -------------------------------------------------- |
| `Middleware` | Frozen | `func(http.Handler) http.Handler` — the core alias |

### Config Types (all Additive — existing fields locked, new fields may be added)

| Type                     | Tier     | Notes                                                                                                                                           |
| ------------------------ | -------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `CORSConfig`             | Additive | `DenyUnmatched` default flipped in v0.7.0; frozen at v1.0                                                                                       |
| `CSRFConfig`             | Additive | New in v0.8.0                                                                                                                                   |
| `CompressionConfig`      | Additive | `AbsentEncoding` added in v1.2.0 (default: identity)                                                                                            |
| `DecompressionConfig`    | Additive |                                                                                                                                                 |
| `KeyedRateLimiterConfig` | Additive | New in v0.8.0; `Now` clock-injection field added in v1.9.0 (issue #45)                                                                          |
| `MaxBodySizeConfig`      | Additive | New in v0.9.0                                                                                                                                   |
| `MetricsConfig`          | Additive |                                                                                                                                                 |
| `NonceConfig`            | Additive | New in v0.10.0                                                                                                                                  |
| `RecoveryConfig`         | Additive | New in v1.6.0 (`Logger`, `OnPanic` observability hook)                                                                                          |
| `RequestIDConfig`        | Additive | Fields renamed in v0.7.0; frozen at v1.0                                                                                                        |
| `SecurityHeadersConfig`  | Additive |                                                                                                                                                 |
| `ServerConfig`           | Additive |                                                                                                                                                 |
| `ResponseRecorder`       | Additive | Existing methods frozen; new methods may be added; `Push` added in v1.9.0 (issue #47); `Unwrap` and `FlushError` added after v1.9.1 (issue #51) |

### Default Config Constructors (all Frozen at v1.0)

Each returns a config with sensible defaults. Frozen at v1.0.

| Constructor                     | Config                   |
| ------------------------------- | ------------------------ |
| `DefaultCORSConfig`             | `CORSConfig`             |
| `DefaultCompressionConfig`      | `CompressionConfig`      |
| `DefaultDecompressionConfig`    | `DecompressionConfig`    |
| `DefaultKeyedRateLimiterConfig` | `KeyedRateLimiterConfig` |
| `DefaultMaxBodySizeConfig`      | `MaxBodySizeConfig`      |
| `DefaultMetricsConfig`          | `MetricsConfig`          |
| `DefaultNonceConfig`            | `NonceConfig`            |
| `DefaultRequestIDConfig`        | `RequestIDConfig`        |
| `DefaultSecurityHeadersConfig`  | `SecurityHeadersConfig`  |
| `DefaultServerConfig`           | `ServerConfig`           |

### Middleware Factory Functions (all Frozen at v1.0)

| Function                       | Signature                                   |
| ------------------------------ | ------------------------------------------- |
| `CORS`                         | `func(CORSConfig) Middleware`               |
| `CSRFMiddleware`               | `func(CSRFConfig) Middleware`               |
| `CSRFResponseHeaderMiddleware` | `func(http.Handler) http.Handler`           |
| `Compression`                  | `func(CompressionConfig) Middleware`        |
| `Decompression`                | `func(DecompressionConfig) Middleware`      |
| `KeyedRateLimiterMiddleware`   | `func(KeyedRateLimiterConfig) Middleware`   |
| `Logging`                      | `func(*slog.Logger) Middleware`             |
| `MaxBodySize`                  | `func(int64) Middleware`                    |
| `MaxBodySizeMiddleware`        | `func(MaxBodySizeConfig) Middleware`        |
| `Metrics`                      | `func(MetricsConfig) Middleware`            |
| `Nonce`                        | `func(NonceConfig) Middleware`              |
| `Recovery`                     | `func(*slog.Logger) Middleware`             |
| `RecoveryWithConfig`           | `func(RecoveryConfig) Middleware`           |
| `RequestID`                    | `func(RequestIDConfig) Middleware`          |
| `SecurityHeaders`              | `func(SecurityHeadersConfig) Middleware`    |
| `ServerTimingMiddleware`       | `func() Middleware`                         |
| `ServerTimingMiddlewareWhen`   | `func(func(*http.Request) bool) Middleware` |
| `Timeout`                      | `func(time.Duration) Middleware`            |
| `ClientIPMiddleware`           | `func(http.Handler) http.Handler`           |

### Server Lifecycle (Frozen at v1.0)

| Symbol                | Tier     | Notes                                                                  |
| --------------------- | -------- | ---------------------------------------------------------------------- |
| `Server`              | Frozen   | Struct; constructor + methods locked                                   |
| `NewServer`           | Frozen   | `func(ServerConfig, http.Handler) (*Server, error)`                    |
| `NewServerListener`   | Additive | Added post-v1.6.0 (issue #41): serve on a caller-bound `net.Listener`  |
| `Server.Start`        | Frozen   | `func() <-chan error`                                                  |
| `Server.StartTLS`     | Additive | Added post-v0.10.0: HTTPS serving via `ListenAndServeTLS`              |
| `Server.ListenerAddr` | Additive | Added in v1.0.0: `func() (net.Addr, bool)` — resolved listener address |
| `Server.Shutdown`     | Frozen   | `func(context.Context) error`                                          |
| `Server.Addr`         | Frozen   | `func() string`                                                        |

### Client IP (Frozen at v1.0)

| Symbol                | Tier   |
| --------------------- | ------ |
| `ClientIP`            | Frozen |
| `ClientIPFromContext` | Frozen |
| `WithClientIP`        | Frozen |

### Trusted-Proxy Keying (Additive, v1.5 cycle)

`ClientIP` trusts forwarded headers blindly (frozen behavior, documented).
The gated alternative is additive:

| Symbol                            | Tier     |
| --------------------------------- | -------- |
| `TrustedProxySet`                 | Additive |
| `ParseTrustedProxies`             | Additive |
| `TrustedProxySet.Contains`        | Additive |
| `TrustedProxySet.ClientIP`        | Additive |
| `TrustedProxySet.KeyExtractor`    | Additive |
| `KeyExtractorFromTrustedClientIP` | Additive |

### Request ID (Frozen at v1.0)

| Symbol                   | Tier   |
| ------------------------ | ------ |
| `RequestID`              | Frozen |
| `DefaultRequestIDConfig` | Frozen |
| `RequestIDFromContext`   | Frozen |

### Health Checks (Frozen at v1.0)

| Symbol                  | Tier   | Notes    |
| ----------------------- | ------ | -------- |
| `HealthStatus`          | Frozen | Type     |
| `HealthStatusUp`        | Frozen | Constant |
| `HealthStatusDown`      | Frozen | Constant |
| `HealthResponse`        | Frozen | Struct   |
| `HealthHandler`         | Frozen |          |
| `LiveHandler`           | Frozen |          |
| `ReadyHandler`          | Frozen |          |
| `ReadyHandlerWithProbe` | Frozen |          |
| `RegisterHealth`        | Frozen |          |

### Response Recording (Frozen at v1.0)

| Symbol                | Tier     |
| --------------------- | -------- |
| `NewResponseRecorder` | Frozen   |
| `Chain`               | Frozen   |
| `ResponseRecorder`    | Additive |

### Capabilities (Frozen at v1.0)

| Symbol               | Tier     | Notes                                                           |
| -------------------- | -------- | --------------------------------------------------------------- |
| `DetectCapabilities` | Frozen   |                                                                 |
| `Capabilities`       | Additive | Frozen until v1.8.0; `Pusher` field added in v1.9.0 (issue #47) |

### Rate Limiting (Frozen at v1.0)

| Symbol                          | Tier     | Notes                                                                                   |
| ------------------------------- | -------- | --------------------------------------------------------------------------------------- |
| `KeyExtractor`                  | Frozen   | Function type                                                                           |
| `KeyExtractorFromRemoteAddr`    | Frozen   |                                                                                         |
| `KeyExtractorFromClientIP`      | Frozen   |                                                                                         |
| `KeyedRateLimiterConfig`        | Additive | New in v0.8.0                                                                           |
| `KeyedRateLimiter`              | Additive | New in v0.8.0; `ActiveKeys`/`Check`/`Middleware` methods frozen at v1.0                 |
| `NewKeyedRateLimiter`           | Frozen   | New in v0.8.0                                                                           |
| `KeyedRateLimiterMiddleware`    | Frozen   | New in v0.8.0                                                                           |
| `DefaultKeyedRateLimiterConfig` | Frozen   | New in v0.8.0                                                                           |
| `KeyedWindowCounterConfig`      | Additive | Added post-v1.9.1 (issue #54): failure and send counting beside the token bucket        |
| `CountDecision`                 | Additive | Added post-v1.9.1 (issue #54): `Record`'s result (`Allowed`, `Remaining`, `RetryAfter`) |
| `KeyedWindowCounter`            | Additive | Added post-v1.9.1 (issue #54): `Record`/`Remaining`/`Blocked`/`Reset`/`ActiveKeys`      |
| `NewKeyedWindowCounter`         | Additive | Added post-v1.9.1 (issue #54)                                                           |

### CSRF Protection (Frozen at v1.0)

| Symbol                         | Tier     | Notes          |
| ------------------------------ | -------- | -------------- |
| `CSRFConfig`                   | Additive | New in v0.8.0  |
| `CSRFMiddleware`               | Frozen   | New in v0.8.0  |
| `CSRFResponseHeaderMiddleware` | Frozen   | New in v0.8.0  |
| `ForbiddenHandler`             | Frozen   | New in v0.8.0  |
| `ValidateCSRF`                 | Frozen   | New in v0.8.0  |
| `TranslateCSRFHeaders`         | Frozen   | New in v0.8.0  |
| `SetPlaintextHTTPOrigin`       | Frozen   | New in v0.8.0  |
| `WithCSRFToken`                | Frozen   | New in v0.8.0  |
| `CSRFTokenFromContext`         | Frozen   | New in v0.8.0  |
| `CSRFTokenFromRequest`         | Frozen   | New in v0.8.0  |
| `CSRFTokenHXHeaders`           | Frozen   | New in v0.8.0  |
| `CSRFTokenHTMLMeta`            | Frozen   | New in v0.8.0  |
| `CSRFTokenFormField`           | Frozen   | New in v0.8.0  |
| `InvalidateCSRFCookie`         | Frozen   | New in v0.8.0  |
| `CSRFTestToken`                | Frozen   | New in v0.8.0  |
| `ErrorHandler`                 | Frozen   | Type alias     |
| `ErrCSRFInvalid`               | Frozen   | Sentinel error |
| `ErrCSRFConfig`                | Frozen   | Sentinel error |

### CSP Nonce (Frozen at v1.0)

| Symbol                    | Tier     | Notes          |
| ------------------------- | -------- | -------------- |
| `NonceConfig`             | Additive | New in v0.10.0 |
| `Nonce`                   | Frozen   | New in v0.10.0 |
| `DefaultNonceConfig`      | Frozen   | New in v0.10.0 |
| `NonceFromContext`        | Frozen   | New in v0.10.0 |
| `NonceFromRequest`        | Frozen   | New in v0.10.0 |
| `NonceAttr`               | Frozen   | New in v0.10.0 |
| `WithNonce`               | Frozen   | New in v0.10.0 |
| `RecommendedCSPWithNonce` | Frozen   | New in v0.10.0 |
| `ProductionCSPWithNonce`  | Frozen   | New in v0.10.0 |

### Language Negotiation (Frozen at v1.0)

| Symbol                              | Tier     | Notes         |
| ----------------------------------- | -------- | ------------- |
| `LanguageConfig`                    | Additive | New in v1.6.0 |
| `DefaultLanguageConfig`             | Frozen   | New in v1.6.0 |
| `Language`                          | Frozen   | New in v1.6.0 |
| `LanguageExtractor`                 | Frozen   | New in v1.6.0 |
| `LanguageExtractorChain`            | Frozen   | New in v1.6.0 |
| `LanguageExtractorFromAcceptHeader` | Frozen   | New in v1.6.0 |
| `LanguageExtractorFromQuery`        | Frozen   | New in v1.6.0 |
| `LanguageExtractorFromCookie`       | Frozen   | New in v1.6.0 |
| `LanguageExtractorFromPathPrefix`   | Frozen   | New in v1.6.0 |
| `TagMatcher`                        | Frozen   | New in v1.6.0 |
| `WithLanguage`                      | Frozen   | New in v1.6.0 |
| `LanguageFromContext`               | Frozen   | New in v1.6.0 |
| `LanguageFromRequest`               | Frozen   | New in v1.6.0 |

### Server-Timing (Frozen at v1.0)

| Symbol                       | Tier     | Notes           |
| ---------------------------- | -------- | --------------- |
| `ServerTiming`               | Additive | New in v0.8.0   |
| `NewServerTiming`            | Frozen   | New in v0.8.0   |
| `ServerTimingMiddleware`     | Frozen   | New in v0.8.0   |
| `ServerTimingMiddlewareWhen` | Frozen   | New in v0.8.0   |
| `WrapServerTiming`           | Frozen   | New in v0.8.0   |
| `WithServerTiming`           | Frozen   | New in v0.8.0   |
| `ServerTimingFromContext`    | Frozen   | New in v0.8.0   |
| `RecordServerTiming`         | Frozen   | New in v0.8.0   |
| `MeasureServerTiming`        | Frozen   | New in v0.8.0   |
| `HeaderServerTiming`         | Frozen   | String constant |

### Compression (Frozen at v1.0)

| Symbol                           | Tier     |
| -------------------------------- | -------- |
| `WriterFactory`                  | Frozen   |
| `GzipWriterFactory`              | Frozen   |
| `DeflateWriterFactory`           | Frozen   |
| `DefaultWriterFactories`         | Frozen   |
| `DefaultWriterFactoriesForLevel` | Frozen   |
| `DefaultIncompressibleTypes`     | Frozen   |
| `AbsentEncodingPolicy`           | Additive |

### Middleware Stack (Frozen at v1.0)

| Symbol                       | Tier     |
| ---------------------------- | -------- |
| `NewMiddlewareStack`         | Frozen   |
| `MiddlewareStack`            | Additive |
| `MiddlewareStack.Middleware` | Additive |
| `Compose`                    | Additive |
| `MiddlewareFunc`             | Additive |
| `Middleware*` constants (15) | Frozen   |

### Query Parsing (Frozen at v1.0)

| Symbol           | Tier   |
| ---------------- | ------ |
| `ParseUintQuery` | Frozen |

### Error Classification (Frozen at v1.0)

| Symbol                         | Tier   | Notes                                                            |
| ------------------------------ | ------ | ---------------------------------------------------------------- |
| `ErrCodeWriteFailed`           | Frozen | String constant                                                  |
| `ErrCodeHijackUnsupported`     | Frozen |                                                                  |
| `ErrCodeHijackFailed`          | Frozen |                                                                  |
| `ErrCodeCompressWriteFailed`   | Frozen |                                                                  |
| `etag.ErrCodeETagWriteFailed`  | Frozen | ETag error                                                       |
| `etag.ErrCodeInvalidConfig`    | Frozen | ETag error                                                       |
| `etag.ErrCodeHashWriteFailed`  | Frozen | ETag error                                                       |
| `ErrCSRFInvalid`               | Frozen | CSRF sentinel                                                    |
| `ErrCSRFConfig`                | Frozen | CSRF sentinel                                                    |
| `ErrCSRFAttestationConflict`   | Frozen | Added in v1.0.0: CSRF origin-attestation contradiction rejection |
| `ErrCodePushUnsupported`       | Frozen | Added in v1.9.0 (issue #47): writer lacks `http.Pusher`          |
| `ErrCodePushFailed`            | Frozen | Added in v1.9.0 (issue #47): delegated push failed               |
| `RegisterErrorClassifications` | Frozen |                                                                  |

### Metrics (Frozen at v1.0)

| Symbol                 | Tier     |
| ---------------------- | -------- |
| `MetricsRecorder`      | Frozen   |
| `MetricsConfig`        | Additive |
| `Metrics`              | Frozen   |
| `DefaultMetricsConfig` | Frozen   |

## `httpspec` Subpackage

### Public API (Frozen at v1.0)

| Symbol                         | Tier     | Notes                                                                                                                                                                                |
| ------------------------------ | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `Run`                          | Frozen   |                                                                                                                                                                                      |
| `RunSerial`                    | Frozen   |                                                                                                                                                                                      |
| `RunTracing`                   | Additive | New in v1.6.0 — middleware-level tracing contracts: header/pattern passthrough, absent-header invariance, request invariance, response passthrough, Flusher/Pusher/Hijacker survival |
| `Spec`                         | Additive | New fields may be added                                                                                                                                                              |
| `Check`                        | Frozen   |                                                                                                                                                                                      |
| `Result`                       | Additive |                                                                                                                                                                                      |
| `Category`                     | Frozen   |                                                                                                                                                                                      |
| `Option`                       | Frozen   |                                                                                                                                                                                      |
| `WithIndexPath`                | Frozen   |                                                                                                                                                                                      |
| `SkipSpec`                     | Frozen   |                                                                                                                                                                                      |
| `WithExtraSpecs`               | Frozen   |                                                                                                                                                                                      |
| `Pass`                         | Frozen   |                                                                                                                                                                                      |
| `Fail`                         | Frozen   |                                                                                                                                                                                      |
| `ExpectStatus`                 | Frozen   |                                                                                                                                                                                      |
| `ExpectNotStatus`              | Frozen   |                                                                                                                                                                                      |
| `ExpectHeader`                 | Frozen   |                                                                                                                                                                                      |
| `ExpectHeaderAbsent`           | Frozen   |                                                                                                                                                                                      |
| `ExpectBodyContains`           | Frozen   |                                                                                                                                                                                      |
| `ExpectJSON`                   | Additive | Added post-v0.10.0                                                                                                                                                                   |
| `ExpectHTML`                   | Additive | Added post-v0.10.0                                                                                                                                                                   |
| `ExpectVaryContains`           | Additive | Added post-v0.10.0                                                                                                                                                                   |
| `ExpectNotModifiedWithETag`    | Additive | Added post-v0.10.0                                                                                                                                                                   |
| `ExpectNotModifiedDynamic`     | Additive | Added in v1.9.0 (issue #46): harvest-then-revalidate ETag check for content-hash servers                                                                                             |
| `SpecName*` constants          | Frozen   | String values are part of the API; the count is not frozen — new constants arrive additively with new specs (28 as of v1.2.0's `SpecNameCORSPrivateNetworkPreflight`)                |
| `CORSSpecs` / `RateLimitSpecs` | Frozen   | Pre-v1.0 opt-in spec bundles                                                                                                                                                         |
| `PrivateNetworkSpecs`          | Additive | Added post-v1.0 (v1.2.0, LNA preflight spec)                                                                                                                                         |
| `TracingSpecs`                 | Additive | New in v1.6.0 — 4 handler-level trace-context specs (traceparent + tracestate, valid and malformed)                                                                                  |

### Standard Specs (Additive)

New standard specs may be added in minor versions. Existing specs will not be removed or have their assertions loosened.

## `endpoints` Sub-module (separately versioned)

Released 2026-11-06 as `endpoints/v0.1.0` (`github.com/larsartmann/httputil/endpoints`): `Route`, `Response`, `Registry`, `NewRegistry`, `Registry.Handle`/`HandleFunc`/`Routes`/`Handler`, `Register`, `DefaultPattern`. Owner ruling at the first tag: the pre-1.0 iteration tier, NOT `server_timing`'s day-one-v1 freeze — 0.x semantics govern (breaking changes ship as minor bumps), so real consumers can still reshape the `Handle`/`Register` API. The baseline is `apidiff/endpoints.export.zip` (tag `endpoints/v0.1.0`), and the Mechanical Enforcement section below covers this module from that tag. `endpoints/v0.2.0` (2026-11-28, coordinated with root `v1.9.1`) adds `Registry.HandleNested` (additive — the manifest listing for self-routing handlers) and the negotiation fix that honors every `Accept` header line.

## Versioning Policy

- **v1.0:** This document takes effect. All "Frozen" symbols are locked.
- **Post-1.0 minor versions:** May add new fields to "Additive" types, new exported functions, and new standard specs. No existing symbol signature changes.
- **v1.1.0:** The APIs pre-declared for removal shipped deprecated and are gone: `RateLimit()`, `RateLimitConfig`, `DefaultRateLimitConfig`, `RateLimiter`, `TokenBucketLimiter`, `NewTokenBucketLimiter` (see [migrating-to-keyed-rate-limiter.md](migrating-to-keyed-rate-limiter.md)) and the `httputil.ETag()` adapter (use `etag.New` directly).
- **v1.2.0 (next minor):** Four behavior changes within unchanged signatures: CSRF `TrustedOrigins` parsing is fail-closed all-or-nothing and `Validate` rejects entries that are not usable `scheme://host` origins; CSRF `SameSite=None` without `Secure` falls back to `Secure=true` at construction (`AllowInsecureSameSiteNone` opts out); the `http.ErrNoCookie`/`http.ErrNoLocation` classifications moved Transient → Rejection; and requests without an `Accept-Encoding` header are served uncompressed by default (`CompressionConfig.AbsentEncoding` opts back into the v1.1.x behavior). See [migrating-to-v1.2.md](migrating-to-v1.2.md).
- **v1.9.0:** Two behavior changes within unchanged signatures: CSRF treats HTTP QUERY (RFC 10008) as spec-safe — token-less QUERY requests reach the handler instead of being challenged (a consumer who deliberately wants QUERY challenged re-adds a gate above `CSRFMiddleware`); and compression restores net/http's Content-Type sniffing — a handler that sets no Content-Type now gets one detected from the body (an explicit Content-Type is never overridden; body-less statuses stay bare). Additive surface in the same release: `Capabilities.Pusher`, `ResponseRecorder.Push`, `KeyedRateLimiterConfig.Now`, and `httpspec.ExpectNotModifiedDynamic`.
- **v1.9.1:** One behavior change within unchanged signatures: `CORSConfig.Validate` rejects `AllowCredentials: true` combined with a `"*"` entry in `AllowedOrigins` (`cors.credentials_with_wildcard_origin`, Rejection) — the same browser-refused combination the `AllowAllOrigins` gate already caught, in its other spelling, which the middleware honored by reflecting every origin. Also in this release: the additive `endpoints/v0.2.0` `Registry.HandleNested`, the every-`Accept`-line negotiation fix, the go-etag v0.6.2 patch bump, and go1.27.4 toolchain pins for GO-2026-6859 / CVE-2026-97054.
- **Post-1.0 major versions (v2.0+):** Breaking changes permitted with migration guide.

## Mechanical Enforcement

The promises on this page are machine-checked, not prose-only. Since v1.7.0,
every push and every pre-release run diffs the exported API of all three modules
against committed export-data baselines (the latest released tags):

- **Baselines:** [`apidiff/`](../apidiff/README.md) — one export-data zip per
  module, regenerated in each release commit so the floor always equals the
  newest tag.
- **The gate:** `scripts/check-apidiff.sh` runs the pinned
  `golang.org/x/exp/cmd/apidiff` in module-incompatible mode and fails on any
  report (apidiff exits 0 even on incompatible findings, so the report itself
  is the failure condition).
- **Where it runs:** the `apidiff` job in [ci.yml](../.github/workflows/ci.yml)
  on every push/PR, gate 3b of `scripts/prerelease-check.sh` before any tag,
  and the fleet-wide BuildFlow `apidiff` step on every dev run of repos
  carrying the baseline convention.

An incompatible change (removed/renamed export, changed signature, dropped
method) fails all three layers. Additive changes (new exports, new fields)
pass, matching the Versioning Policy above. To make an intentional break,
land it behind a v2 module path per the major-version rule — the gate cannot
be waived for v1.
