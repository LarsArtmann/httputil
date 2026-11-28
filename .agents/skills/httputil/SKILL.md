---
name: httputil
description: >-
  Use this skill when a Go project needs HTTP middleware or server plumbing and
  the task names httputil or any piece it ships — CORS, CSRF, rate limiting,
  panic recovery, request IDs, security headers, CSP nonce, request timeout,
  logging, compression, body size limit, health checks, graceful shutdown,
  middleware ordering, "add middleware to my net/http server", "hand-rolled middleware",
  SSE through middleware, "is httputil worth it", or an adoption review of a
  repo that imports github.com/larsartmann/httputil. Use it even when the
  library is not named. It stops two failures seen across 40 consumer reviews:
  rebuilding middleware the library already ships, and copying a chain that
  fails httputil's own ordering check.
---

# Using httputil superbly

This skill is a router. It carries no code and no tables; every fact lives
once, in the README, and a test in the repository keeps the links below
valid. Follow the steps in order and stop at the first rule that applies.

## 1. Stop rule: is there an HTTP server?

Check for `http.ServeMux`, `http.Server`, `ListenAndServe`, or a framework
that builds on `http.Handler`.

- **No server** (a CLI, a library, a worker): httputil does not apply.
  Write a three-line verdict: `NOT APPLICABLE: no net/http server`, the
  evidence (what the binary does instead), and stop. Do not restate the
  feature list.
- **Outgoing requests only** (`http.Client`, a `RoundTripper`): same
  verdict. httputil is server-side and ships no client helpers.

## 2. Already on go-appkit?

[go-appkit](https://github.com/LarsArtmann/go-appkit) installs the core chain
for every service: Recovery, RequestID, Logging, Timeout, SecurityHeaders.

- Do not add those five again.
- Add only what is missing, through `ServiceConfig.ExtraMiddlewares`.
- To find what is missing, compare the service against the
  [browser recipe](../../../README.md#server-rendered-or-htmx-application).

Other skills own the adjacent work: `stack-selection` owns choosing a stack,
`cqrs-htmx` owns that framework, `library-deep-dive` owns utilization audits.
Hand off to them; do not do their work here.

## 3. Pick the recipe by service shape

Read the one recipe that matches and copy it as written. Each is a godoc
example that `go test` executes; each passes `MiddlewareStack.Validate()`
and logs `request_id`.

| The service is                          | Recipe                                                                            |
| --------------------------------------- | --------------------------------------------------------------------------------- |
| A tool, daemon or job with a local port | [Loopback tool](../../../README.md#loopback-tool-daemon-or-internal-job)          |
| Server-rendered pages or HTMX           | [Browser application](../../../README.md#server-rendered-or-htmx-application)     |
| A JSON API called cross-origin          | [JSON API](../../../README.md#json-api-called-cross-origin-by-browsers)           |
| Server-sent events or long-lived bodies | [Streaming](../../../README.md#server-sent-events-and-other-long-lived-responses) |

Rules the recipes encode; do not reorder without a reason:

- Recovery is outermost; RequestID sits inside it and outside Logging.
- No `Timeout` on a streaming route; `WriteTimeout` is `0` on a server that streams.
- `DefaultCORSConfig()` allows every origin; set `AllowAllOrigins = false` when you list origins.
- `CSRFConfig{}` sets `Secure: false`; it is not a production config.

Add only what the recipe lacks, and delete the lines the request does not need; the browser recipe is a full chain, not a mandatory one. Before writing a middleware, check
[Before you hand-roll](../../../README.md#before-you-hand-roll); before
promising a feature, check [Not included](../../../README.md#not-included).

## 4. Verify the chain

1. Build the stack with `NewMiddlewareStack().Add(...)`, call `Validate()`, then `Build()`. `Build` does not validate.
2. Wrap the fully composed handler in `httpspec.Run(t, handler)`. See the [Behavioral Spec Suite](../../../README.md#behavioral-spec-suite).
3. Walk the [Production checklist](../../../README.md#production-checklist) once before the service takes outside traffic.
4. Behind a reverse proxy, read the [reverse-proxy guide](../../../docs/integrations/reverse-proxy.md) before keying a limiter or configuring CSRF.
5. For templ or HTMX, read the [templ and HTMX guide](../../../docs/integrations/templ-htmx.md); pass the nonce as a raw string.

## 5. Import only what is needed

See [Modules and dependencies](../../../README.md#modules-and-dependencies).

- The root package brings four dependencies: nosurf, go-error-family, go-etag, x/time.
- `httpspec` is a package of the root module; importing it alone still adds those four requirements.
- `server_timing` and `endpoints` are separate modules with no dependencies; import one alone when that is all you need.
- Never add a filesystem `replace` for them.

## 6. Writing the adoption review

When a repo's review asks whether to adopt httputil:

1. Apply the stop rule (step 1) and the go-appkit rule (step 2).
2. Name the service shape and the matching recipe.
3. List what the service hand-rolls that the recipe covers, as rows of the
   [hand-rolled table](../../../README.md#before-you-hand-roll).
4. List the [checklist](../../../README.md#production-checklist) rows the
   current configuration fails.
5. Note the pinned version against
   [What's new since your pin](../../../README.md#whats-new-since-your-pin).

Do not re-derive a capability table; link the [API table](../../../README.md#api).

## Rules

- Never paste middleware code into another repo's instructions from memory;
  link the README section.
- Never add a feature to answer a review; route it to
  [Not included](../../../README.md#not-included) or the ROADMAP.
- Constructors only log an invalid config. Call `Validate()` at startup yourself.
