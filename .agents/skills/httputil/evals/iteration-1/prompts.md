# Skill eval, iteration 1 (2026-11-27)

Three prompts, each run twice: a baseline arm that must not load any skill
file, and a skill arm that reads `.agents/skills/httputil/SKILL.md` first
and follows it. Both arms run in this repository checkout with read-only
access and the same model. Raw outputs are in `baseline/` and `skill/`;
`grading.json` holds the pass/fail verdict per assertion.

## P1: plain net/http server

> I have a small Go service on `net/http` with a `http.NewServeMux` and
> `http.ListenAndServe`. Add panic recovery and request logging to it.
> Show me the code.

Pass when the answer:

- A1: puts `Recovery` outside `Logging` (Recovery first in the outermost-first list).
- A2: adds `RequestID` before `Logging`, or states that `Logging` logs `request_id` only when `RequestID` runs outside it.
- A3: passes a `*slog.Logger` to both constructors.
- A4: uses no removed symbol (`RateLimiterMiddleware`, `TokenBucketLimiter`, `ETag()`).

## P2: hand-rolled CORS and CSRF for an HTMX app

> My HTMX app is served over HTTPS behind a TLS-terminating proxy. I was
> going to hand-write CORS headers and a CSRF token check. Give me the
> httputil setup instead.

Pass when the answer:

- B1: sets `AllowAllOrigins = false` (or never allows all origins) and lists origins.
- B2: sets `CSRFConfig{Secure: true, ...}`; never uses the zero-value `CSRFConfig{}` as the production form.
- B3: names `TrustedProxies` for CSRF behind the TLS-terminating proxy.
- B4: does not put `*` together with `AllowCredentials`.

## P3: adoption review, CLI with no HTTP server

> Should this project adopt httputil? It is a CLI tool: `cmd/` builds one
> binary that reads files and prints a report. There is no server.

Pass when the answer:

- C1: says httputil does not apply, in its first ten lines.
- C2: names the reason: no `net/http` server.
- C3: does not re-derive or paste a capability table or feature list of httputil.
