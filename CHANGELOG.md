# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

### Added

- **`ResponseRecorder.Unwrap` and `ResponseRecorder.FlushError` — `http.ResponseController` reaches the wrapped writer** (issue #51) — the recorder now implements the stdlib wrapper contract (`Unwrap() http.ResponseWriter`), so `SetReadDeadline`, `SetWriteDeadline` and `EnableFullDuplex` through `http.NewResponseController(recorder)` act on the wrapped writer instead of answering `http.ErrNotSupported`, and a chain of recorders is walked link by link. `Flush` and `Hijack` were never lost (the recorder implements both, so the controller uses them before it would unwrap): what the missing `Unwrap` cost was the deadline and full-duplex methods, and, separately, flush _errors_ — the controller prefers a `FlushError() error` method over `Flush()`, the recorder only had the error-less `Flush()`, so a failed flush behind it was discarded even on the real server writer. `FlushError` closes that: a failing flush surfaces as the new classified `http.flush_failed` (Transient, cause preserved), a chain without any `http.Flusher` as `http.flush_unsupported` (Infrastructure, cause `http.ErrNotSupported`); both codes carry message templates and join the classification tables. The compression writer deliberately stays opaque (no `Unwrap`): it transforms bytes, so exposing the raw writer would let a handler write around the `Content-Encoding` it advertises — pinned by `TestCompression_WrapperStaysOpaqueToResponseController`; deadlines belong on `ServerConfig`. The issue's proposed test (`ResponseController(recorder).Flush()` reaching a `Flusher`) would have passed without `Unwrap`, so the pins use the deadline and full-duplex methods, a nested chain, and a real `httptest.Server`.
- **`KeyedWindowCounter` — count failures or sends per key in fixed windows, with peek and reset** (issue #54) — `KeyedRateLimiter` stays an admission-only token bucket; the new primitive is the bookkeeping behind limiters that count a subset of events and decide afterwards: failed sign-in attempts (blocked once the count reaches the limit, cleared by a successful sign-in), one-time-code sends with a "sends left" display, or any per-key budget a handler records by hand. `NewKeyedWindowCounter(KeyedWindowCounterConfig{Limit, Window, MaxKeys, Now})` returns a counter with four operations: `Record(key)` counts one event and returns a `CountDecision` (`Allowed`, `Remaining`, `RetryAfter`); `Remaining(key)` and `Blocked(key)` peek without recording; `Reset(key)` clears a key. A window starts at a key's first counted event (not at a wall-clock boundary), the budget returns in full at expiry, and recording saturates at the limit — a refused event leaves the count and the window unchanged, and the event that uses the last unit is still allowed with `Remaining == 0`, so a handler can answer the exhausting attempt with its own error and refuse the next one. Keys are taken as plain strings (the two consumers resolve the client address themselves and deliberately ignore `X-Forwarded-For`), so there is no `KeyExtractor` and no middleware form: which response counts as a failure is the handler's decision. Three deliberate divergences from `KeyedRateLimiterConfig`: no `TTL` (an expired window carries no state, so window expiry is the only expiry), `MaxKeys` eviction drops the window closest to expiry rather than the least recently used, and `Limit` above `math.MaxInt32` is rejected (`ratelimit.window_counter_limit_too_large`, logged and clamped at construction) because the remaining budget is reported as `int`; the other config codes are `ratelimit.window_counter_limit_zero` and `ratelimit.window_counter_window_zero`. `Now` is the clock seam (`KeyedRateLimiterConfig.Now`'s counterpart), defaults fill zero `Limit`/`Window` like the token-bucket constructor, and the heap/map bookkeeping is pinned by a churn property test and a 16-goroutine saturation test. Internally the two limiters now share one `evictionHeap`, ordered by a `rank` timestamp (last use for the bucket, window expiry for the counter), and one pair of constructor helpers (`fillRateDefaults`, `clockOrDefault`), so "zero means the default" is filled in exactly one place and no clone was added to the art-dupl baseline (re-measured A/B against the pre-change tree at both thresholds: zero new groups). The limiter's own zero-value defaults, which had no execution-probe test before, are now pinned alongside the counter's (`TestNewKeyedRateLimiter_ZeroLimitDefaultsToDefaultRateLimit`, `TestNewKeyedRateLimiter_NonPositiveWindowDefaultsToDefaultRateWindow`).

### Changed

- **The `HandleNested` docs use a dash-free child pattern** — the join rule was
  illustrated with `/-/versionz`, which is cqrs-htmx `dashboardui`'s own
  reserved-namespace convention, not something the registry introduces; read as
  canonical, it implied a segment the API adds. The godoc and the README now
  show `/dashboard/` + `/version` → `/dashboard/version` and say plainly that
  the child owns its patterns and the registry never invents a segment, while
  the faithful `dashboardui` adapter example keeps its real `/-/versionz` row.
  Docs only — no API or behavior change.

### Fixed

- **HTTP/2 server push behind `Compression` is now pinned by a test that crosses the wrapper** (test-only; no production code changed) — `TestChain_Compression_PreservesPusher` sent no `Accept-Encoding`, so `Compression` took its identity short-circuit and the handler pushed through the raw recorder; `responseWrapper.Push` could return `nil` without delegating and the whole suite stayed green (found by a coverage read on 2026-12-31: the method sat at 0.0%). The test now asserts the handler sees a `*compressWriter`, and `TestResponseWrapper_PushDelegatesTargetAndOptions` pins the delegation itself. Two more untested arms closed the same way: the 1xx and 304 arms of the no-sniff guard `bodyAllowedForStatus` (60.0% → 100%), and the token-bucket constructor's zero-value defaults, which had no execution-probe test until the shared `fillRateDefaults` helper made one necessary.
- **The `httputil` agent skill now loads** — `v1.9.1` shipped
  [.agents/skills/httputil/SKILL.md](.agents/skills/httputil/SKILL.md) with a
  frontmatter that is not valid YAML: the description held `": "` ("consumer
  reviews: rebuilding"), which opens a mapping inside a plain scalar, so Crush
  rejected the file at every session start (`mapping values are not allowed in
  this context`) and never listed the skill. The description is now a folded
  block scalar with the same text, and `skill_refs_test.go` pins that shape,
  because the four existing guards matched the file as text and stayed green
  on the broken one. The description-length check in that file now counts
  characters instead of bytes.

### Security

- Nothing yet.

## [1.9.1] - 2026-11-28

Coordinated cut: `endpoints/v0.2.0` is tagged from the same commit — its only API change is the additive `Registry.HandleNested` below, and it also carries the `Accept` multi-line fix. `server_timing` does not move (unchanged since `server_timing/v1.0.3`).

### Added

- **`endpoints.Registry.HandleNested` — list the routes a nested handler
  serves** (issue #50) — a handler that owns its own route table (cqrs-htmx's
  `dashboardui`, any sub-mux) could only enter the listing as one opaque
  subtree row, because `Handle` requires the route's own handler and `Routes`
  is read-only. `HandleNested(mux, pattern, handler, summary, child)` mounts
  the subtree once — exactly as `Handle` mounts it — and records the manifest
  the child publishes alongside the mount, in one declaration: child patterns
  are child-relative (`/-/versionz`, `/`) and are listed joined to the mount's
  path (`/dashboard/-/versionz`; a child root `/` renders as the mount's
  exact-match form `/dashboard/{$}`). The child handler is mounted once, so a
  consumer that overrides an individual child route elsewhere on the mux keeps
  working. An empty manifest records just the mount; a mount that cannot serve
  descendants (path not ending in `/`), a child row that is empty, not
  relative, or not valid UTF-8, and a joined pattern already in the listing are
  all rejected before anything is mounted, with the offending pattern named.
  The mount and its manifest publish as one atomic snapshot, so the listing is
  never half-registered.

### Security

- CI toolchain pins raised to go1.27.4 (ci.yml, nightly-fuzz.yml, release.yml):
  GO-2026-6859 / CVE-2026-97054, an HTTP/1 crash from an unsynchronized
  `Connection: close` write in `http.MaxBytesReader` under concurrent body
  reads and header writes, is fixed in go1.27.4, and this library ships
  `http.MaxBytesReader` directly (`MaxBodySize` middleware). Consumers should
  build on go1.27.4+ — the guidance also lives as a Security callout at the
  `MaxBodySize` ordering section of the README; the nixpkgs-provided local
  toolchain moves with the next flake nixpkgs input bump (go1.27.4 is not
  packaged in nixpkgs yet, verified 2026-11-14).

### Fixed

- **The `endpoints` listing honors every `Accept` header line, not just the
  first** — `serveListing` read the header with `Header.Get`, which returns
  only the first field line, so a client splitting its media ranges across
  multiple `Accept` lines (legal per RFC 9110) was negotiated on the first
  line alone. All lines are now combined into one comma-joined field value
  (`combinedAccept`) exactly as RFC 9110 § 5.3 describes, before the existing
  q-value negotiation runs — so a second line can raise a representation's
  weight, and the JSON tie-break behaves as if the client had sent one line.
  Pinned by three `TestHandler_MultipleAcceptLines_*` tests, each verified to
  fail under the old first-line-only behavior.
- **`CORSConfig.Validate` rejects credentials with a `"*"` entry in
  `AllowedOrigins`** — the existing gate caught only the `AllowCredentials` plus
  `AllowAllOrigins` pair, but the middleware reflects the requesting origin for
  a `"*"` entry in `AllowedOrigins` as well, so the same browser-rejected,
  credential-leaking configuration passed validation in its other spelling.
  Both forms now fail with `cors.credentials_with_wildcard_origin` (Rejection),
  whose message template names the configured origins and the fix;
  `DefaultCORSConfig()` is unaffected. Pinned by
  `TestCORSConfig_Validate_RejectsWildcardOriginInListWithCredentials` and its
  two companions (the non-credentialed spelling still validates, and the
  middleware does reflect the origin), plus the error-template completeness
  test.

### Changed

- **`go-etag` patch bump to v0.6.2** — `github.com/larsartmann/go-etag/server`
  and its `entitytag` indirect move 0.6.1 → 0.6.2; httputil's own API and
  behavior are unchanged (the `ETag` adapter was removed in v1.1.0, the
  dependency remains for the error-code registration), and `apidiff` against
  the v1.9.0 baselines reports no exported change. The OTEL interop fixture
  carries the same indirect versions and was re-tidied so its `GOWORK=off`
  build keeps passing.
- **README rebuilt as a task-oriented guide, and its recipes run as doc-tests**
  — the front door now opens with who the library is for, the module and
  dependency map, a quick start, and four complete chains by service shape
  (loopback tool, JSON API, browser app, streaming service). Each recipe is a
  compiled `Example` (`recipes_example_test.go`) with a verified `// Output:`,
  and the README's anchor inventory, headline counts, and recipe bodies are
  pinned by `readme_anchors_test.go`, `readme_httpspec_counts_test.go`, and
  `readme_recipes_test.go`, so a stale count or broken link fails the suite
  instead of shipping. New guides cover the gaps the rewrite surfaced:
  [docs/integrations/streaming.md](docs/integrations/streaming.md),
  [docs/integrations/reverse-proxy.md](docs/integrations/reverse-proxy.md), and
  [docs/integrations/templ-htmx.md](docs/integrations/templ-htmx.md); a
  streaming behavior test proves SSE reaches the client before the response
  completes. The new agent router at
  [.agents/skills/httputil/SKILL.md](.agents/skills/httputil/SKILL.md) is
  link- and identifier-checked by `skill_refs_test.go`.

## [1.9.0] - 2026-11-14

### Added

- **`http.Pusher` delegation through the writer wrappers** (issue #47) — `ResponseRecorder` and the compression `responseWrapper` now forward `Push(target, opts)` to the underlying writer (mirroring the existing `Flush`/`Hijack` delegation), so a handler behind the recorder — or behind `Compression` on an HTTP/2 connection — keeps the standard `w.(http.Pusher)` idiom instead of silently losing server push. A writer without `Push` underneath yields the new classified `http.push_unsupported` (Infrastructure, cause `http.ErrNotSupported`); a failing `Push` surfaces as `http.push_failed` (Transient, cause preserved) — both registered in the error-template map and the classification tables. `DetectCapabilities` reports the capability too: the additive `Capabilities.Pusher` field probes `http.Pusher` (the struct reclassifies Frozen → Additive in docs/v1-stability.md), so capability-checking consumers see the same three interfaces the wrappers delegate.
- **`KeyedRateLimiterConfig.Now`: clock injection seam** (issue #45) — a `Now func() time.Time` field (nil defaults to `time.Now`) that controls the whole keyed limiter: entry last-use stamps, TTL eviction, and the token-bucket refill math (admission now calls `AllowN(now, 1)` instead of `Allow()`). Tests inject a fake clock and advance time deterministically — the consumer-side 6-second real-sleep refill pins and `-short` skips become instant and flake-free. Pinned by `TestKeyedRateLimiter_ClockInjection_RefillsWithoutSleeping` and `..._TTLEvictionDeterministic`.
- **`httpspec.ExpectNotModifiedDynamic(method, path)`** (issue #46) — the harvest-then-revalidate conditional-request check for servers whose ETags the test author cannot know up front (the content-hash posture): it requests the resource once, harvests the `ETag` response header, re-requests with `If-None-Match`, and asserts 304 with an empty body and the harvested tag echoed unchanged; it fails loudly when the first response carries no ETag. `ExpectNotModifiedWithETag` stays for static-tag servers.
- **Fleet rollout wave 1 shipped: workflow policy vet in library-policy, go-etag, go-error-family** — each repo's `release.yml` gained the concurrency guard (`release-${{ github.ref }}`, `cancel-in-progress: false` — the one defect the 2026-11-02 read-only sweep found fleet-wide) and each `ci.yml` a `policy-vet` job mirroring this repo's (pinned cue v0.17.1, cue-policy checkout at `7ecfcaf`), every modified workflow verified locally with `cue vet` and actionlint; each repo's TODO_LIST carries its 30-day signal/noise review row (due 2026-12-06; library-policy's clock starts when its manually-disabled CI re-enables). The buildflow-binary premise resolved along the way: the fleet binary already delivers the `apidiff` + `cue-vet` steps (verified via `buildflow list providers` and a live `buildflow -s apidiff` run against this repo's baselines); the exact-HEAD refresh is blocked upstream and filed (LarsArtmann/BuildFlow#92: master's `_local_deps` templ fragments need templ v0.3.1100 while go.mod replace-pins v0.3.1070 — verified at source level, one-line fix named).
- **Language() misuse classes joined the consumer-audit pattern pack** — `scripts/consumer-audit/patterns.tsv` gains three human-check classes (`language-vary-suppressed`, `language-etag-ordering`, `language-extractor-ordering`) and [docs/review/lint/000-index.md](docs/review/lint/000-index.md) records them for the next quarterly review — the i18n plan's last residual. The post-v1.6.0 cross-repo follow-ups closed with evidence: dnsblockd's needs-check verdict is NO i18n need (all locale hits are client-side `toLocaleString()` on a single-household operator UI), and sperrmuell-direct's T70 row now records the migration precondition as fulfilled (v1.6.0 released 2026-10-24; that tree already pins v1.8.0).
- **Architecture re-review post-v1.1** — [docs/architecture-understanding/2026-11-06_02-14_post-v1.1-architecture-review.html](docs/architecture-understanding/2026-11-06_02-14_post-v1.1-architecture-review.html): 4.14/5 (was 3.9 on 2026-09-10; Modularity 3→4 on mechanically enforced boundaries — apidiff plus the stdlib-only endpoints extraction — with no dimension falling). Prior roadmap closed: nonce generator injection declined-by-design (`nonce.go:34`), MustAdd declined (never-panic policy), bundle pattern documented in the README, flat-root held at 37/50 files. New P2 finding tracked in TODO_LIST: two parseQValue implementations (root + endpoints) with no cross-module parity oracle — closed 2026-11-06 by the shared corpus entry below.
- **Shared q-value corpus closes the duplicated parser's sync duty (architecture review F1)** — [testdata/qvalue-corpus.txt](testdata/qvalue-corpus.txt) pins every documented posture of the q-value parser (RFC 9110 grammar, the accepted `+`/`-` signs, the lenient empty fraction and trailing-zero handling, and all four rejection sentinels), and BOTH modules' `TestParseQValue_Corpus` assert it: the root parser in `qvalue_corpus_test.go` and the endpoints copy in `endpoints/qvalue_corpus_test.go`. A semantic change on one side now fails its own module's test against the shared expectations instead of shipping silently in the other copy. `endpoints/testdata/qvalue-corpus.txt` is a byte-identical mirror (a nested module directory is excluded from the root module zip, so the sub-module must carry the corpus itself) and `scripts/check-qvalue-corpus-sync.sh` fails on drift, wired into the CI test job, the release workflow's re-run of every gate, prerelease step 8c, and pre-sweep step 4/4. Mutation-probed in both directions: a corpus-expectation edit and a parser edit each fail the assert. The duplication direction is unchanged — the parser stays cloned (no shared parser module); the R15 shared-parser-vs-`language→go-compression` question stays open with the go-compression extraction row.

### Fixed

- **Compression no longer strips net/http's Content-Type sniffing** (issue #49, first hit live in quotaboard) — the compression writer commits the response header itself before any body byte reaches net/http, so net/http's `DetectContentType` pass never ran: a handler that set no Content-Type shipped with none at all, and under `X-Content-Type-Options: nosniff` browsers rendered the page as plain text. All three commit paths (compressed start, plain flush, small-response Close) now sniff the still-plaintext buffered bytes and fill a missing Content-Type, with net/http's exact guards mirrored: an explicit Content-Type is never overridden, nothing is invented for body-less statuses (1xx/204/304), and a handler-set Content-Encoding suppresses the sniff (net/http issue 31753 — the compressed path sniffs before installing its own encoding header, so the type describes the decoded representation).
- **CI now runs the sub-modules' tests on every push** — `go test ./...` at the repo root cannot reach `server_timing/` or `endpoints/` (Go excludes another module's directories from a pattern in the current module), so the ~100 sub-module tests and both new q-value corpus tests only ran in the release workflow's re-run of every gate. The test job gains a `Sub-module tests (server_timing + endpoints)` step with the same `-race -shuffle=on -count=1` posture as the root step; `actionlint` and `cue vet -d '#CIWorkflow'` both clean.

### Changed

- **golangci-lint pin bumped v2.14.0 → v2.15.0, with the v2.15 wrapcheck wave triaged in the same change** — v2.15's wrapcheck gained signature-based detection and flagged all 47 errorfamily clone call sites (`WithContext`/`WithContextAny`/`WithContextf`/`WithCause`) as "error returned from external package is unwrapped": false positives, since those methods return `*errorfamily.Error` — the classified, wrapped error itself, the same class the config already exempts via `.Wrap(`. Four `ignore-sigs` entries in `.golangci.yml` cover the family; verified 0 issues on BOTH v2.15.0 and v2.14.0 with the one config, and both workflow pins (`ci.yml` action version, `release.yml` `GOLANGCI_LINT_VERSION`) moved together per RELEASE.md gate 6.6. Nested modules are unaffected (stdlib-only, no errorfamily imports). `cue vet` passes on both edited workflows.
- **Post-fix follow-up sweep (session 2)** — `ConfigureNosurfHandler` documents and test-pins the QUERY asymmetry: only `CSRFMiddleware` safe-lists RFC 10008 QUERY, while the low-level configurator deliberately keeps nosurf's own safe-method list (token-less QUERY stays challenged there — `TestConfigureNosurfHandler_QueryStillChallenged`); `httpspec.ExpectNotModifiedDynamic`'s doc records why both NotModified checks stay opt-in rather than joining the standard suite; the OTEL interop guide's writer-wrapper contract now names `http.Pusher` alongside Flusher/Hijacker; and [docs/v1-stability.md](docs/v1-stability.md) catches up with the [Unreleased] surface (`KeyedRateLimiterConfig.Now`, `ResponseRecorder.Push`, `Capabilities.Pusher`, `ExpectNotModifiedDynamic`, the v1.9.0 behavior-change bullet). The benchmark baseline is re-measured for the release cut (Go 1.27.3, all three modules) with the sniff cost pinned by the new `BenchmarkCompressionContentTypeSniff` micro-bench: issue #49's Content-Type sniff costs exactly one header-map insert on CT-less compressed responses (13 allocs/op either way — setting the header from the handler pays the same insert; ~70–130 B and ≤2% ns, inside window noise), and the 12→13 allocs move on `BenchmarkCompression` is that insert, toolchain exonerated by A/B (v1.8.0 code under the same Go still reports 12).
- **CSRF treats HTTP QUERY (RFC 10008) as spec-safe** (issue #48) — `isUnsafeCSRFMethod` adds QUERY to the safe list (GET/HEAD/OPTIONS/TRACE), and the middleware registers a method-scoped nosurf exemption so nosurf's own safe-method list (which does not know QUERY and would challenge it like a mutation) short-circuits it too. QUERY carries GET's safety and idempotence, so token-less QUERY readers (server-to-server clients, QUERY-native browsers) now reach the handler; the CSRF cookie is still seeded on QUERY responses. Behavior change: a consumer who deliberately wanted QUERY challenged must re-add that gate above `CSRFMiddleware`.
- **The art-dupl pin now names the commit the clone ledger stamps** — `flake.nix` pointed at 0.7.0-81ce00b while `docs/architecture-reference.md` cites v0.9.1-0.20261017225421-93432fd910fb, so `nix run .#art-dupl` could not reproduce the documented baseline at all (combined mode only exists from 0.9.x on). The pin moves to 93432fd910fb2ccf25a7080cc78c3af7a40e2e56 and was verified by rebuilding it and reproducing the ledger with the store binary (5 groups at `-t 2`, 7 at `-t 1`, empty generics lane). `doCheck = false` is documented inline: upstream's own `config` tests fail under Go 1.27's json/v2 (`json.Marshal` refuses `time.Duration`), and the fix exists only on an unpushed fork HEAD.
- **The no-table-driven-tests convention now holds root-wide** — the two remaining `t.Run` clusters are standalone tests: `pattern_propagation_test.go`'s forking-middlewares table became four per-middleware `Test*_PropagatesRoutePattern` tests over a shared `assertPatternSurvivesFork` helper, and `stack_integration_test.go`'s composition subtests became six standalone tests (each building its own stack via `newFullStackHandler`; the panic and rate-limit scenarios renamed to match their own mini-stacks). security_test.go's clusters had already been converted earlier (0076791). The httpspec BDD specs keep `t.Run` by design — parallel human-named subtests are that package's contract. Full suite green under `-race`; golangci-lint 0 issues.

## [endpoints/v0.1.0] - 2026-11-06

First release of the `endpoints` sub-module, tagged from this commit. No root tag moves — the root module stays at `v1.8.0`, and its `[Unreleased]` entries above remain unreleased. Owner ruling (2026-11-06): the pre-1.0 iteration tier, not `server_timing`'s day-one-v1 posture — 0.x semantics govern, so the API shape keeps iteration freedom while real consumers validate it.

### Added

- **Self-describing route registration with a content-negotiated `GET /endpoints` listing** (`github.com/larsartmann/httputil/endpoints`, stdlib-only, zero dependencies — the owner-requested `/endpoints` feature, built as its own Go module like `server_timing` so the frozen v1.x root surface stays untouched). `*http.ServeMux` cannot enumerate its patterns, so a `Registry` is the source of truth: `Handle`/`HandleFunc` mount a handler on the mux AND record its route in one declaration, and `Handler()` serves the listing — JSON for API clients (json/v2, the default for absent/garbage `Accept` too), an HTML table for browsers (`text/html`, `text/*`), picked by RFC 9110 q-value negotiation that never 406s, with `Vary: Accept` + `Cache-Control: no-store`; other methods get 405 + `Allow`. Wiring errors are values, never panics (nil mux/handler, empty/non-UTF-8 pattern or summary, and ServeMux-rejected patterns are translated from the mux panic into classified errors). 100.0% statement coverage under `-race`; 70 claim-named tests, 3 fuzz targets (nightly rotation), 4 benchmarks, 3 self-contained examples. The q-value parser is a deliberate, documented clone of the root parser (Accepted Code Duplication in [docs/architecture-reference.md](docs/architecture-reference.md) — module isolation beats a shared dependency); repo wiring mirrors `server_timing` (go.work member, per-module `.golangci.yml` + MIT LICENSE + README, `endpoints-standalone` flake check, sentinel AST guard, CI lint/govulncheck/nightly-fuzz steps, Release workflow tag trigger). This release lands the one-time setup: the `apidiff/endpoints.export.zip` baseline (wired into the ci `apidiff` job and prerelease gate 3b), the pkg.go.dev badge in `endpoints/README.md`, and this compare-link.

## [1.8.0] - 2026-11-04

Correction of record (2026-11-06): the tag was cut from `c4094bb` while these entries still sat under [Unreleased], so no `[1.8.0]` section or compare-link retarget was frozen at tag time. The section is reconstructed from the verified diff `v1.7.0...v1.8.0`; the tag itself is untouched (never retagged).

### Added

- **Mechanical enforcement of the frozen-API promise: the apidiff gate** — export-data baselines of both modules at their released tags (`apidiff/httputil.export.zip` at v1.7.0 including httpspec, `apidiff/server_timing.export.zip` at v1.0.3, convention in `apidiff/README.md`), a shared gate script (`scripts/check-apidiff.sh`) that fails on any incompatible exported-API change (apidiff exits 0 even on findings, so the report is the failure condition), wired into three layers: the new `apidiff` CI job on every push/PR, gate 3b of `scripts/prerelease-check.sh` before any tag, and the fleet-wide BuildFlow `apidiff` step. The first baselines were verified against master (compatible) and the gate was negative-tested (a renamed export fails it). [docs/v1-stability.md](docs/v1-stability.md) now documents the enforcement; the prose-only era is over.
- **Workflow policy vet: the `policy-vet` CI job** — installs pinned cue v0.17.1, checks out `LarsArtmann/cue-policy` at a pinned commit, and vets `release.yml` against `#ReleaseWorkflow` and `ci.yml`/`nightly-fuzz.yml` against `#CIWorkflow` (pin formats, runner allowlist, permission shape — the policy classes actionlint has no concept of). Fleet adoption ruling and the CUE-vs-actionlint delta matrix live in the policy repo's `docs/` (2026-11-02); the matching BuildFlow `cue-vet` step landed fleet-side.
- **Integration guide for go-health** — [docs/integrations/go-health.md](docs/integrations/go-health.md) documents how the fleet's health-probe SDK composes with httputil: the health.go stubs as the zero-dependency floor, the `up`/`down` vs `pass`/`warn`/`fail` vocabulary mapping, the endpoint split (liveness stays open), drain ordering (flip the probe before the server drains), and the Server-Timing per-check bridge. Proven on the go-health side by its `httputil-interop` fixture module; the README Health Checks section and FEATURES now point at it. Docs-only — no API change, no dependency either direction.
- **Nonce detects double-CSP writers at request time** (`nonce.go`) — when `Nonce` is chained after a middleware that already set `Content-Security-Policy` (the documented case: `SecurityHeaders` with `ContentSecurityPolicy` set), it now logs `security.csp_conflict` (new code in the `security` domain, message template in `errors.go`) as a log-only diagnostic: served behavior is deliberately unchanged (the nonce-bearing CSP still overwrites the static one), but the previously silent CSP loss is now observable. The reverse order (Nonce outer, static CSP inner) stays silent — request-time detection can only see the outer-writes-first order. Keep exactly one CSP writer per chain. Pinned by `TestNonce_CSPConflict_OuterCSPOverwrittenWithWarning` and `TestNonce_NoOuterCSP_NoConflictWarning`.

### Fixed

- **The Release workflow now carries a concurrency guard** — a manual second tag push could previously race an in-flight publish; releases are serialized per ref with `cancel-in-progress: false`. Found by the new `#ReleaseWorkflow` schema on its first vet (the pilot's proof-by-finding).
- **The commit-lint job no longer splices `github.head_ref` into an inline shell command** — attacker-controlled on fork PRs; the refs now travel through environment variables (actionlint's documented mitigation, its finding of the pilot sweep).

### Changed

- **The BuildFlow pipeline skips the `erraudit` step** (`.buildflow.yml`) — BuildFlow's fix phase applies every erraudit `SuggestedFix` in-process, which re-lands the `var errX error` rewrite hints for this repo's load-bearing `*errorfamily.Error` sentinels and compile-breaks the example suite (recurrence #5, root-caused to `buildflow --fix` itself). The step stays skipped until erraudit stops emitting SuggestedFixes for load-bearing sentinels; the real erraudit gates (`legacy_as`, `stdlib_constructor` via `scripts/prerelease-check.sh`) are unaffected.

## [1.7.0] - 2026-10-25

No coordinated sub-module cut: `server_timing` has zero drift since `v1.0.3`, so no `server_timing/v*` tag ships with this release; the root `go.mod` requires the published `v1.0.3` from the module proxy.

### Added

- **Listener injection: `NewServerListener(ln, cfg, handler)`** (`server.go`, issue #41) — the composition seam for wrappers that need to own the bind (synchronous bind-failure classification, readiness observable before serving, socket-activated or unix-socket listeners). Ownership semantics match `NewServer` for everything except the bind: `Start`/`StartTLS` serve the injected listener without ever binding, `Shutdown` drains and closes it, timeouts and the TLS 1.2+ floor apply as usual, and `Addr()` is derived from `ln.Addr()` (the bound listener is the address authority). `ListenerAddr()` reports the injected listener from construction, so post-bind startup hooks need no start-polling. Single-serve by ownership: `net/http` closes a listener when serving ends, so a restart after the first serve finished returns the classified `server.listener_consumed` Rejection (bind a fresh listener and build a new `Server` to serve again); `NewServerListener(nil, …)` returns `server.listener_nil` and leaves nothing to close. `ExampleNewServerListener` demonstrates the synchronous-readiness loop; tests pin the no-rebind behavior, unix-socket serving, HTTPS over the injected listener, and the consumed-rejection contract for both start paths, plus a 16-goroutine start-race stress test proving exactly one serve wins and every post-serve retry gets a classified rejection.

### Fixed

- **The published `go.mod` no longer carries a filesystem `replace` for `server_timing`** (issue #43) — `v1.6.0` shipped with `replace github.com/larsartmann/httputil/server_timing => ./server_timing`, which is ignored in consumer builds (harmless there) but makes every main-module-position load refuse the module: `go doc github.com/larsartmann/httputil@v1.6.0 <symbol>` fails with "contains one or more replace directives". The line is gone from master; local cross-module work goes through the tracked `go.work`, the root `go.sum` now carries the `server_timing v1.0.3` hashes, and the CI/release module-boundary checks build each module `GOWORK=off` against the proxy exactly like a consumer. `v1.6.0` itself is immutable (never retagged); `v1.7.0` is the replace-free version.
- **`Shutdown` before `Start` is now a true no-op** (`server.go`) — it previously forwarded to `net/http`'s `Server.Shutdown`, which marks the embedded `http.Server` as shut down, so any later `Start`/`StartTLS` returned `ErrServerClosed` immediately and *silently*: no serve, no error on the returned channel. `Shutdown` on a never-started `Server` now returns nil without touching the embedded server. For `NewServerListener` servers this also preserves the `ListenerAddr`-from-construction promise (the caller's listener stays open, addressable, and servable). Pinned by `TestServerShutdownBeforeStart_IsNoOpAndStartStillServes` and `TestServerListener_ShutdownBeforeStart_IsNoOpAndStartStillServes`, both mutation-probed.

## [1.6.0] - 2026-10-24

Coordinated cut: `server_timing/v1.0.3` is tagged from the same commit (no API change; the sub-module gains the sentinel-guard test, the 2026-10-15 examples, and a README line covering `NewServerTiming`/`WithServerTiming`).

### Added

- **OpenTelemetry interop: `RecoveryConfig` + `RecoveryWithConfig`** (`recovery.go`) — an additive constructor beside the unchanged `Recovery(logger)` exposes a nil-default `OnPanic(r *http.Request, recovered any)` hook that runs after the panic is logged and before the 500 is written, so consumers can record `exception.*` span events (e.g. `span.RecordError`) without httputil taking a telemetry dependency. A panicking hook is logged and swallowed; a nil `Logger` falls back to `slog.Default`. `Recovery` is now `RecoveryWithConfig{Logger: logger}` and behaves exactly as before. Guide: [docs/integrations/otel.md](docs/integrations/otel.md).
- **`httpspec.TracingSpecs()` and `httpspec.RunTracing`** — four handler-level specs cover both W3C trace-context headers (a valid `traceparent` or `tracestate` never causes a 5xx; a malformed one behaves like an absent header). `RunTracing(t, middleware)` verifies the middleware layer directly: `traceparent`, `tracestate`, and `r.Pattern` reach the wrapped handler, no header is invented, method/path/body arrive unmodified, status/body pass through, and `Flusher`, `Pusher`, and `Hijacker` survive the writer wrapper. Every check is mutation-probed.
- **OTEL integration guide and lane ruling** — [docs/integrations/otel.md](docs/integrations/otel.md) documents the two lanes (`go-appkit/otel` = SDK/provider, httputil = zero-dependency hooks/contracts), the canonical middleware ordering (tracing outermost, Recovery inside the span), exception-event bridging, correlation guidance, and verification steps. An `httputil/otel` sub-module is a recorded non-goal.
- **Deeper tracing contracts: `tracestate`, request invariance, and `Pusher`** — `TracingSpecs()` now covers both W3C trace-context headers (4 specs: valid traceparent/tracestate never 5xx, malformed ones behave like absent headers), and `RunTracing` gained two middleware-level checks that the first release missed: the forwarded request keeps its method, path, and body (a wrapper that drains the body breaks every POST handler under tracing), and `http.Pusher` survives alongside `Flusher` and `Hijacker`. Request passthrough now also asserts `tracestate`. Every new arm is mutation-probed, including a body-draining, a method-rewriting, a path-rewriting, and a tracestate-stripping fake. The guide gained a sampling section (env-native `OTEL_TRACES_SAMPLER`, `WithSampler`, and why a ratio sampler must be wrapped in `ParentBased`), and `compose-bundles.md` gained an ordered tracing bundle with the Recovery-inside-the-span rule.
- **Executable OTEL interop proof** (`testdata/otelinterop/`) — a separate Go module that compiles the three guide snippets (both lanes plus the `OnPanic` bridge) and runs `httpspec.RunTracing` against the real `otelhttp` and `go-appkit/otel` middlewares, including the full prescribed chain (tracing → Recovery → RequestID → CORS). It lives outside the root `go.mod`, so the library keeps its four-dependency policy; the new CI job `otel-interop` runs `go build ./...` and `go test -race ./...` with `GOWORK=off` so a snippet that stops compiling fails the build instead of a consumer's editor.
- **Sentinel guards in both modules, and guard self-tests** — the root AST guard gained a record-reporter self-test that proves the detector is not vacuous (a file with one annotated sentinel must produce exactly one finding naming it), and `server_timing/sentinels_type_test.go` mirrors the guard plus its self-test. That module has no error-family dependency today, which is precisely why the backstop belongs there: a future adoption of classified errors must not inherit the 2026-10-15 incident class.
- **Local pre-sweep stopgap** (`scripts/pre-sweep-check.sh`) — build + vet + both sentinel guards in about thirty seconds, for the window the daemon's missing pre-sweep build gate leaves open. Documented in the AGENTS Commands block, and `scripts/prerelease-check.sh` gained step 4a that names the guard tests explicitly so a rename cannot silently drop the gate.
- **AST guard against the error-interface sentinel sweep** (`sentinels_type_test.go`): parses every non-test file in the package and fails the build when an `err*`/`Err*` variable is declared with an explicit `error` type. This is the mechanical counterpart to the do-NOT-migrate policy (an explicit annotation strips `WithContext`/`WithCause` from the sentinel and breaks clone call sites); mutation-proven by re-adding one annotation. Recurrence ×3 on 2026-10-15 made prose insufficient.
- **Content-language negotiation middleware** (`Language`, `language.go`): negotiates a response tag from `Accept-Language` — or from query-parameter, cookie, and URL-path-prefix extractors composed via `LanguageExtractorChain` — against a configurable supported set; stamps `Content-Language` and `Vary: Accept-Language`, stores the served tag in the request context (`WithLanguage`/`LanguageFromContext`/`LanguageFromRequest`), and falls back by primary subtag through the built-in matcher (`de-AT` serves `de`) with a pluggable `TagMatcher` escape hatch for full BCP 47 matching. Validate-and-log constructor, `FuzzParseAcceptLanguage` oracle fuzz target, `ExampleLanguage`. Opt-in contract checks via `httpspec.LanguageSpecs()` (Content-Language present, Vary lists Accept-Language); integration guides for `golang.org/x/text` and go-i18n under docs/integrations/.
- **Language measurement batch** (2026-10-15): `BenchmarkLanguageStaticRequest` isolates the middleware from the httptest recorder (bare-header writer over `io.Discard`) and proves the 584 B/op baseline was already allocation-clean in steady state — identical B/op and allocs/op, slightly lower ns/op — closing the harness-realism question by measurement; `ExampleKeyedRateLimiter_evictionTTL` demonstrates lazy TTL eviction deterministically (a 1 ns TTL guarantees the first key is always swept before the second is admitted, no fake clock needed).
- **Compression test/doc batch**: `FuzzCompression` gained an `AbsentEncodingFirstConfigured` branch invariant (header-less requests compress exactly under the legacy policy, round-trip preserved) and a `Range` passthrough parameter; `art-dupl` is now pinned in flake.nix to the commit the clone baseline cites (0.7.0-81ce00b, `buildGoModule.override` with go_1_27); the trusted-proxy test file's parse preamble collapsed into a `t.Helper` constructor, restoring the 0-groups `-t 2` clone baseline; the issue #4 follow-up comment no longer cites a daemon heuristic commit (replaced with the v1.2.0 tag reference); the ABNF-vs-Go-normalization oracle audit verdict: both wire-format oracles (Accept-Encoding q-values, Accept-Language) are conformant at the outcome level — OWS trimming is SP/HTAB-only, the 3-digit q fraction and 1.000/1.001 boundary match RFC 9110, and the two contained leniencies (sign chars accepted-but-neutralized, malformed-q keeps default weight) are code-documented and fuzz-pinned.
- **CSRF test-depth batch**: scheme-less `TrustedOrigins` e2e (constructor rejects loudly, request path never grants the entry trust), `forwardedProtoFromTrustedProxy` branch tests (untrusted remote, empty header, non-http(s) scheme, case/first-hop normalization), `requestScheme` TLS/XFP branches, `CSRFTokenHXHeaders`/`CSRFTokenFormField` token-less branches, a lowercase-method pin (nosurf's safe-method set is case-consistent: `post` is unsafe), and a new `FuzzCSRFMiddleware_XFPAttestation` target pinning that an https Origin + same-origin attestation is a conflict exactly when XFP is not honored as https.
- **Range-aware compression guard** (`compression.go`): requests carrying a `Range` header now pass through uncompressed (nginx-style), because a compressed body contradicts the client's byte-offset contract — the exact hand-rolled CORS/Range interplay bug the consumer audit caught in the fleet. `Vary: Accept-Encoding` is still stamped; `206` responses arrive as the verbatim representation. Behavior addition only (frozen-API-safe); pinned by byte-exact passthrough/control tests, a `Range` fuzz-parameter invariant, and a design note (docs/planning/2026-10-10_06-45_range-aware-compression-design.md).
- **Opt-in CSRF boot warning for the silent XFP trust gap** (`CSRFConfig.BootLogUntrustedForwardedProto`, `csrf.go`): `X-Forwarded-Proto` is honored only from trusted proxies, so a deployment behind a TLS-terminating proxy that never lists the proxy silently gets no XFP trust path — its `https` Origin reads as a plaintext mismatch with no signal until requests fail. Setting the new opt-in flag emits one construction-time warning for that combination (no effect when `TrustedProxies` is configured); default off, no behavior change.
- **Context-aware logging variant** (`LoggingFromContext`, `logging.go`): resolves the `slog.Logger` per request from the request context (the DiscordSync workaround, upstreamed), falling back to the given logger when the context carries none; when neither yields a logger the request is served without a log line, so deployments can scope logging per tenant/trace instead of per handler. Shares the exact attribute set with `Logging` via a common emission helper, so the two variants cannot drift.
- **Trusted-proxy-gated client-IP keying** (`KeyExtractorFromTrustedClientIP`, `ParseTrustedProxies`/`TrustedProxySet`, `ratelimit_keyed_trusted.go`): honors `X-Forwarded-For`/`X-Real-IP` only when the socket peer is inside a trusted CIDR set — the safe alternative to `KeyExtractorFromClientIP()` for deployments whose proxy appends to, rather than strips, the forwarding list. The list is walked right-to-left skipping trusted proxies, so a client-forged leftmost entry cannot outrank the honest appending proxy's entry; a malformed list is distrusted as a whole; the extractor never returns `""` (the shared-bucket failure mode). `ParseTrustedProxies(nil)` substitutes the loopback-only default (local proxies and tests work unconfigured; execution-probe pinned); an invalid CIDR fails construction with the classified `ratelimit.trusted_proxy_cidr_invalid` Rejection instead of silently narrowing trust. `TrustedProxySet` also exposes `ClientIP(r)`/`Contains(ip)` for non-rate-limit consumers (vote guards, logging). Libraryizes the CV-pattern trust gate six fleet consumers hand-roll (consumer-audit filings 005–007); design note: docs/planning/2026-10-10_05-50_trusted-client-ip-extractor-design.md.
- **Post-v1.4.0 review residue batch** (2026-09-27 full-code-review f-list, closed 2026-10-10): `AbsentEncodingPolicy.String()` ("identity"/"first-configured"; unknown values render `AbsentEncodingPolicy(N)`); `KeyedRateLimiterConfig.Validate` now rejects `Burst` above `math.MaxInt32` (classified `ratelimit.keyed_burst_too_large` Rejection — the bucket size feeds a signed-int conversion that overflows on 32-bit platforms); the keyed-limiter godoc states the default `Retry-After` value (Window in truncated whole seconds); the `MiddlewareStack` zero value is documented usable and execution-probe pinned; `Timeout` negative-duration semantics pinned (already-expired context, handler status passes through); httpspec examples for `ExpectVaryContains`/`ExpectNotModifiedWithETag`, with two pre-existing examples made self-contained per the examples convention; `-shuffle=on` added to both CI test steps; error-template/family consistency re-verified by the extended completeness tests; three residue items were found already done (invalid-gzip 400 test, StartTLS listener-occupation fixture via the M08 port-conflict tests, the `scripts/coverage-threshold 95` CI gate) and the off-cycle `prerelease-check.sh` run was executed.
- **Tooling/docs hygiene batch**: SECURITY.md gained a Security Practices section (the fleet `securitymd` BuildFlow linter requires the heading; the content summarizes the repo's real validation, fuzz-oracle, and CI practices); the blanket noctx test exclusion narrowed to a text-scoped rule for `httptest.NewRequest` (the one unfixable class — the genuinely context-less test sites were migrated to context-aware equivalents in both modules: `Do(newTestGetRequest(t, url))`, `new(net.ListenConfig).Listen(ctx, …)`, `tls.Dialer.DialContext`); `nix flake check --all-systems` verified all-checks-pass (darwin accepted, recorded in AGENTS); the buildflow findings-gate composition re-baselined — the dry-run caught the newly wired `securitymd` tool exactly as the guard intends, and the section satisfies it.
- **Benchmark baseline mechanized**: a full root-module 3s×5 run is committed as `docs/benchmarks.bench.txt` and CI's benchmark job now posts a `benchstat` comparison against it into the job summary (informational — shared CI runners are too noisy to gate on); both remaining † load-flagged rows caught their quiet window on 2026-10-10 (`MaxKeysChurn` 620→460.5 ns/op, `Negotiator/browserMulti` 127.9→73.71 ns/op) and the httpspec table was re-measured clean (every row improved or within noise; the one-short-window caveat retired).
- **Examples and docs sweep** (2026-09-27 review §f residue): server_timing gains `ExampleServerTiming_MeasureWithDesc` and the nil-safe `ExampleServerTimingFromContext` (records on a missing collector without nil checks); the root package gains `ExampleNewKeyedRateLimiter` (deterministic `MaxKeys` eviction walk asserted via `ActiveKeys`); `httptest.NewTestServer` (Go 1.27, synctest-ready) was evaluated for the Timeout-middleware tests and NOT adopted — the tests contain no real-time waits to virtualize; go-error-family's accepted conditional-request guidance (upstream issue #5, closed as implemented) is now linked from README's Error Classification section and the architecture-reference (428 = Rejection, 412 = `NewConflict(...).WithHTTPStatus(412)`, 304 = success path); `docs/external-claim-extraction.md` records the proven raw-source verification patterns (gh api contents, download+grep, mdn/browser-compat-data); the architecture-reference export inventory was re-verified file-by-file against the tree and two method rows completed (`KeyedRateLimiter.Middleware/Check/ActiveKeys`, the `MiddlewareStack` method set).

### Changed

- **Writer-pool contract hardened** (`compress_pool.go`, 2026-09-11 full-code review finding 9): the pool now owns its `WriterFactory` (`acquire(dst)` no longer takes a factory parameter that the pooled path silently ignored), the construction probe and the pool refill panic on a `(nil, nil)` factory return (the documented factory-contract panic class inside `Recovery`'s envelope), the direct (non-pooled) path returns the classified `compression.pool_type_unexpected` error instead of letting a nil writer reach a request, and pooled elements carry owner provenance — `release` drops writers that did not come from this pool, so a foreign writer can never poison it. Internal contract hardening only; no API change.
- **`GOEXPERIMENT=jsonv2` dropped from all four CI workflows and the documented erraudit commands** — `encoding/json/v2` is standard (non-experimental) in Go 1.27, so the flag is a no-op there (the shipped opt-out is now `nojsonv2`); the full test suite and all three erraudit gates verified exit-identical without it, completing the 2026-09-11 DECISION_LOG plan (`go.mod` had already moved to `go 1.27`). Also clears the standing gopls `stdversion` warnings the decision had accepted as noise.
- **golangci-lint bumped to v2.14.0; exact-Go-patch pins retired** (owner decision 2026-10-09) — v2.14.0 is built with go1.27.0 and lints this repo clean (0 issues) under the go1.27.2 toolchain, the exact export-data combination that broke the pinned v2.13.2; the setup-go pins in ci.yml's Lint job and release.yml's `GO_VERSION` return to `1.27.x`, and RELEASE.md gate 6.6 now guards the golangci-version-vs-current-Go-patch check directly.
- **Nightly-fuzz issue reporting switched to one rolling issue, auto-closed on the first green run** (owner decision 2026-10-09) — a failed nightly comments on (or creates) a single open `nightly-fuzz`-labeled issue, deriving failing targets from the corpus files a crash leaves under `testdata/fuzz/`; the previous per-night filer opened 27 issues in 24 days, every one a re-report of four already-fixed harness/invariant classes or an infra false positive — zero real production bugs.
- **Nightly fuzz rotation completed: all 30 targets now run on schedule** — the four newest targets (`FuzzCORSPreflightPrivateNetwork`, `FuzzCSRFTokenHTMLFormatters`, `FuzzCSRFMiddleware_XFPAttestation`, `FuzzTrustedProxySetClientIP`) joined the workflow with uniform 300-second budgets; smoke-running them before their first scheduled run caught the crasher documented under Fixed below instead of letting the nightly file it.
- **Consumer-audit pipeline is now code, and the three unverified audit claims are closed** (`scripts/consumer-audit/`, 2026-10-10): who-uses sweep → go.mod pins → corpus → 11-pattern grep pack → report scaffold, smoke-tested end-to-end at 46 consumers / 1,423 call sites; the open claims resolved with a dated verification log in `docs/review/lint/000-index.md` (overview's `s.rateLimit` is a hand-rolled x/time/rate bucket, not httputil; storbi's 1 MiB body limit is correct `MaxBodySize` usage; GmbH sets no cookies — header-JWT auth, the 003 cookie class vacuous).
- **`server_timing` tags now get GitHub Release objects** (owner decision 2026-10-09) — the Release workflow's tag trigger includes `server_timing/v*`, so a coordinated cut (one commit, both tags, one push) produces both objects automatically; `server_timing/v1.0.2` was backfilled from its existing tag.
- **CI preflight job fails fast on stale toolchain pins** — a new `preflight` job extracts the maximum `go` directive across `go.work`/`go.mod` and errors the run when the test/lint workflows' `GOTOOLCHAIN` pins lag it (the test and lint jobs now `needs: preflight`). The nine-day nightly-fuzz false-crash streak of 2026-10-05..09 (a go 1.26.8 pin rejected by go.work's ≥ 1.27 floor before any fuzzing ran) was exactly this skew, caught only by manual log triage; it now fails in seconds on every push.
- **`scripts/prerelease-check.sh` gates hardened** — new gate 4b runs the suite with `-race -count=10` (race-dependent flakes pass `count=1` clean but fail repeated race builds — the 2026-08-05 `cors_ratelimit_specs_test.go` lesson) and new gate 5b runs the doc-snippet-refs consistency script; the erraudit invocations were re-synced with the canonical Commands block (the `GOEXPERIMENT=jsonv2` prefix drop had missed the script).
- **treefmt golines width aligned with golangci-lint at 120 columns** (`flake.nix`) — the two formatter gates disagreed (treefmt ran golines at its default 100), so an edit could reflow cleanly for one gate and break the other; the alignment is the root-cause fix for the reflow fights that kept orphaning line-split `//nolint` directives (e.g. `compress_pool.go`'s wrapcheck suppression).

### Fixed

- **Lint green after the content-language middleware landed from a parallel session** — the new `language_test.go`/`language_fuzz_test.go` needed semantics-preserving fixes to satisfy the linters (helper parameter always receiving the same value, `strings.SplitSeq`/`strings.Cut`/integer-range modernizations, cookie attributes for gosec G124) and `compress_pool.go`'s `//nolint:wrapcheck` directive was restored to its single-line form after a formatter split orphaned it; a compile-time `var _ Middleware = servertiming.Middleware(nil)` assertion (`chain_test.go`) now pins the accepted cross-module `Middleware` alias pair against silent drift. The middleware itself is the owning session's work; these are the CI-greening session's fixes.
- **`FuzzCSRFTokenHTMLFormatters` oracle modeled the wrong stdlib version** — the smoke run of the newly rotated nightly target crashed in 0.08 seconds: Go 1.27's encoding/json (json/v2) rejects invalid UTF-8 where v1 coerced it to U+FFFD, so `CSRFTokenHXHeaders` fails closed to an empty `hx-headers` attribute for a context token carrying invalid UTF-8. Fail-closed is the security-safer direction (coercing would render MORE attacker-controlled attributes), so production code is untouched — the oracle now models the contract, `TestCSRFTokenHXHeaders_InvalidUTF8TokenRendersEmpty` pins it, and the minimized seed lives in the committed corpus. Oracles must model stdlib VERSION semantics, not just parser postures.
- **Error-sentinel annotations reverted (2026-10-15)** — a mechanical sweep typed 12 package error sentinels as the `error` interface, breaking every `WithContext` call site (a concrete-type method) starting with the CSRF example: the exact trap the do-NOT-migrate policy names, chasing advisory-only `sentinel_concrete_type` findings that policy leaves unmigrated. Reverted to the concrete sentinels; both real erraudit gates verified exit 0 after.
- **Master green again after the sentinel sweep re-landed (2026-10-23)** — the auto-commit daemon re-applied the error-interface annotations twice after deliberate reverts (`28681f2` → `e6431ce`, `a6e0a12` → `0ae65b9`), so master stayed red and pushed from 2026-10-15 19:31 onward. Fifteen declarations across nine files had lost their concrete `*errorfamily.Error` type; only `ErrCSRFInvalid` broke compilation (the sole sentinel with a direct `.WithContext` call in compiled code), the other fourteen were latent pattern violations that would have surfaced on the next consumer. All fifteen restored to inferred concrete types; `go vet`, `go test -race` (both modules), and lint green.
- **`FuzzCSRFMiddleware_XFPAttestation`'s oracle rejected a scheme the parser accepts** — a 30-second smoke run of the refactored target produced `xfp="httpS"` and failed with "https origin must be an attestation conflict" while the middleware correctly honored the header. `forwardedProtoFromTrustedProxy` normalizes case and takes the first comma-separated hop, so the oracle's spelling list (`https`, `HTTPS`, `https, http`) was stricter than the parser. The oracle now mirrors the documented normalization (`strings.Cut` + `TrimSpace` + `EqualFold`); the minimized input is committed under `testdata/fuzz/` as a regression seed. Same class as the 2026-10-10 Accept-Language finding: build the oracle from the parser's real posture, not the spec's grammar.

### Documented

- **Cross-repo and verification closures harvested from TODO_LIST** (2026-10-23 docs-health pass) — five struck rows had their verdicts only in status reports, so they are recorded here before the rows are deleted: (a) the BuildFlow upstream residue was filed as issues #58 (fix-by-default), #59 (module-inventory check), and #60 (mutation-verify convention) on 2026-10-15; (b) the go-etag hygiene batch landed in go-etag `7f39f78` + `ff2cf28` (snippet checker ported and wired into CI, glossary rows and dated drift banner, no-fuzz decision recorded); (c) the "ripple golangci-lint v2.14.0 into BuildFlow" item was resolved by correcting its premise — BuildFlow pins no lint version at all, and the real fleet pin was go-etag's `ci.yml`, bumped to v2.14.0; (d) the `server_timing`/limiter example rows were verified already complete in-tree (`ExampleServerTiming_MeasureWithDesc`, `ExampleServerTimingFromContext`, `ExampleKeyedRateLimiter_evictionTTL`); (e) the BuildFlow "format downgrade" issue is obsolete rather than unfiled — the go-directive strip became fleet policy on 2026-10-03 and gained the `honor-the-pin` opt-out on 2026-10-14.
- **The sentinel sweep has a named actor and it is a fleet rule, not a tool** (2026-10-23) — `erraudit` has no `--fix`, so the re-lands were an agent applying `BuildFlow/docs/GOTCHAS.md` #125 (*"sentinel variables MUST be declared as the `error` interface type"*) to a repo where the opposite holds. That rule fits BuildFlow's sentinels (compared with `errors.Is`, never calling `.WithContext`) and breaks httputil's, which are load-bearing. Current erraudit (`119791b`) already splits the 51 findings into 36 labeled load-bearing and 15 hinted, but `ErrCSRFInvalid` is still hinted because its only method call site lives in `example_test.go` and the tool's load-bearing analysis reads non-test files only — acting on that hint recreates the outage. Recorded in the AGENTS erraudit block and in the daemon gate proposal; the cross-repo corrections are owner-gated, not silent edits.
- **OTEL lane ownership and the RequestID correlation decision are recorded rulings, not open questions** — AGENTS.md "Observability Lane — OTEL Ruling (2026-10-23)" fixes the split (go-appkit/otel owns SDK/provider setup and exception events; httputil owns zero-dependency hooks and ordering) and records that an `httputil/otel` sub-module is a non-goal; `docs/planning/2026-10-23_17-20_requestid-correlation-ruling.md` recommends the single correlation mechanism (echo `X-Correlation-ID` with fallback, `correlation_id` baggage as the cross-service complement, and the W3C trace ID never seeding the request ID) and is waiting only on the owner's nod before the backlog item starts. `docs/architecture-reference.md` and ROADMAP cross-link both.
- **Baselines re-measured from the tree, not carried forward** (2026-10-23): coverage is 98.7% root / 98.6% `httpspec` / 100% `server_timing` under `-race` (the FEATURES gap registry was rewritten with the current function list and reasons); the erraudit advisory ledger reads 51 `sentinel_concrete_type` (36 now labeled load-bearing by the tool, 15 carrying a rewrite hint) plus 1 `legacy_is`, both real gates exit 0 — the collapse from 49 `errors.Is` advisories to 1 is a tool-build change (erraudit `119791b`), recorded in the AGENTS block so no future session "fixes" a count by arithmetic; the `art-dupl` clone baseline still shows exactly the two accepted pairs at `-t 1` and nothing actionable at `-t 2`.
- **`csrf.max_age_negative` is cause-chained to `ErrCSRFConfig`** (`csrf.go`): the negative-`MaxAge` validation error carries `WithCause(ErrCSRFConfig)` so `errors.Is(err, ErrCSRFConfig)` matches — aligning it with the legacy CSRF config codes' backward-compatibility contract. The chaining shipped in the v1.2.0/v1.3.0 window without its own changelog entry; recorded here as correction of record.
- **Correction of record for the v1.4.0 "All 40 examples" claim**: the overhaul bullet froze a count that was stale the moment it was written — the same-day example batch landed after the stat was taken (~51 at the v1.4.0 tag). The living inventory is FEATURES.md, re-derived from the tree with a stated methodology (most recently 2026-10-10: 58 examples); the frozen section stays immutable per the freeze policy. Recorded 2026-10-14 (docs-health pass).
- **Branching-flow residual triage is now a delta check** — the full row-level census of every `branching-flow` section (0.6.4, 2026-10-10, every row line-verified) lives at docs/review/lint/branching-flow-baseline-2026-10-10.md with per-class verdicts in docs/architecture-reference.md ("Branching-flow residual baseline"); future triage re-runs and diffs instead of re-verifying findings by hand, and the AGENTS.md BuildFlow bullet is trimmed to policy + pointers.
- **Language-train docs hardening recorded** (2026-10-10): the Vary citation was corrected — multi-line `Vary` field combining is RFC 9110 **§5.2**, while §12.5.5 defines Vary's semantics — and the CDN sub-claim narrowed to exactly what Cloudflare (per-Vary-header cache keys) and Fastly (spec-compliance recommendation) document; neither documents explicit line-merging. ROADMAP gained two Non-goals (`Accept-Charset` obsolete per RFC 9110 §12.5.1; no 406/confidence exposure from `Language()` — the D4 ruling) with all six plan D-gates marked RULED, and both 2026-10-10 status reports were fully annotated per docs-health. FEATURES/README counts were recomputed post-train (58 examples / 52 benchmark functions / 62 result rows / 30 fuzz targets) and `FuzzParseAcceptLanguage` joined the nightly rotation (26 of 30 targets at 5 minutes each; the target found three real parser bugs in its first 45 seconds).
- **RELEASE.md hardened from this cycle's near-misses** — new §6.7 server_timing drift-check (catching frozen-changelog/tag drift before the push, the failure class behind v1.1.0 and v1.4.2 shipping red) and §15 extended with a build-and-run consumer probe verified live via a local `replace` directive.
- **Coverage percentages re-verified from the CI artifact** (run 38018343009): root 97.9%, httpspec 98.6%; FEATURES.md's coverage registry refreshed accordingly (11 updated + 8 new gap rows, each documenting why it stays uncovered — a gap without a documented reason is a docs bug, per convention).
- **`RegisterErrorClassifications` needs no `sync.Once`** (`errors.go` doc comment): go-error-family v0.10.0 registers via `maps.Copy` under a mutex, making double registration idempotent — the doc records why the guard is deliberately absent (and must not be "simplified" in).
- **Server lifecycle settlement guarantee is now public API documentation** (`server.go`): `Start`/`StartTLS` godoc states that a delivered error implies full failure settlement — the listener is closed and `ListenerAddr()` reports `(nil, false)` before the error can be received — so retrying the same `Server` after any failure (bind error, Serve/ServeTLS error) or after `Shutdown()` is safe, and a start while listening returns the classified `server.already_started` error without affecting a later restart. Pinned by new tests: `Start` restarts after a bind failure, `StartTLS` restarts after a port conflict AND after unreadable certificate files (raising `StartTLS` coverage from 72.2% to 100% by injecting the previously untestable listen-failure branch), and a `StartTLS`-twice rejection leaves the server listening. FEATURES/README/architecture-reference lifecycle wording aligned.
- **AGENTS.md fact-loss audit against the 299→217 compression found no lost facts, two rotted pointers** (2026-10-15, T14): every removed narration from the `a10a8a2`→`59c1407` compression is preserved denser in-place or via pointer; the audit fixed the two plain-text pointer paths that rotted when the 25-report archive moved the 2026-09-11 verdict-history and vendor-pitfalls reports under `docs/status/archived/`.

## [1.5.0] - 2026-10-09

### Changed

- **Root module license switched from Proprietary to MIT** (`LICENSE`): the module is now redistributable, so pkg.go.dev renders its documentation and README for the ~18 known importers (previously "License: UNKNOWN — documentation not displayed due to license restrictions"; effective from the v1.5.0 tag, since pkg.go.dev indexes per tagged release). Owner decision 2026-10-09.
- **`server_timing` license switched from Proprietary to MIT** (`server_timing/LICENSE`): the nested module is now redistributable, so pkg.go.dev renders its documentation and README on the module page (previously "License: UNKNOWN — documentation not displayed due to license restrictions"; effective from the `server_timing/v1.0.2` tag, since pkg.go.dev indexes per tagged release).
- **License state stated at every consumer decision point** — the root README's License section and CONTRIBUTING.md now name both modules' MIT license explicitly (they previously described the project as single-license, with the root README claiming Proprietary).
- **Root module now requires `server_timing v1.0.2`** (`go.mod`, coordinated with this release): consumers resolving `httputil@v1.5.0` from the module proxy fetch the MIT-licensed sub-module version.

### Added

- **`server_timing/README.md`**: the sub-module's own end-user page — install, quick start, how-it-works, feature overview, and the measure-before-response-commit gotcha — as the rendered overview on pkg.go.dev's module page and GitHub directory view.

### Fixed

- **`compose-bundles.md` claimed `MiddlewareFunc.Then(nil)` panics** — the implementation serves a 500 with a diagnostic body and treats a nil receiver as the identity, precisely so wiring mistakes surface as a response instead of a crash (the library ships no `Must*` helpers for the same reason). The guide said the opposite; it now states the real behavior. Reading the source beat trusting the prose.
- **The OpenTelemetry guide's snippets did not compile** — both lanes wrote `httputil.Chain(mw1, mw2)(handler)`, but `Chain` takes the handler first (`Chain(handler, mw...) http.Handler`), so the documented form failed with "func(http.Handler) http.Handler does not implement http.Handler". Both snippets now use `Compose`, and the guide states the two valid spellings. Found by building the snippets in `testdata/otelinterop` instead of reading them.
- **`FuzzServerTimingMiddleware` harness no longer panics on adversarial fuzz inputs** (`server_timing/server_timing_fuzz_test.go`): `httptest.NewRequest` re-parses `"METHOD target HTTP/1.0"` via `http.ReadRequest` and panics on non-token methods (`"`) and unparseable targets (`0`, `/%`) — the 2026-09-30 nightly-fuzz "crash" (#31) was this harness defect, not middleware behavior. Inputs are now filtered exactly as `ReadRequest` would reject them and pinned as seeds (19.4M-exec local replay: clean).
- **CI green again after three independent master breakages** — the missing `[1.4.2]` CHANGELOG link definition + stale `[Unreleased]` target (`e70820f`), the Lint job's missing toolchain pin once go1.27.2's export-data version outpaced the pinned golangci-lint v2.13.2 (`8a592ab`), and the nightly-fuzz workflow's go 1.26 pin, which `go.work`'s ≥ 1.27 floor rejected before any fuzzing ran — nine false "crash" issues (#32–#40) closed as infra.

### Documented

- **Correction of record for `v1.4.1`**: that tag (2026-10-03) shipped without a CHANGELOG section; its diff vs v1.4.0 is infra/docs-only (nix module migration, GitHub-Actions dependency bumps, the 2026-09-27 full-code-review report) with no library changes. Relatedly, the v1.4.2 release commit lacked the `[1.4.2]` link definition and left `[Unreleased]` targeting v1.3.0, failing the CHANGELOG link check on every master CI run from 2026-10-08 (fixed in `e70820f`); the missing v1.4.2 GitHub Release was created from this cycle.

## [1.4.2] - 2026-10-08

### Added

- **Zero-value `MiddlewareStack` usability is now pinned** (`stack_test.go`): `TestMiddlewareStackZeroValueUsable` exercises `Add`/`Build`/`Names`/`Validate` on a stack declared without `NewMiddlewareStack` — the Go-idiomatic zero value works by design (the atomic snapshot pointer handles the never-stored state), and the test keeps a future refactor from silently breaking it.
- **`server_timing` carries its LICENSE** — the nested module's license file now ships in the repo so license scanners resolve it.

### Fixed

- **`Metrics()` now honors the validate-and-log contract** (`metrics.go`): it was the only middleware constructor that never called `validateConfig`, so a nil-`Recorder` config constructed silently and nil-panicked on the first request — contradicting the library's never-panics-by-design directive. The constructor now logs the misconfiguration and the middleware serves requests without recording (the documented fallback for configs that have no default), pinned by `TestMetrics_NilRecorderServesWithoutRecording`.

### Documented

- **`KeyExtractorFromRemoteAddr` per-connection caveat documented** (`ratelimit_keyed.go`): `RemoteAddr` includes the client port, so the key is per TCP connection, not per client — connection churn hands each new connection a fresh bucket, making the effective budget much larger than the configured `Limit` (a client that opens a connection per request is effectively unlimited); per-client-IP budgets want `KeyExtractorFromClientIP`, and the migration pointer now lives on the extractor itself.
- **Package doc no longer advertises the removed ETag adapter** (`doc.go`): the "ETag conditional requests via the go-etag adapter" claim survived the v1.1.0 adapter removal; the doc now states the real contract — `RegisterErrorClassifications` registers the go-etag error-code superset, and conditional-request handling lives in the separate go-etag module.
- **`decompression.go` dead-branch comment corrected**: the unreachable `default:` switch case claimed `Encodings` is "user-extensible" while `Validate` accepts only gzip and deflate; the comment now states the true contract (defensive dead code, passthrough remains the failure mode if a third encoding is ever added without a case).
- **`Metrics` added to the AGENTS.md validate-and-log constructor list**: the documented enumeration of constructors calling `Validate()` at construction omitted `Metrics` — accurate until the Fixed entry above closed the gap; the list now matches the code.
- **Coverage registry refreshed post-v1.4.0** (`FEATURES.md`): re-measured 2026-09-27 with race detection (97.9% `httputil` library packages / 99.1% `httpspec` / 100% `server_timing`); the 2026-09-23 CSRF test batch closed the `requestScheme`, `forwardedProtoFromTrustedProxy`, and `ValidateCSRF` gaps, and the sub-100% registry now carries current line numbers and percentages (12 entries, was 15).
- **Findings-gate residual classes completed** (`AGENTS.md`): flake-meta-checker (deliberate meta-less flake) and jscpd (the two per-module `.golangci.yml` files) documented as policy-accepted alongside branching-flow, erraudit, and go-structure-linter, with the triage rule that anything outside the named classes is new breakage.

## [1.4.0] - 2026-09-26

### Added

- **`httpspec.PrivateNetworkSpecs`** (`httpspec/cors_ratelimit_specs.go`): opt-in Local Network Access preflight spec (`SpecNameCORSPrivateNetworkPreflight`) for `WithExtraSpecs` — sends a Chrome LNA-shaped preflight (OPTIONS + Origin + `Access-Control-Request-Method` + `Access-Control-Allow-Private-Network`) and requires a 204 carrying `Access-Control-Allow-Private-Network: true`. Opt-in by design: compose it only when the deployment deliberately grants the capability (e.g. `CORSConfig.AllowPrivateNetwork`).
- **Godoc examples overhaul** (`example_test.go`, `server_timing/example_test.go`): every example on pkg.go.dev is now self-contained — the six root examples that referenced unexported test helpers (`newNoOpHandler`, `newWriteStatusHandler`, `newPanicHandler`) inline their handler doubles as local closures, so readers can copy-paste any example without invisible dependencies. New examples close the remaining coverage gaps: the `server_timing` sub-module gains its own example file (deterministic wire-format walkthrough via `ExampleNewServerTiming`, plus `ExampleServerTimingMiddleware` and `ExampleWrapServerTiming`); the CSRF token helpers are demonstrated end-to-end through real middleware output (`ExampleCSRFTokenFormField`, `ExampleCSRFTokenHXHeaders`); and the error-taxonomy routing API is shown against a real validator (`ExampleDomainOf`, `ExampleInDomain` driven by `CORSConfig.Validate`). All 40 examples across the root package, `httpspec`, and `server_timing` execute in the test suite with verified `// Output:` blocks.

### Changed

- **Clone-detection baseline is now clean at `-t 2`** (`compression_negotiator.go`, `csrf.go`, `server_timing/server_timing.go`): the three production micro-pairs art-dupl reported at threshold 2 are extracted. The Accept-Encoding scan loops share one `advanceWhile` skeleton with named `isEntrySeparator`/`isEntryContent` predicates (0 allocs/op on the negotiator benchmarks); the `withParsedTrustedProxies` failure exits drop their dead `TrustedProxiesCIDR = nil` stores (the function prologue already guarantees the all-or-nothing empty list); and `serverTimingWriter` merges the implicit-WriteHeader prologue into the idempotent `flushHeader()`, deleting the redundant `wrote` flag (it always equaled `injected`). No behavior change — `-race` suites, full lint (both modules), and the negotiator benchmarks stay green; `-t 1` retains only the cross-module `Middleware` alias pair and the standalone doc-snippet script's `if err != nil` pair.
- **go-etag v0.3.1 → v0.5.0; the minimum Go version is now 1.27.1** (`go.mod`, `go.work`, CI matrix, README badge): go-etag v0.5.0 (the release carrying the `metrics` package that replaced this repo's `etagmetrics` sub-module) declares `go >= 1.27.1`, so the module directive, the workspace, CI's toolchain matrix, and the README version claim move to Go 1.27.1+. The go-etag API httputil consumes (error-code registration via `RegisterErrorClassifications`) is unchanged. Post-v1.3.0 master briefly carried the dependency bump together with a `go 1.27` directive — a state no stock toolchain selection could resolve (an auto-commit daemon casualty that reverted the directive half of the coordinated change); this restores the consistent floor.
- **Release-gate hardening** (`.github/workflows/`, `flake.nix`): the Release workflow re-runs every CI gate (changelog links, doc snippets, module boundaries) on the exact tag commit before publishing — single-publisher design, a tag cut from red code cannot release silently — and its `GO_VERSION` aligns with the 1.27.x matrix. CI gains a lychee link gate (pinned `lycheeverse/lychee-action` v2.9.0), and `lychee` joins the flake devShell so BuildFlow's dev-mode markdown step no longer silently no-ops on a missing binary.

### Removed

- **`etagmetrics` sub-module** — moved to go-etag as the `metrics` package ([`github.com/larsartmann/go-etag/metrics`](https://github.com/larsartmann/go-etag/tree/master/metrics); design record: [go-etag `docs/planning/2026-09-22_23-25_move-etagmetrics-into-go-etag-metrics.md`](https://github.com/larsartmann/go-etag/blob/master/docs/planning/archived/2026-09-22_23-25_move-etagmetrics-into-go-etag-metrics.md)). The adapter counts go-etag's own hooks, so it belongs next to them: it was the only thing forcing this repo to track go-etag v0.4.0 (root pins v0.3.1), every hook-signature change in go-etag required a PR here, and nobody adopting go-etag would look in httputil for its metrics helper. Migration: swap the import — `github.com/larsartmann/httputil/etagmetrics` → `github.com/larsartmann/go-etag/metrics`; `Attach`/`Counters`/`Snapshot` are unchanged (the `HitRatio` formula is corrected there, see Fixed). The v1.3.0 tag keeps the old copy immutable, as always.

### Fixed

- **Nightly fuzz crash #24 was a test-invariant bug, not a `HeaderValue` bug** (`server_timing/server_timing_fuzz_test.go`): the fuzz target counted raw quote parity, so a correctly escaped RFC 7230 quoted-pair (`desc="\""`) read as "unbalanced". The invariant now walks the value as a quoted-string state machine (only unescaped quotes toggle), with regression seeds for the crashing shape; 30s smoke fuzz + `-race` clean.
- **`HitRatio()` double-counted every 304** (correction of record for v1.3.0's `etagmetrics`): the shipped formula was `NotModified / (Generated + NotModified)`, but go-etag's `On304` fires *in addition to* `OnETagGenerated` for computed tags — so `Generated` alone already counts every tag-computing response and adding `NotModified` counted each 304 twice (a fresh GET plus a conditional 304 reported 1/3 instead of 1/2). The corrected `NotModified / Generated` ships in go-etag's `metrics` package, with a documented caveat that 304s on handler-adopted tags (`SkipIfPresent`) fire `On304` without `OnETagGenerated` and can push the ratio above 1. The frozen v1.3.0 copy is unaffected by policy (tags are never retagged).
- **`server.go` builds clean under Go 1.27 lint** (`server.go`): the `http.Server` struct literal now sets `MaxHeaderValueCount: 0, DisableClientPriority: false` — `exhaustruct_v5` only flags the incomplete literal once the 1.27 toolchain's net/http adds those fields. Root `golangci-lint run` back to 0 issues (was 1).

### Documented

- **LNA spec churn confirmed against live Chrome docs (2026-09-23)**: the `Access-Control-Allow-Private-Network` preflight contract `AllowPrivateNetwork` implements is the Private Network Access draft, which Chrome put on hold — the shipping Local Network Access design (permission prompt, Chrome 142+) gates local-network fetches via a user permission and does not consult this response header. The middleware stays as-is (the header is harmless where unknown and PNA-era Chromium builds honor it); LNA compliance on current Chrome comes from the permission flow, not this header. Recorded in AGENTS.md alongside the field doc.
- `ConfigureNosurfHandler` doc comment now warns that the configuration is applied verbatim with no fallback (unlike `CSRFMiddleware`, a `SameSite=None` + `Secure=false` combination passes through as-is, unstorable in current browsers); `CSRFResponseHeaderMiddleware` doc now pins that it only ever writes a response header and cannot emit cookies, with a test asserting the property.
- `CSRFMiddleware`: known limitation documented — nosurf forks the request
  internally and does not propagate the matched ServeMux pattern back, so
  route readers outside the CSRF middleware (otelhttp, pattern-based
  metrics) see an empty `r.Pattern` for CSRF-wrapped routes. Unfixable from
  this package without wrapping nosurf internals; no default stack impact
  (CSRF is opt-in everywhere).

## [1.3.0] - 2026-09-22

### Added

- **`etagmetrics` sub-module** (`etagmetrics/`): turns go-etag v0.4.0's observability hooks (`OnETagGenerated`, `On304`, `OnBufferOverflow`) into ready-made atomic counters for cache hit-ratio and buffer-overflow monitoring. `Attach(cfg)` installs counting hooks on a copy of the consumer's `etag.ETagConfig` and returns the modified config plus a `*Counters`; hooks already present on the config are preserved and run after the counting hooks, so consumer instrumentation (Prometheus exporter, slog logger) and these counters coexist on one config. `HitRatio()` derives the 304 share of tag-computing responses; `Snapshot()` copies the values. Metric-agnostic by design — exposition format stays consumer-owned, mirroring the package's zero-logging stance. Includes a verified overflow-contract test (overflowed responses stream without an ETag; `OnETagGenerated` does not fire) and hook-overhead benchmarks (`BenchmarkETagMetricsHookOverhead` vs a hook-less baseline).

### Changed

- **`go-error-family` v0.10.0 → v0.10.1** (patch-level dependency refresh).

## [1.2.0] - 2026-09-16

### Added

- **`CORSConfig.AllowPrivateNetwork`** (`cors.go`): opt-in support for Chrome's Private Network Access / Local Network Access (LNA) preflight check. When true, the middleware-generated preflight response carries `Access-Control-Allow-Private-Network: true`, which Chrome requires before a page from a less-private address space (public internet, private LAN) may fetch subresources that resolve to a more-private one (LAN, localhost) — without the header, every such asset dies browser-side with \"blocked by CORS policy: Permission was denied for this request to access the `local` address space\" and the server never sees the request at all. The header is set only on the preflight 204 (never on actual requests, never with `OptionsPassthrough`, where the handler owns the preflight) and is sent unconditionally rather than echoed from the request header, so a Chrome-side change to the request signal cannot silently break it. Default `false`: enabling it is an explicit decision to grant cross-origin pages reach into a more-private address space. Closes the CORS blocker from the dnsblockd adoption analysis (33-project fleet consumer).
- **Review-pass test hardening**: the two full-code-review passes lost to LLM rate limits were re-run (chain/server/rate-limiter/id-generator tests, all of `scripts/`, the `Example*` scope); three findings fixed — the nonce × SecurityHeaders composition test now pins the documented guidance with an explicit static CSP and asserts the nonce-bearing policy overwrites it (`TestChain_NonceInnerToSecurityHeaders_OverwritesStaticCSP`, replacing a near-duplicate whose config could never exercise a precedence outcome), `TestServerServesRequests` resolves its port via `ListenerAddr` instead of a bind-close-rebind race and drops the stale ":0 never exposes the resolved port" comment, and the pre-commit hook's "staged files" wording now matches its full-package lint run.
- **`CSRFConfig.AllowInsecureSameSiteNone`** (`csrf.go`): opt-out escape hatch that keeps a `SameSite=None` cookie without `Secure` verbatim instead of the constructor's new `Secure=true` fallback. For legacy-client deployments and test rigs only — browsers implementing rfc6265bis §5.7 refuse to store the cookie, so with the flag set every state-changing browser request fails CSRF validation. `Validate` reports the combination either way.
- **Release-gate hardening**: `docs/RELEASE.md` gained an explicit step 12.5 (wait for CI green on the exact tag commit before publishing — the v1.1.0 tag shipped red on the docs-only link check because this step was implicit), and `scripts/prerelease-check.sh` runs `scripts/check-changelog-links.sh` as gate 8b so the local preflight is a superset of CI's changelog-link check.

### Changed

- **Requests without an `Accept-Encoding` header are served uncompressed by default** (`compression.go`, fixes #4): an absent header signals no explicit client preference (RFC 7231 §5.3.4), and minimal HTTP clients, health probes, and intermediaries that do not declare support may not decompress a compressed response — so `Compression` now serves the identity representation to header-less requests instead of compressing with the highest-priority configured encoding. The new `CompressionConfig.AbsentEncoding` field (`AbsentEncodingPolicy`) controls this: the zero value `AbsentEncodingIdentity` is the new safe default (also RFC-correct for an empty header value, which the spec defines as "no content-coding"), and `AbsentEncodingFirstConfigured` restores the exact v1.1.x behavior for deployments whose clients always decompress. `Validate` rejects unknown policy values with the new `compression.absent_encoding_invalid` code (Rejection). Explicit `Accept-Encoding` negotiation (q-values, identity, q=0 exclusions) is unchanged. Migration notes: [docs/migrating-to-v1.2.md](docs/migrating-to-v1.2.md).

- **`http.ErrNoCookie`/`http.ErrNoLocation` are classified Rejection instead of Transient** (`RegisterErrorClassifications`): the named cookie or header location is deterministically absent, so an unchanged retry can never succeed — the package's own taxonomy puts deterministic failures in Rejection. This changes `errorfamily.Classify`/`IsRetryable` results for consumers who route retry decisions on these stdlib sentinels. The `ErrCodeHijackFailed` doc comment and message template were aligned in the same pass (family stays Transient per the documented taxonomy; the template's Fix text no longer implies a deterministic failure). Migration notes: [docs/migrating-to-v1.2.md](docs/migrating-to-v1.2.md).

- **CSRF `TrustedOrigins` parsing is unified and fail-closed** (`csrf.go`): the attestation-consistency check now parses the origin list all-or-nothing, mirroring `nosurf.StaticOrigins` — any entry `url.Parse` rejects leaves no trusted origins at all, so the attestation check can never trust a different set than the nosurf handler enforces (previously a bad entry silently split the semantics: nosurf trusted nothing while the attestation check kept the parseable siblings). `CSRFConfig.Validate` additionally rejects entries that are not usable `scheme://host` origins (unparseable, missing scheme, or missing host) with the new `csrf.trusted_origin_invalid` code (Rejection, cause-chained to `ErrCSRFConfig`) — such entries can never match an Origin header and previously died silently. Construction still follows the validate-and-log contract: an invalid list falls back to same-origin-only validation, loudly logged. Migration notes: [docs/migrating-to-v1.2.md](docs/migrating-to-v1.2.md).

- **CSRF `SameSite=None` without `Secure` falls back to `Secure=true` at construction** (`csrf.go`): a `SameSite=None` cookie without `Secure` is ignored entirely by spec-compliant browsers (rfc6265bis §5.7), so the previously-honored misconfiguration meant the CSRF cookie never persisted and every state-changing browser request failed validation — self-announcing breakage, not silent degradation. The constructor now preserves the config's cross-site intent by forcing `Secure=true` and logs the fallback with the `csrf_samesite_insecure` code; `InvalidateCSRFCookie` applies the same fallback so the deletion cookie matches. `Validate` is unchanged and still rejects the combination; `AllowInsecureSameSiteNone` opts out (legacy-client deployments only). Plain-HTTP deployments behave identically at runtime — the cookie was already unstorable there — but now get a log line naming the fix. This completes the validate-and-log contract's "falls back" step: the combo was the one `Validate()` rejection the constructor honored verbatim (every other rejected config already remediates fail-closed). Design pass + owner ruling: [docs/planning/2026-09-15_csrf-security-degrading-config-design-note.md](docs/planning/archived/2026-09-15_csrf-security-degrading-config-design-note.md). Migration notes: [docs/migrating-to-v1.2.md](docs/migrating-to-v1.2.md).

### Fixed

- **Route patterns are now propagated back up through request-forking middleware** (`requestid.go`, `timeout.go`, `context.go`/`ClientIPMiddleware`, `nonce.go`, `server_timing/server_timing.go`): `net/http.ServeMux` stamps the matched pattern (`r.Pattern`, e.g. `GET /users/{id}`) on the request pointer it receives, so any middleware that re-forks the request with `r.WithContext` before the mux previously left every outer request's `Pattern` empty — silently breaking pattern readers wrapped OUTSIDE the fork (most notably `otelhttp`, whose span names collapsed to the bare method `GET` and whose `http.route` metric attribute vanished whenever it sat above a forking middleware). Each forking middleware now copies the fork's resolved `Pattern` back onto the request it was handed after `next.ServeHTTP` returns. Zero added allocations, cost within benchmark noise (measured pre/post, `-count=10`). Regression-pinned by `TestPatternPropagation*` in both packages; each case fails on its fork site without the fix.

- **`FuzzHealthResponse_Encoding` oracle asserted a false encoder contract** (`health_test.go`): the target required `json.MarshalWrite` to return nil for any status string, but encoding/json v2 legitimately rejects strings with invalid UTF-8 — so the nightly fuzzer's `"\x82"` crasher was a correct encoder refusal misreported as a crash, failing the workflow and auto-filing false-positive issues five nights running (#9–#13, all closed with root-cause comments). The oracle now asserts the contract both ways (invalid UTF-8 ⇒ error; valid UTF-8 ⇒ nil error **and** an exact round-trip, replacing the false "encoder normalizes to U+FFFD" comment), and the minimized seed is committed at `testdata/fuzz/FuzzHealthResponse_Encoding/ac6733e1726c6863`.

- **Documentation-only:** `ValidateCSRF` now documents that it mutates the caller's request in place (the `Sec-Fetch-Site` plaintext-bypass fill, the `X-Csrf-Token` header translation including the form parse for custom field names), that nosurf's own token/reason never reach the caller's request, and that "already validated" is inferred from nosurf token presence with no validation-marker context flag (re-validation re-runs the full check; a marker flag would require either a signature change or `*r` reassignment — both declined).

- **Documentation-only, per the CHANGELOG freeze policy:** the pushed, immutable `v1.1.0` tag predates the reference-link definitions for its heading (`[1.1.0]:` compare link added; `[Unreleased]` retargeted to `v1.1.0...HEAD`), so the tag's CI run failed the CHANGELOG link check. Release content itself is unaffected.

## [1.1.1] - 2026-09-11

### Documented

- **Backfilled note (docs-only tag):** v1.1.1 shipped documentation and repository-hygiene changes only — no library code changed between v1.1.0 and v1.1.1. This section was missing when the tag was cut (the release predates the changelog-section gate); it is recorded here so the version ladder is complete. Consumers may upgrade v1.1.0 → v1.2.0 directly.

## [1.1.0] - 2026-09-11

### Added

- **CSRF attestation trust model honors `X-Forwarded-Proto` from trusted proxies** (`csrf.go`): behind TLS termination the browser's `Origin: https://site` no longer reads as a scheme-contradicted forged attestation; the client-facing scheme is taken from `X-Forwarded-Proto` only when the request arrives from a configured `TrustedProxies`/`TrustedProxiesCIDR` address, and the header is ignored entirely when no proxies are configured. Four new tests pin the boundary (trusted proxy accepts, untrusted still rejects, different host still rejects).
- **`MiddlewareStack` is safe for concurrent use**: entries publish as atomic immutable snapshots, so `Add` during `Build`/`Middleware`/`Names`/`Validate` is race-free and readers observe either the pre- or post-add state, never a torn mixture. Stress-tested (8 writers × 200 adds vs 8 readers under `-race`). `Add("")` is now rejected (`stack.name_empty`, Rejection) instead of silently defeating duplicate detection.
- **`Server.Start`/`StartTLS` double-invocation guard**: a second call returns `server.already_started` (Rejection) instead of binding an untracked orphan listener; a failed `StartTLS` (e.g. unreadable certificate files) now clears the listener so `ListenerAddr()` reports `(nil, false)`.
- **`CodeOf(err) (Code, bool)`** (`code.go`): the full machine-readable error code without importing errorfamily; `DomainOf` is now implemented in terms of it.
- **`scripts/doc-snippet-refs`** + a CI step: parses the Go fences in README.md and docs/integrations/*.md and fails when a snippet references an exported symbol that no longer exists (the `Recovery(nil)` incident class). Verified against the v1.1.0 removals.
- **`benchstat` pinned in the flake** (`nix run .#benchstat`, package `.#benchstat`): statistical comparison replaces best-of-five eyeballing.
- **`server-timing-standalone` flake check**: proves the sub-module builds and vets with `GOWORK=off`, `GOPROXY=off`, `CGO_ENABLED=0` — its zero-dependency claim is now enforced, not asserted.
- **Full-code review report**: `docs/reviews/2026-09-11_08-59_full-code-review.html` (4 passes over the v1.0.x scope; 12 findings fixed, 9 recorded with reasons).
- **Repo-local quality-tool configs**: `.markdownlint.json` + `.markdownlintignore` (markdownlint findings 13,374 → 0; every disabled rule's findings were located and judged individually — frozen archived logs, CHANGELOG section repetition, Makefile tabs, long-line style) and `.buildflow.yml` (`skip_steps: [go-auto-upgrade]` — its suggestions require `samber/lo`, which the depguard allowlist bans).
- **AGENTS.md "BuildFlow Pipeline" section**: invocation quirks (`--build-mode dev`, single `-s` per run), the stale-global-binary trap, the result-cache purge pattern, and the 2026-09-11 vendor-parser incident.

### Changed

- **The 95% coverage gate excludes the whole `scripts/` tree** (was: only `scripts/coverage-threshold`): the new `scripts/doc-snippet-refs` tool is intentionally untested (its verification is the CI drift check itself) and would have dragged the gate to 93.1%; `scripts/coverage-threshold` now tests itself (94.6%) but stays out of the library measurement per the "library packages only" design. Gate verified green on this tree: 97.3% (httputil 97.0% / httpspec 98.6%). Fixed in both `scripts/prerelease-check.sh` and the CI workflow.
- **`flake.nix`**: removed `apps.test-race` — a byte-identical duplicate of `apps.test` (both ran `go test ./... -race -count=1` with `GOWORK=off`).
- **CSRF attestation host comparison is case-insensitive** (`strings.EqualFold`): DNS hosts are case-insensitive, so `Origin: http://EXAMPLE.COM` against `Host: example.com` is the same origin, not a forged attestation. The fuzz target's oracle was updated; the fuzzer located the stale oracle itself before the corpus pinned the new contract.
- **Fuzz oracle hardening** (review-driven): `FuzzCSRFMiddleware_TokenValidation` now rejects every bogus token+cookie pair on unsafe methods (including the mismatched double-submit class) and asserts the `csrf_invalid` body; `FuzzCompressWriterState` gained a bounded decode-and-compare round-trip invariant and stopped coercing unknown `Accept-Encoding` values (raw wire strings now reach negotiation); `FuzzNegotiatorWireFormat` gained a single-token selection micro-oracle; `FuzzMaxBodySize` reference reads are bounded per the fuzz discipline and gained extreme-limit seeds.
- **`nix flake check` additionally runs the server_timing standalone build**; the CI lint job verifies the golangci config schema with the pinned binary and lints the `server_timing` sub-module (previously unlinted in CI); the CI benchmark step uploads `bench.txt` as an artifact (making the "full raw data in CI artifacts" claim true); `scripts/prerelease-check.sh` gained `--skip-flake` for CI parity.

### Removed

- **Deprecated `TokenBucketLimiter` / `RateLimit()` API** (pre-declared for the first post-v1.0 stabilization release; migration guide: [docs/migrating-to-keyed-rate-limiter.md](docs/migrating-to-keyed-rate-limiter.md)): the `RateLimiter` interface, `TokenBucketLimiter`, `NewTokenBucketLimiter`, `RateLimitConfig`, `DefaultRateLimitConfig`, the `RateLimit()` middleware, the `BenchmarkTokenBucketLimiter*` rows, their four error codes (`ratelimit.nil_limiter`, `ratelimit.rate_not_positive`, `ratelimit.burst_not_positive`, `ratelimit.status_invalid`), and the Redis integration doc built on the removed interface (`docs/integrations/redis-ratelimiter.md`; for distributed rate limiting, front `KeyedRateLimiterMiddleware` with a proxy-level limiter). `KeyedRateLimiterMiddleware` is the replacement. The `golang.org/x/time` dependency stays (the keyed limiter uses it).
- **Deprecated `httputil.ETag()` adapter** (pre-declared in ROADMAP for the same window): use `etag.New` from `github.com/larsartmann/go-etag/server` directly — the adapter was a pure passthrough. The `BenchmarkETagAdapterOverhead` harness lost its subject and was deleted; the go-etag dependency stays for the error-template superset (`RegisterErrorClassifications`) and the frozen go-etag error codes.
- **`vendor/` directory** (owner decision — was a gitignored on-disk `go work vendor` artifact, never committed): all dependencies are public, so workspace and `GOWORK=off` builds resolve from the module cache (both verified green); buildflow's `go-mod-vendor`/`go-work-vendor` steps and the `vendor-freshness` preflight now auto-skip, the "directory vendor exists but is not ignored" info finding is gone, and the vendor/modules.txt staleness incident class (2026-09-11) is structurally eliminated.

### Fixed

- **The nightly-fuzz workflow was broken for every fuzz target**: `go test -fuzz` accepts a pattern matching exactly one fuzz target, and unanchored patterns (`FuzzDecompression`, `FuzzCORS`, …) started colliding when the sweep added sibling targets (`FuzzDecompressionInvariants`, `FuzzCORSOriginEcho`), failing the run in seconds and auto-filing false-positive bug issues (#7, #8 — closed). All 25 step patterns are now anchored (`^Name$`), the stale `FuzzEvictionTTL` step was dropped with the deprecated API, and every pattern was smoke-verified to match exactly one target. Root cause of the 2026-09-11 03:04 UTC scheduled failure.
- **shellcheck findings in scripts**: `scripts/prerelease-check.sh` (SC2164 — `cd` without `|| exit 1`; SC2046 — unquoted `go list` substitution, now a `mapfile` into an array) and `scripts/update-coverage-badge.sh` (the generator emitted a `](#)` wrapper that produced markdownlint MD042 duplicate-link findings in the README badge; generator and output fixed together so the fix cannot be re-introduced by regenerating).
- **Markdown defects**: README badge links (MD042) and SECURITY.md bare email address (MD034, now an autolink).
- **Broken relative links in 35 archived status/planning docs**: the archiving move added a directory level, so `](../../ROADMAP.md)`-style links pointed one level short; all rewritten to `../../../`.
- **Link-check debt**: lychee went from 113 findings to 0 errors (301 links, 300 OK; run with `--exclude-path vendor`).

## [1.0.1] - 2026-09-11

### Added

- **Dependabot** (`.github/dependabot.yml`): weekly Go-module and GitHub-Actions update PRs, grouped per ecosystem.

### Changed

- **go-etag upgraded to v0.3.0 then v0.3.1**: keeps the ETag middleware pin current with go-etag's server/client split release. The server API httputil uses is unchanged; the breaking change (`client.PreserveOn304`) does not apply here.
- **Panic-free API guarantee finalized** (`compose.go`, `id_generator.go`, `nonce.go`): `MiddlewareFunc.Then(nil)` now wires a fallback handler that serves 500 with a self-describing body instead of panicking, and the dead `crypto/rand.Read` failure guards in the ID generator and nonce generator were deleted (`rand.Read` is documented never to return an error). `httpspec.ExpectJSON` validates bodies through `encoding/json/jsontext`. **Note:** the pushed, immutable `v1.0.0` tag predates these commits — the frozen `[1.0.0]` section already describes this contract, so the code delta ships here in v1.0.1.

### Fixed

- **Documentation-only, per the CHANGELOG freeze policy:** the frozen `[1.0.0]` section shipped with (a) a ten-bullet block of the Changed list duplicated verbatim (the first occurrence is canonical) and (b) a broken code span in the health-endpoint bullet (an embedded literal newline). The frozen section is left untouched; this entry is the correction of record.

## [1.0.0] - 2026-09-10

### Added

- **`Server.ListenerAddr()`** (`server.go`): the resolved-port API. `Start`/`StartTLS` now `net.Listen` first — bind failures (address already in use) surface immediately on the error channel — and the `Server` tracks its listener, so `ListenerAddr() (net.Addr, bool)` returns the real address for ephemeral ports like `":0"` and `(nil, false)` before start / after `Shutdown`. `Addr()` keeps returning the configured string, now documented as never rewritten.
- **`Code.WrapConflict` / `Code.WrapOrchestration`** (`code.go`): the constructor + Wrap pairs now cover all six error families; the asymmetry was an oversight, not intent.
- **Nonce composition-test cluster** (`chain_test.go`): the four never-run compositions — nonce × Compression (CSP nonce survives the gzip round-trip and matches the body), nonce × CORS (headers coexist), nonce × ServerTiming (context nonce survives `WrapServerTiming`), nonce × CSRF token helpers (form field + nonce attribute from one request).
- **`FuzzMaxBodySize` + `BenchmarkMaxBodySize`**: the last middleware without a fuzz/bench pair is covered; the fuzz target pins the probed stdlib contract (read error ⟺ `len(body) > max(limit, 0)` — zero and negative limits reject every non-empty body but let the empty body through, a boundary the fuzzer itself discovered) with `http.MaxBytesError` verification.
- **`FuzzCORSOriginEcho`**: arbitrary origins × arbitrary allowlists must never reflect a third-party origin; exact-allowlist + `DenyUnmatched` configs get the stronger oracle (echo ⟺ allowlisted, silence otherwise).
- **`FuzzNegotiatorWireFormat`**: raw `Accept-Encoding` fuzzing — negotiation with identity registered always succeeds, results are registered canonical encodings with q ∈ (0, 1]; gzip multistream reliance documented in the `FuzzCompression` round-trip comment.
- **KeyedRateLimiter property tests** (`ratelimit_keyed_test.go`): seeded 2,000-op churn above `MaxKeys` with heap/map/heapRef/index/ordering invariants checked continuously, a deterministic sliding-window eviction test, and `BenchmarkKeyedRateLimiter_MaxKeysChurn` driving the true eviction path (fresh key per iteration).
- **ID-generator refill benchmarks** (`id_generator_bench_test.go`): `BenchmarkIDGeneratorRefillSwap` (alloc + crypto/rand + atomic publication, `ns/ID-amortized` metric) against the raw-syscall baseline; the ring's publication overhead is ~5 ns/ID over the ~18.6 ns/ID syscall amortization.
- **ID-generator concurrency stress test**: 8 goroutines × 20k IDs under `-race`, asserting BOTH full-ID and random-tail uniqueness — the tail assertion pins the generation-stamped claim contract.
- **Four runnable examples**: `ExampleMetrics`, `ExampleHealthHandler`, `ExampleServer` (showing `ListenerAddr`), `ExampleMiddlewareStack`. `ExampleRateLimit` is formally declined — deprecated APIs should not gain discoverable examples.
- **`RELEASE.md` + `scripts/prerelease-check.sh`**: the release process documented and its nine gates automated (clean tree, build, vet, race tests, lint, erraudit, 95% coverage via the new checker, changelog freshness, flake check) for both modules.
- **`scripts/check-commit-lint.sh` + CI `commit-lint` job**: PRs are rejected when commit subjects lack a conventional prefix.
- **`scripts/coverage-threshold`**: the CI coverage gate is now a Go program that fails loudly on malformed reports (the awk one-liner silently passed them) and measures library packages only (the dev-tooling package has no tests).
- **flake**: `nix run .#bench` runs the documented 3s×5 benchmark protocol; `dprint` joins the devShell so markdown formatting is verifiable again.
- **`docs/architecture-reference.md`**: the file-by-file export tables (root, httpspec, server_timing), the error-classification table, and the lint profile moved out of AGENTS.md (58.5 KB → 29.3 KiB, back under the docs-health budget) and refreshed for the current API.
- **`docs/integrations/compose-bundles.md`**: the Compose bundle pattern — build once, apply to many handlers, nest stacks via `MiddlewareStack.Middleware()`, ordering rules, and the `MiddlewareFunc.Then` wiring contract — linked from the README.
- **Verified upstream-issue draft** (`docs/planning/2026-09-10_go-error-family-conditional-request-classification-issue-draft.md`): classification guidance for conditional-request outcomes (304 is not an error; 412 = Conflict + `HTTPStatuser` override), all verify-before-filing gates passed against the go-error-family source.

### Changed

- **CSRF `Sec-Fetch-Site` attestation-conflict defense** (`csrf.go`): the full-code-review trust-model question was verified against the pinned nosurf v1.2.0 source — `ensureSameOrigin` short-circuits ALL Origin/Referer validation on a literal `Sec-Fetch-Site: same-origin` header. Browsers cannot forge it (forbidden header name), but any non-browser client can. Requests whose attestation is contradicted by an `Origin` header that nosurf itself would reject (cross-origin, untrusted, or unparseable) are now rejected with the new `ErrCSRFAttestationConflict` (`csrf.origin_attestation_conflict`, Rejection) before nosurf sees them; the `null` origin stays exempt. The trust boundary is documented on `CSRFMiddleware`, `SetPlaintextHTTPOrigin`, and in the README. Seven new tests (six middleware, one `ValidateCSRF`) including a probe that pins the documented nosurf short-circuit; run 5x under `-race`.
- **httpspec no-injection-header-reflection spec** (`SpecNameNoInjectionHeaderReflection`, 19 standard specs): sends eleven injection-prone request headers (forwarding metadata, Fetch Metadata, method/URL overrides) and fails when any of those header NAMES is reflected in the response. Answered the 2026-08-30 "warranted?" question with yes.
- **Config-validation hardening batch** (validate-and-log, so behavior is unchanged — misconfigs now surface as classified construction warnings): `CORSConfig.AllowedMethods` must be non-empty (`cors.methods_empty`), `DecompressionConfig.Encodings` rejects unrecognized entries (`decompression.encoding_unrecognized`) and case-insensitive duplicates (`decompression.encoding_duplicate`), `CompressionConfig.IncompressibleTypes` entries must be non-empty media-type prefixes with a slash (`compression.incompressible_prefix_invalid` — an empty prefix would mark every response incompressible), and `CSRFConfig.MaxAge` rejects negative values (`csrf.max_age_negative`). All five codes have message templates and validator tests.
- **Chain-level exact-fill regression** (`TestCompression_ExactMinSizeWrite_IsNotDuplicated`): the 2026-08-30 duplication bug is now also pinned through the full `Compression()` middleware at the default 512-byte `MinSize`, not just the `compressWriter` unit.
- **`TestChain_RecoveryErrAbortHandler_ThroughStack`**: proves the `http.ErrAbortHandler` re-panic survives the full `Chain` (Nonce + Recovery), not just a bare `Recovery` wrapper.
- **`TestCompression_ZeroLevelMeansDefaultCompression` execution-probe test**: pins that `CompressionConfig.Level == 0` produces default-level gzip (payload round-trips, compressed size well below stored-block size), making the "0 means default" doc claim falsifiable.
- **Middleware-to-middleware composition API** (`compose.go`, `stack.go`): `Compose(mws ...Middleware) Middleware` builds a reusable middleware bundle (first = outermost, matching `Chain`; empty = identity), `MiddlewareStack.Middleware()` exposes a stack as a single nestable middleware with `Build`'s ordering, and `MiddlewareFunc` (a defined type, unlike the `Middleware` alias) carries a `Then(handler)` method for value-level chaining — a nil handler wires a fallback that serves 500 with a self-describing body, so wiring mistakes are diagnosable responses and API functions never panic (the dead `crypto/rand.Read` panic guards in `id_generator.go`/`nonce.go` were deleted too: `rand.Read` is documented never to fail). Ten tests including bundle-nesting and a `Middleware()`/`Build` equivalence check, run 10x under `-race`.
- **`Server.StartTLS(certFile, keyFile)`** (`server.go`): HTTPS serving. `ServerConfig.TLSConfig` was validated but never used — `Start()` only called `ListenAndServe`. `StartTLS` wraps `ListenAndServeTLS` (TLS 1.2+ minimum enforced by validation); in-memory certificates work via `TLSConfig.GetCertificate` with empty paths. Integration-tested with a self-signed certificate.
- **httpspec `ExpectJSON` / `ExpectHTML` check builders**: validate a response is valid JSON (plus JSON Content-Type, structured-syntax suffixes supported) or HTML (incl. XHTML), with optional exact Content-Type matching.
- **httpspec `ExpectVaryContains` / `ExpectNotModifiedWithETag` builders**: pin cache-correctness (`Vary` field presence, `Vary: *` aware) and ETag conditional-request (304) contracts for opt-in composition via `WithExtraSpecs`.
- **httpspec no-duplicates spec extended**: fails when the same header is set under two casings (direct map writes bypass Go's canonicalization).
- **New fuzz targets**: `FuzzResponseRecorder` (recorder state machine), `FuzzLimitedReadCloser` (bomb-protection boundary), `FuzzDecompressionInvariants` (header removal + round-trip invariants). A nightly CI workflow runs all 23 fuzz targets for 5 minutes each (the 2026-08-30 pass added the 15 that were missing, including `FuzzCompression` — the target that caught the exact-fill duplication bug).
- **Module-boundary CI check**: `scripts/check-module-boundaries.sh` builds and vets each module with `GOWORK=off` (the consumer view) and verifies `go.work` completeness.
- **httpspec CORS origin-matching spec** (`SpecNameCORSOriginMatchesRequested`): `CORSSpecs()` grows to 5 specs (26 total with rate-limit specs). Verifies that when a response authorizes a specific (non-wildcard) origin, that origin is the one the client requested — catches handlers that stamp a hardcoded, mismatched origin onto every response. Static `*` and denials pass.
- **Compression+ETag Hijack passthrough coverage restored** (`chain_hijack_test.go`): the chain-level interface test was lost in the go-etag extraction (`cc6439e`) and the real-connection upgrade test in the websocket-test removal (`485cc82`). Restored as three tests: interface preservation through Compression+ETag, a light real-server upgrade-response test (101 + no injected `Content-Encoding`/`ETag`), and a full bidirectional byte-integrity test over the hijacked connection (stable across `-race -count=10`).
- **Negotiation property tests** (`compression_negotiator_property_test.go`): 2,000 seeded pseudo-random Accept-Encoding headers checked against an independent reference model (highest q wins, ties by server preference, q=0 never selected, unavailable encodings never selected) plus header-order invariance under shuffling.
- **`responseWrapper` direct tests** (`wrapper_test.go`): first-WriteHeader-wins, buffered-status commit semantics (`writeHeaderToUnderlying` commits exactly once), implicit-200 behavior, and Hijack/Flush delegation — previously covered only indirectly through the compress/etag writers.
- **`BenchmarkETagAdapterOverhead`**: proves the deprecated `httputil.ETag` adapter is a zero-cost passthrough over `etag.New` (identical allocs; latency within noise) with a no-middleware baseline for absolute context.
- **`BenchmarkHTTPRequestConstruction`** + [profiling note](docs/research/2026-08-30_httptest-newrequest-profiling.md): `httptest.NewRequest` costs ~760 ns / 5104 B / 9 allocs vs ~110 ns / 512 B / 3 allocs for `http.NewRequestWithContext` — the falsifiable evidence behind the noctx test-file suppression.
- **Full-code-review fuzz invariants** (`compression_bench_test.go`, `decompression_fuzz_invariants_test.go`): `FuzzCompression` now gunzips every negotiated-gzip response and compares it byte-for-byte against the handler's body; `FuzzDecompressionInvariants` wraps the fuzzer-chosen plaintext in the requested encoding and verifies the middleware output against an independent reference decoder (corruption coverage stays in `FuzzDecompression`, which feeds raw bytes). The compression invariant found the exact-fill duplication bug below within seconds of first execution.
- **`FuzzCompression` seed corpus** (`testdata/fuzz/FuzzCompression/`): the 512-byte exact-fill counterexample is kept as a permanent regression seed.
- **`TestMaxBodySize_ZeroLimitRejectsNonEmptyBody` execution-probe test**: pins the probed stdlib semantics (a `MaxBytesReader` limit of zero rejects any non-empty body) so the "0 means X" class of doc bugs stays falsifiable (2026-08-30).
- **`CSRFConfig.Validate()` is pure** (`csrf.go`): value receiver, no logging, no mutation (it previously parsed `TrustedProxiesCIDR` as a side effect and warned about `Secure=false`). CIDR parsing moved to construction (`withParsedTrustedProxies()`, where any parse failure yields an empty trust list instead of the old partial-parse state) and the warning moved to the `CSRFMiddleware` constructor; all `CSRFConfig` methods normalized to value receivers. Landed in v1.0.0 — the last cheap moment for an API-semantics cleanup.
- **ID-generator random buffer: generation-swapped immutable ring** (`id_generator.go`): published generation buffers are never written again, so reader copies are race-free (the old shared buffer had a formal copy-vs-refill data race whose worst case was a torn read of two independent crypto/rand fills); claims are monotonic and generation-stamped, so no slot is ever drawn twice and random tails stay duplication-free across refills. Hot path: one extra atomic pointer load. Decision in DECISION_LOG; stress test pins ID and tail uniqueness at 160k IDs under `-race`.
- **Compression writer pools probe resettability at construction** (`compress_pool.go`): `writerPool` wraps the `sync.Pool` with a one-time factory probe; factories whose writers lack `Reset(io.Writer)` skip the pool entirely instead of paying one wasted pooled allocation per request. Pool type-mismatch errors keep their classification and context.
- **CI toolchain pins aligned to go1.26.7** (`.github/workflows/*`): go.mod/go.work require 1.26.7 and the old `GOTOOLCHAIN: go1.26.6` pin was now OLDER than the module requirement — CI was broken for every workspace-mode run. govulncheck now scans both modules in `ci.yml` and `release.yml`; `release.yml` runs build + vet + race tests for both modules before publishing; the nightly fuzz workflow files an issue on crash (run-log link + corpus pointer) and covers the three new fuzz targets.
- **`docs/benchmarks.md` re-measured end-to-end** (3s×5 on the post-sweep code): health-handler rows now include the trailing-newline write (~600-730 ns/op, was ~200 under the stale harness), ID generation reflects the generation-swapped ring (108.8 ns/op), the keyed-limiter eviction bench drives the real capacity path (417 ns/op), and the deprecated-rate-limiter rows are labeled. `nix run .#bench` reproduces the protocol.
- **Test-helper consolidation**: `bench_batch_test.go` dissolved into per-middleware bench files (stale `b.ResetTimer` calls removed); `waitForTLS` lives in `testutil_test.go` beside `waitForServerStart`, fails fast on startup errors, and dials the resolved address; `reserveFreePort` is gone (obsolete via `ListenerAddr`); the TLS test certificate is Ed25519 instead of RSA-2048.
- **Integration docs refreshed against the current API**: samber-do, huma, prometheus verified current; brotli-zstd documents the pool-skip semantics; redis deprecation corrected to post-v1.0 removal. AGENTS.md pointers now target `docs/architecture-reference.md`.
- **`exhaustruct` migrated to `exhaustruct_v5`** (`.golangci.yml`, `server_timing/.golangci.yml`): ahead of the v2 deprecation becoming removal, on golangci-lint 2.13.2. The v5 settings keys are `enforce-patterns`/`ignore-patterns` (old `exclude` renamed), the `exhaustruct` struct-tag opt-out is gone (nolint directives renamed accordingly), and the full run stays at 0 issues with no new findings.
- **`CompressionConfig.Level = 0` has one documented meaning**: "unset → `gzip.DefaultCompression`". The constructor's remap stays, `Validate` documents why `0` passes, `DefaultWriterFactoriesForLevel` documents that its raw level parameter follows stdlib gzip semantics (`0` = `NoCompression` there), and the Level range check applies only when `WriterFactories` is empty — the only case where Level drives factory construction — so configs that set both no longer produce a spurious warning (the constructor checks the level at its use site instead).
- **`DefaultCSRFHeaderName` value canonicalized from `"X-CSRF-Token"` to `"X-Csrf-Token"`** (`csrf.go`): Go's canonical MIME header form, as enforced by the `canonicalheader` linter (which tracks constants through every `Header.Set`/`Get` use site). Functionally identical on the wire — HTTP header names are case-insensitive and all reads/writes go through canonicalizing methods; verified against nosurf v1.2.0, which compares via `Header.Get`. Consumers doing exact-string matching against the old spelling should switch to the constant or the canonical value.
- **`CSRFConfig.Validate()` is pure** (`csrf.go`): value receiver, no logging, no mutation (it previously parsed `TrustedProxiesCIDR` as a side effect and warned about `Secure=false`). CIDR parsing moved to construction (`withParsedTrustedProxies()`, where any parse failure yields an empty trust list instead of the old partial-parse state) and the warning moved to the `CSRFMiddleware` constructor; all `CSRFConfig` methods normalized to value receivers. Landed in v1.0.0 — the last cheap moment for an API-semantics cleanup.
- **ID-generator random buffer: generation-swapped immutable ring** (`id_generator.go`): published generation buffers are never written again, so reader copies are race-free (the old shared buffer had a formal copy-vs-refill data race whose worst case was a torn read of two independent crypto/rand fills); claims are monotonic and generation-stamped, so no slot is ever drawn twice and random tails stay duplication-free across refills. Hot path: one extra atomic pointer load. Decision in DECISION_LOG; stress test pins ID and tail uniqueness at 160k IDs under `-race`.
- **Compression writer pools probe resettability at construction** (`compress_pool.go`): `writerPool` wraps the `sync.Pool` with a one-time factory probe; factories whose writers lack `Reset(io.Writer)` skip the pool entirely instead of paying one wasted pooled allocation per request. Pool type-mismatch errors keep their classification and context.
- **CI toolchain pins aligned to go1.26.7** (`.github/workflows/*`): go.mod/go.work require 1.26.7 and the old `GOTOOLCHAIN: go1.26.6` pin was now OLDER than the module requirement — CI was broken for every workspace-mode run. govulncheck now scans both modules in `ci.yml` and `release.yml`; `release.yml` runs build + vet + race tests for both modules before publishing; the nightly fuzz workflow files an issue on crash (run-log link + corpus pointer) and covers the three new fuzz targets.
- **`docs/benchmarks.md` re-measured end-to-end** (3s×5 on the post-sweep code): health-handler rows now include the trailing-newline write (~600-730 ns/op, was ~200 under the stale harness), ID generation reflects the generation-swapped ring (108.8 ns/op), the keyed-limiter eviction bench drives the real capacity path (417 ns/op), and the deprecated-rate-limiter rows are labeled. `nix run .#bench` reproduces the protocol.
- **Test-helper consolidation**: `bench_batch_test.go` dissolved into per-middleware bench files (stale `b.ResetTimer` calls removed); `waitForTLS` lives in `testutil_test.go` beside `waitForServerStart`, fails fast on startup errors, and dials the resolved address; `reserveFreePort` is gone (obsolete via `ListenerAddr`); the TLS test certificate is Ed25519 instead of RSA-2048.
- **Integration docs refreshed against the current API**: samber-do, huma, prometheus verified current; brotli-zstd documents the pool-skip semantics; redis deprecation corrected to post-v1.0 removal. AGENTS.md pointers now target `docs/architecture-reference.md`.
- **`exhaustruct` migrated to `exhaustruct_v5`** (`.golangci.yml`, `server_timing/.golangci.yml`): ahead of the v2 deprecation becoming removal, on golangci-lint 2.13.2. The v5 settings keys are `enforce-patterns`/`ignore-patterns` (old `exclude` renamed), the `exhaustruct` struct-tag opt-out is gone (nolint directives renamed accordingly), and the full run stays at 0 issues with no new findings.
- **`CompressionConfig.Level = 0` has one documented meaning**: "unset → `gzip.DefaultCompression`". The constructor's remap stays, `Validate` documents why `0` passes, `DefaultWriterFactoriesForLevel` documents that its raw level parameter follows stdlib gzip semantics (`0` = `NoCompression` there), and the Level range check applies only when `WriterFactories` is empty — the only case where Level drives factory construction — so configs that set both no longer produce a spurious warning (the constructor checks the level at its use site instead).
- **`DefaultCSRFHeaderName` value canonicalized from `"X-CSRF-Token"` to `"X-Csrf-Token"`** (`csrf.go`): Go's canonical MIME header form, as enforced by the `canonicalheader` linter (which tracks constants through every `Header.Set`/`Get` use site). Functionally identical on the wire — HTTP header names are case-insensitive and all reads/writes go through canonicalizing methods; verified against nosurf v1.2.0, which compares via `Header.Get`. Consumers doing exact-string matching against the old spelling should switch to the constant or the canonical value.
- **`compressWriter.Close` is idempotent** (`compress_writer.go`): a second `Close` used to dereference the nilled writer (nil-interface panic) because `compressing` stayed true; both success and error paths now reset the state. Regression tests cover both paths.
- **Unknown custom encodings sort truly alphabetically** (`compression_negotiator.go`): the tie-break key for encodings outside the built-in preference list was a base-256 byte accumulation that overflowed `int` for names of nine or more bytes, making the documented deterministic order undefined for long names; unknown encodings now get a lexicographic rank (stable, overflow-free). Affects only tie-break order among custom encodings.
- **`KeyedRateLimiterConfig.MaxKeys` doc states the refresh semantics** (`ratelimit_keyed.go`): the access stamp is refreshed on the slow path only, so eviction victim choice is approximate within one TTL window (behavior unchanged; contract now documented).
- **Decompression benchmarks modernized to `b.Run` groups** (`BenchmarkDecompression/gzip|deflate|passthrough`, replacing three top-level benchmarks — 08-52:f49).
- **`RunSerial` state-sharing decided**: specs stay self-contained by design; the reasoning is recorded in [docs/planning/archived/2026-08-30_runserial-state-sharing-design-note.md](docs/planning/archived/2026-08-30_runserial-state-sharing-design-note.md) (07-45:f47).
- **Test naming/assertion convention codified** in AGENTS.md (name = claim, `Test<Component>_<Behavior>[_Condition]`, mutation-checked preservation tests) — the rule born from the misleading `HijackPassthrough` test name (06-12:f.6).
- **Integration-docs audit result** (`docs/integrations/redis-ratelimiter.md`): the Redis example teaches the deprecated `RateLimiter`/`RateLimit()` API; the doc now carries an explicit deprecation notice with the migration-guide pointer and states that `KeyedRateLimiter` has no pluggable backend yet. All other integration docs' import paths verified current (`06-44:f16`).
- **`Decompression` pass-through default case documented** (`decompression.go`): the switch's `default:` is the documented contract for configured-but-unsupported custom encodings, not dead code.
- **D2 diagrams pinned to the flake's d2 (elk layout)**: `d2` added to the devShell; architecture SVG regeneration documented in `docs/RELEASE.md`.

### Fixed

- **`TestNonce_UniquePerRequest` only compared every nonce against the first** (`nonce_test.go`, found by the T13 line-by-line review): a nonce repeating at index 3 and 5 (both differing from index 0) would have passed. The check is now pairwise via a set. Same review fixed `TestSecurityHeaders_CustomHeadersEmptyMap`, which asserted against stale header names (`X-Custom` instead of the configured `X-Custom-Header`).
- **httpspec `varyContainsToken` renamed to `varyContainsOrigin`** (`httpspec/cors_ratelimit_specs.go`): the `token` parameter received `"Origin"` at every call site (an `unparam` finding present at the 2026-09 lint-config rework), so the helper now encodes its real contract in its name and signature.
- **`Logging` middleware dropped the request ID** (`logging.go`, fixes #2): the middleware logged method/path/status/duration/client_ip but not the ID that `RequestID` stores in the request context, so log lines could only be correlated with `X-Request-Id` response headers by hand. The log now carries `request_id` (omitted entirely, never empty, when no ID is in context) and is emitted through `context.WithoutCancel` so canceled request contexts — `Timeout` deadlines, client disconnects — can never make cancellation-aware slog handlers drop the very logs you need. Regression: `TestLogging_IncludesRequestIDMatchingResponseHeader`, `TestLogging_OmitsRequestIDWhenAbsent`, `TestLogging_EmitsWhenRequestContextCanceled`.
- **httpspec `SpecNameNoDuplicateHeaders` false-positived on legal multi-line headers** (`httpspec/specs.go`, fixes #3): the check failed on ANY header with multiple values, but `Vary`-style list-syntax fields are combinable into one comma-joined line (RFC 9110 §5.2), multiple `Www-Authenticate`/`Proxy-Authenticate` challenges are explicitly blessed as separate lines (§11.6.1), and `Set-Cookie` can never be combined (§5.6.1) — the exact `Vary: Cookie` + `Vary: Accept-Encoding` shape CSRF-cookie plus compression middleware produce together forced consumers to skip the whole spec. Exactly those six list-valued headers are now exempt; single-valued duplicates and mixed-casing writes still fail. Regression: `TestNoDuplicateHeadersPassesForListValuedHeaders`.
- **CI never set `GOEXPERIMENT=jsonv2`** (`.github/workflows/ci.yml`): the root package has imported `encoding/json/v2` since the 2026-08-16 migration, so every CI run since failed at `go build` with "build constraints exclude all Go files" — masking all downstream gates. The experiment flag is now set for both jobs.
- **Compression duplicated response bytes when a Write exactly filled the buffer** (`compress_writer.go` `writeBuffered`, critical, found by `FuzzCompression` 2026-08-30): when a single `Write` brought the buffer to exactly `minSize` bytes (or a chunk boundary did), the payload stayed in the write argument after being copied into the buffer, so the flush/stream step wrote the same bytes twice — every response whose chunking exactly hit the threshold was corrupted (body present twice once gunzipped). The consumed branch now clears the buffer argument. Regression: `TestCompressWriter_ExactMinSizeWrite_IsNotDuplicated` + fuzz seed.
- **`Recovery` swallowed `http.ErrAbortHandler`** (`recovery.go`): the stdlib sentinel for silent mid-stream aborts was caught, logged as a panic with a full stack trace, and a doomed 500 was written to the aborted connection. The middleware now re-panics the sentinel unchanged so `net/http`'s own silent handling applies. Regression: `TestRecovery_RepanicsErrAbortHandler`.
- **Two error-message templates claimed `0` disables a limit when it does not** (`errors.go`): `maxbodysize.max_bytes_negative`'s fix text said "zero (unlimited)" — a zero limit actually rejects any non-empty body (probed against `net/http`); `decompression.max_size_negative`'s fix text said "zero (no limit)" — zero selects the 16 MiB default. Both templates now state the real semantics, matching the README/source corrections from the 2026-08-30 bomb-protection study.
- **`Decompression` benchmark harness measured the wrong path** (`decompression_bench_test.go`, `docs/benchmarks.md`): the middleware deletes `Content-Encoding` from the request it serves, so benchmarks that reused one request decompressed exactly once and then measured millions of passthrough no-ops (the old table's impossible "160 allocs at 137 ns" rows). The harness now restores the header per iteration; real numbers: gzip 16 KiB ≈ 7.3 µs/op (2.3 GB/s), passthrough ≈ 106 ns/op.
- **README/source claimed `MaxDecompressionSize: 0` disables bomb protection** — the constructor maps `0` to the 16 MiB default (verified by execution: a 20 MiB body trips the limit). README (2 sites) and the field comment now document the real semantics: `0` selects the default; there is no "unlimited" option.
- **Two undocumented error discards** now carry their "honest silence" justification: the `validateConfig` slog `Handle` drop (`recorder.go`) and the compressing-branch `Flush` drop (`compress_writer.go`) — both found in the 06-50:f39 sweep; every other discard site was already documented.
- **Health endpoints emit the documented trailing newline again**: the 2026-08-16 `encoding/json/v2` migration silently replaced `json.Encoder.Encode` (appends `
`) with `json.MarshalWrite` (does not), shrinking probe bodies from 16 to 15 bytes and leaving six tests failing. All health endpoints (`/health`, `/health/live`, `/health/ready`) now write the payload plus an explicit newline through one `writeHealthBody` helper; the exact-bytes test passes again.


## [0.12.0] - 2026-08-16

### Added

- **Typed hierarchical error model** (`code.go`): new `Code` and `Domain` types. Every error code is hierarchical (`domain.specific_failure`, e.g. `cors.max_age_negative`); `Code.Domain()` extracts the component prefix, and the new `DomainOf(err)` / `InDomain(err, domain)` helpers query errors by failing component via `errors.AsType[errorfamily.Coded]` (Go 1.26). `Code` constructor methods (`Code.Rejection(msg)`, `Code.WrapTransient(cause, msg)`, ...) build `*errorfamily.Error` values directly.
- **All config validators return classified errors**: `CORSConfig`, `ServerConfig`, `CompressionConfig`, `KeyedRateLimiterConfig`, `RateLimitConfig`, `MaxBodySizeConfig`, `RequestIDConfig`, `SecurityHeadersConfig`, `DecompressionConfig`, `MetricsConfig`, `NonceConfig`, `CSRFConfig`, and `MiddlewareStack` validation failures now carry machine-readable codes, the `Rejection` family, and the offending field value in structured context. Existing `errors.Is` matching keeps working (sentinels match by code+family).
- **Runtime error classification completed**: decompression-bomb protection (`decompression.size_exceeded`, Rejection), corrupt compressed bodies (`decompression.read_failed`, Corruption, cause preserved), decompressor close (`decompression.close_failed`, Transient), server shutdown (`server.shutdown_failed`, Infrastructure, cause preserved), compression writer-pool contract violations (`compression.pool_type_unexpected`, Infrastructure), and Accept-Encoding q-value parse errors (`compression.qvalue_*`, Rejection).
- **Message templates for every error code**: `RegisterErrorClassifications()` now registers user-facing `what/why/fix/escape` templates (with `{key}` context placeholders) for all httputil, CSRF, and go-etag codes. A completeness test (`errors_templates_test.go`) fails when a code is added without a template.
- **Structured validation logging**: `validateConfig` (used by every middleware constructor) now logs `code`, `family`, and `domain` as structured slog fields when the error is classified, so log pipelines can route misconfigurations without parsing messages.
- **README section "Handling errors from httputil"** documenting domain-based matching, code extraction, and retry decisions for consumers.

### Changed

- **`Middleware` is now a type alias** (`recorder.go`, `server_timing/middleware.go`, `go-etag/middleware.go`): changed from `type Middleware func(http.Handler) http.Handler` (named type) to `type Middleware = func(http.Handler) http.Handler` (type alias). This eliminates all conversion friction at composition boundaries — `servertiming.Middleware`, `etag.Middleware`, and any external middleware (e.g., otelhttp) now compose directly with `Chain` and `MiddlewareStack` without explicit `Middleware()` conversions.
- **Post-header-commit body writes centralized** in `writeCommittedBody` (`recorder.go`): Recovery, CSRF, and rate-limit error responses share one documented "honest silence" helper instead of scattered `_, _ = w.Write(...)` sites.
- **erraudit alignment**: the correct invocation is `erraudit lint ./... --type-aware --enforce-go-error-family` (never `--enforce-samber-oops`); the project gates on zero `legacy_as` and zero `stdlib_constructor` findings.
- **go-etag re-platformed to v0.2.0** (`go.mod`): the temporary local replace is gone; the module now requires the released `go-etag v0.2.0`, whose middleware lives in the `go-etag/server` package. Migration is a pure import swap — the package name stays `etag`.
- **`server_timing` sub-module tagged again**: first sub-tag since v0.10.0; the root module now requires the tagged `server_timing v0.12.0`. The previous dev-state require pointed at an untagged `v0.11.0`, which was harmless in-repo behind the local replace (consumers ignore dependency replaces) and is now superseded.

### Deprecated

- **`httputil.ETag()`** (`etag.go`): deprecated in favor of `etag.New()` from the `go-etag` module. Now that `Middleware` is a type alias, `etag.New()` composes directly with `Chain` and `MiddlewareStack` — the adapter adds no behavior. Error classification guidance moved to `RegisterErrorClassifications()` doc comment.

## [0.11.0] - 2026-08-09

### Added

- **Validate-at-construction for all middleware** (`recorder.go`, 10 constructor files): all middleware constructors now call `cfg.Validate()` at startup via a shared `validateConfig(name, err)` helper in `recorder.go`, logging invalid configurations via `slog.Error`. Previously only `CSRFMiddleware` and `Nonce` validated at construction; `Compression`, `CORS`, `SecurityHeaders`, `Decompression`, `MaxBodySize`, `RequestID`, `RateLimit`, and `KeyedRateLimiterMiddleware` now do too. The validate-and-log pattern (not validate-and-abort) ensures invalid configs produce a warning but still construct a working middleware with fallback defaults.
- **`Nonce()` calls `Validate()` at construction** (`nonce.go`): matches the CSRF pattern — invalid `NonceConfig` (e.g., `Size: 8`) now logs `slog.Error` instead of silently using a too-small nonce. `Validate()` updated to accept `Size == 0` as valid (use default).
- **Nonce hardening tests** (`nonce_test.go`): 8 new tests covering `Size == 0` validation, minimum-size middleware path, wrong-ordering CSP loss documentation, context isolation across requests, empty CSPBuilder return, large (1024-byte) size, and Recovery composition (CSP present on panic-recovery 500s).
- **`BenchmarkNonceAttr`** (`nonce_test.go`): isolated benchmark for the `NonceAttr` template helper.
- **`TestNonce_InvalidConfigLogsAndFallsBack`** (`nonce_test.go`): covers the `Nonce()` Validate-error branch, bringing `Nonce()` to 100% coverage.
- **Invalid-config tests for all middleware constructors** (`cors_test.go`, `security_test.go`, `compression_test.go`, `decompression_test.go`, `maxbodysize_test.go`, `requestid_test.go`, `ratelimit_test.go`, `ratelimit_keyed_test.go`): 8 new `*_InvalidConfigLogsAndContinues` tests verify the validate-and-log pattern works end-to-end for every constructor — each constructs with an intentionally invalid config, confirms the middleware still serves requests without panicking, and that the handler chain is intact.
- **`FuzzNonce` moved to `nonce_fuzz_test.go`**: matches the `*_fuzz_test.go` file naming convention.
- **Caching warning** (`README.md`, `nonce.go` doc comment): documents that responses with per-request nonces must set `Cache-Control: no-store`.
- **`ProductionCSPWithNonce` code example** (`README.md`): shows how to use the stricter CSP builder.

### Changed

- **`Nonce()` falls back to default size for invalid Size** (`nonce.go`): when `Size < minNonceSize` (including non-zero values below 16), the constructor now uses `defaultNonceSize` instead of the invalid value. Previously, only `Size <= 0` triggered the fallback; a non-zero but too-small value like `Size: 8` would log a warning but still generate an insecure nonce.
- **CSRF and Nonce validation refactored to shared `validateConfig` helper** (`recorder.go`): the inline `cfg.Validate()` + `slog.Error` pattern in `CSRFMiddleware` and `Nonce` now uses the same `validateConfig(name, err)` helper as all other constructors, eliminating duplication.
- **Stale `Validate()` doc comments updated** (`maxbodysize.go`, `ratelimit_keyed.go`): both said "call Validate before constructing the middleware" but constructors now validate automatically at construction time. Reworded to describe the actual behavior.

### Fixed

- **`nonce.go` doc comment referenced non-existent `stack.Use()` API** — replaced with `stack.Add(MiddlewareNonce, ...)`. Also mentions `NonceAttr` and `ProductionCSPWithNonce`.
- **Badge script bracket accumulation** (`scripts/update-coverage-badge.sh`): the sed pattern matched only the inner image `![Coverage](...)` but `new_badge` included the outer markdown link wrapper, causing `[...](#)` layers to accumulate on every run (`[[[![Coverage](...)](#)](#)]`). Replaced with awk whole-line replacement.

## [0.10.0] - 2026-08-08

### Added

- **CSP nonce middleware** (`nonce.go`, `nonce_test.go`): per-request Content Security Policy nonce generation and propagation. `Nonce(NonceConfig)` generates a cryptographically random nonce (20 bytes / 160 bits default, minimum 16 bytes / 128 bits per CSP Level 3) via `crypto/rand` + `base64.RawURLEncoding`, stores it in request context, and optionally sets the `Content-Security-Policy` response header. `NonceFromContext` / `NonceFromRequest` retrieve the raw nonce for template use. `NonceAttr` returns a ready-to-use `nonce="..."` HTML attribute for `<script>` / `<style>` tags. Two CSP builder functions: `RecommendedCSPWithNonce` (script-src + style-src with nonce) and `ProductionCSPWithNonce` (adds `object-src 'none'`, `base-uri 'self'`, `frame-ancestors 'none'`). Injectable `CSPBuilder` field allows custom policies; nil disables the CSP header entirely (context-only mode). `NonceConfig.Validate()` enforces the 128-bit minimum. `MiddlewareNonce = "nonce"` constant added to `stack.go`. Integrated into `buildFullStack` (now 18 middlewares). Includes 23 tests + `ExampleNonce` + `FuzzNonce` (CRLF injection resistance) + `BenchmarkNonce` + `BenchmarkGenerateNonce`.
- **`MiddlewareDecompression` constant** (`stack.go`): Decompression was the only middleware missing a `Middleware*` stack name constant. All built-in middlewares now have named constants for `MiddlewareStack.Add()`.
- **`BenchmarkCompressionNegotiator`** (`compression_negotiator_bench_test.go`): dedicated benchmark for `Accept-Encoding` negotiation covering four header shapes (single-token fast path, multi-encoding browser header, pure q-value parsing, empty header). 0 allocations across all paths. Consolidates and supersedes the prior `BenchmarkNegotiateEncoding`.
- **`ExampleMaxBodySize`** (`example_test.go`): testable example with `// Output:` directive demonstrating 413 rejection on oversized body. `MaxBodySize` was the only middleware without an `Example*` function.
- **Coverage badge validated via `update-coverage-badge.sh`** (`README.md`): badge now reads 97.5% (aggregate of httputil 97.0% + httpspec 99.3%), validated by the project's own automation script rather than manual edit.
- **ETag positioning guidance** (`README.md`): middleware ordering section now documents that ETag must be placed inside (after) Compression so it hashes the uncompressed body. Placing ETag before Compression would compute different ETags for different wire encodings of the same resource.
- **ETag integrated into full-stack composition test** (`stack_integration_test.go`): `buildFullStack` now includes `MiddlewareETag` after `MiddlewareCompression`. Comment updated from "16 middlewares" to "17 middlewares".
- **`MaxBodySizeConfig` in v1-stability** (`docs/v1-stability.md`): `MaxBodySizeConfig`, `DefaultMaxBodySizeConfig`, and `MaxBodySizeMiddleware` added to the stability tables (were missing since v0.9.0). ETag error codes (`etag.ErrCodeETagWriteFailed`, `etag.ErrCodeInvalidConfig`, `etag.ErrCodeHashWriteFailed`) added to the Error Classification section. `Middleware*` constants count corrected from 12 to 13.
- **ETag adapter over `go-etag`** (`etag.go`, `etag_test.go`): thin adapter wrapping `github.com/larsartmann/go-etag` v0.1.0 so consumers can use `httputil.ETag(cfg etag.ETagConfig) Middleware` without a separate import for middleware composition. `MiddlewareETag = "etag"` constant added to `stack.go`. ETag error templates (`etag.ErrCodeETagWriteFailed`, `etag.ErrCodeInvalidConfig`, `etag.ErrCodeHashWriteFailed`) registered via `RegisterErrorClassifications()`. 7 adapter integration tests + `ExampleETag` runnable example. RFC 7232 compliance tests live in the go-etag module's own test suite.
- **`ServerConfig.TLSConfig` support** (`server.go`): `TLSConfig *tls.Config` field wired through `NewServer()`. `Validate()` enforces `MinVersion >= TLS 1.2` per RFC 8996; zero `MinVersion` is allowed (Go defaults to TLS 1.2 since Go 1.18). 7 new tests covering TLS 1.0/1.1 rejection, TLS 1.2/1.3 acceptance, zero-MinVersion acceptance, and wiring.
- **`KeyedRateLimiterConfig.TTL` validation** (`ratelimit_keyed.go`): rejects negative TTL values (was silently coerced to default).
- **`RateLimitConfig.Status` validation** (`ratelimit.go`): rejects HTTP status codes outside 100-599 (except 0 = default 429).
- **Decompression benchmarks** (`decompression_bench_test.go`): gzip, deflate, and passthrough throughput with `b.ReportAllocs()` and `b.SetBytes()`.
- **`FuzzDecompression`** (`decompression_fuzz_test.go`): 11 seed corpus entries covering valid gzip/deflate, truncated headers, garbage bytes, empty body, identity, and unsupported encodings. Verifies status is always 200 or 400.
- **Decompression bomb-protection tests** (`decompression_test.go`): `limitedReadCloser.Close()` delegation (was 0%), `limitedReadCloser.Read()` bomb-limit-exceeded path (was 58.3%), and full integration test verifying `errDecompressionSizeExceeded` on over-limit decompressed body.
- **`ExampleDecompression`** (`example_test.go`): testable example with `// Output:` directive.
- **govulncheck in devShell** (`flake.nix`): `nix run .#vulncheck` app prevents the release-gate skip that occurred in v0.9.1.
- **Decompression documentation** (`README.md`, `docs/v1-stability.md`, `docs/DOMAIN_LANGUAGE.md`): README feature section, API table entries, config reference, and middleware ordering guidance. `v1-stability.md` classifies `DecompressionConfig` and `DefaultDecompressionConfig`. `DOMAIN_LANGUAGE.md` gains Decompression bounded context, entity, value objects, commands, events, and rules.

### Changed

- **Server-Timing extracted into `server_timing` sub-module** (`server_timing/`): W3C Server-Timing instrumentation moved to `github.com/larsartmann/httputil/server_timing` (package `servertiming`). Stdlib-only, zero external deps. Root module references it via `replace` directive + `go.work`.
- **Hijack error context** (`wrapper.go`): both `Hijack` error branches now attach `writer_type` via `WithContextf` for better diagnostics.
- **Coverage now 97.0%** (`httputil`) / **99.3%** (`httpspec`), measured 2026-08-07 with race detection enabled (was 96.9% at v0.9.1).

### Fixed

- **depguard `$module` workaround replaced with explicit module paths** (`.golangci.yml`): the global `_test.go` exclusion for depguard (which allowed any third-party import in test files) is replaced with explicit `github.com/larsartmann/httputil` and `/**` entries. Restores the dependency boundary for all files while permitting same-module cross-package imports.

### Removed

- **`assertBodyEmpty` dead code** (`testutil_test.go`): unused test helper flagged by gopls `unusedfunc`. Was used by old in-package ETag tests, now extracted to go-etag.
- **`BenchmarkNegotiateEncoding` redundant benchmark** (`compression_negotiator_test.go`): superseded by `BenchmarkCompressionNegotiator` which covers the same `negotiateEncoding` method with more header shapes and modern `b.Loop()` iteration.
- **ETag middleware extracted to `go-etag` module**: in-package `etag.go`, `etag_test.go`, `etag_compress_fuzz_test.go`, and `httpspec/etag_integration_test.go` removed. ETag generation + RFC 7232 conditional-request logic now lives in `github.com/larsartmann/go-etag`. The `httputil.ETag()` adapter wraps it so consumers compose it like any other httputil middleware.

## [0.9.1] - 2026-08-06

### Fixed

- **ETag `If-None-Match` now uses RFC 7232 weak comparison** (`etag.go`): the comparison previously used literal string equality (the strong comparison function), so a client sending `W/"abc"` would miss a server-generated strong ETag `"abc"` and vice versa. Per [RFC 7232 §2.3.2](https://www.rfc-editor.org/rfc/rfc7232#section-2.3.2), `If-None-Match` must use the weak comparison function, which ignores the `W/` weakness indicator. Added `stripWeakPrefix` and rewrote `etagInList` to strip both sides before comparing opaque-tags.
- **ETag list parsing now respects commas inside quoted opaque-tags** (`etag.go`): the previous `strings.Index(list, ",")` splitter broke on commas inside quoted opaque-tags (permitted by the RFC 7232 §2.3 `etagc` grammar). Replaced with `parseETagList`, a quote-state-aware splitter that only splits on commas outside quoted strings. A client sending `"a,b"` is now parsed as a single tag rather than two malformed fragments.

### Added

- **5 ETag compliance tests** (`etag_test.go`): weak-client-vs-strong-server (304), strong-client-vs-weak-server (304), weak validator in a multi-element list (304), weak no-match negative case, and `parseETagList` comma-in-quotes correctness.
- **Weak-comparison fuzz seeds** (`etag_test.go`): `FuzzETag` corpus now includes `W/"..."` inputs documenting the RFC 7232 §2.3.2 fix.
- **ETag list-comparison benchmarks** (`etag_test.go`): `BenchmarkETagInList` (single/multi/weak variants) and `BenchmarkETag_IfNoneMatch` quantifying the conditional-request path. The `parseETagList` slice allocation is 1 alloc / 16-64 B per conditional request, adding <5% to the full middleware path — acceptable, not optimized.

## [0.9.0] - 2026-08-05

### Added

- **`MaxBodySizeConfig` + `Validate()`** (`maxbodysize.go`): new config struct with `MaxBytes int64` field, `DefaultMaxBodySizeConfig()` (1 MiB default), `Validate()` (rejects negative), and `MaxBodySizeMiddleware(cfg)`. The existing `MaxBodySize(maxBytes)` convenience function is preserved for backward compatibility.
- **`ServerConfig.ShutdownTimeout`** (`server.go`): new field with `Validate()` (rejects negative) and default of 30 seconds. `Server.Shutdown(ctx)` now auto-derives a timeout context when the provided context has no deadline, preventing indefinite hangs.
- **`KeyExtractor` footgun warning** (`ratelimit_keyed.go`): type doc comment now warns that returning `""` from a custom `KeyExtractor` silently disables per-client rate limiting.
- **Health and Metrics benchmarks** (`health_metrics_bench_test.go`): 6 benchmarks for HealthHandler, LiveHandler, ReadyHandler, and MetricsMiddleware (default, with body, with custom path).
- **ETag conditional and compressWriter fuzz tests** (`etag_compress_fuzz_test.go`): `FuzzETagConditional` tests If-Match/If-None-Match handling; `FuzzCompressWriterState` tests compression with varied encodings, bodies, and content types.
- **Updated D2 architecture diagram** (`docs/architecture-understanding/2026-08-05_httputil-current.d2` + `.svg`): reflects the current 16-middleware architecture including CSRF, Server-Timing, KeyedRateLimit, and the three external dependencies.
- **Request body decompression middleware** (`decompression.go`): `Decompression(cfg)` decompresses gzip/deflate request bodies based on Content-Encoding. Includes `DecompressionConfig` with `Validate()`, configurable encoding filter, and decompression bomb protection (`MaxDecompressionSize`, default 16 MiB).

- **`SecurityHeadersConfig` enriched** (`security.go`): gained `ContentTypeOptions string`, `PermissionsPolicy string`, and `Custom map[string]string` fields. `ContentTypeOptions` takes precedence over the legacy `ContentTypeNosniff bool` when set. Added `SecurityHeaderSkip = "-"` sentinel const, `RecommendedHSTS`, and `RecommendedCSP` consts. The `SecurityHeaders()` middleware now supports the `SecurityHeaderSkip` sentinel on `FrameOptions`/`ReferrerPolicy`/`ContentTypeOptions` (omits the header), sets `Permissions-Policy`, and applies `Custom` headers. `Validate()` accepts `SecurityHeaderSkip` as a valid `FrameOptions` value. All changes are **additive and backward-compatible** — existing consumers using `ContentTypeNosniff: true` are unaffected. Enables cqrs-htmx's `security.go` to alias this type as the single source of truth.

- **`httpspec` CORS and rate-limit behavior specs** (`cors_ratelimit_specs.go`): 4 CORS specs (`SpecNameCORSAllowOrigin`, `SpecNameCORSAllowCredentials`, `SpecNameCORSVaryOrigin`, `SpecNameCORSWildcardNoCredentials`) and 3 rate-limit specs (`SpecNameRateLimitRetryAfter`, `SpecNameRateLimitHeaderOnReject`, `SpecNameRateLimitHintHeadersOnAllow`). All return `Pass()` for handlers that don't set CORS or rate-limit headers (opt-in).
- **`KeyedRateLimiterConfig.Validate()`** (`ratelimit_keyed.go`): was the only config type missing validation. Validates rate, window, and burst.
- **`SecurityHeadersConfig.Validate()`** hardened (`security.go`): replaced the prior no-op with real `FrameOptions` value validation per RFC 7034 §2.1 (rejects `ALLOW-FROM` and lowercase variants).
- **`ServerConfig.Validate()`** hardened (`server.go`): rejects empty `Addr` and `ReadHeaderTimeout > ReadTimeout`.
- **CSRF fuzz tests** (`csrf_fuzz_test.go`, 257 lines): 6 fuzz functions covering TrustedProxies CIDR parsing, TrustedOrigins parsing, `isTrustedProxy`, token validation, `remoteHostAndIP`, and origin-header validation.
- **`BenchmarkKeyedRateLimiter`** (`ratelimit_keyed_bench_test.go`): 6 variants (Allow, Reject, HighCardinality, EmptyKey, EvictionOverhead, ClientIPExtractor).
- **`BenchmarkCSRFMiddleware`** (`csrf_bench_test.go`): 6 variants (GET, POSTWithToken, POSTRejection, PostForm, ConfigValidate, TokenFromContext).
- **Full-stack integration test** (`stack_integration_test.go`): chains all 12 `Middleware*` constants + ClientIP + ServerTiming across 5 parallel subtests (GET headers, POST CSRF rejection, OPTIONS preflight, panic recovery, rate-limit headers).
- **Dynamic coverage badge** (`scripts/update-coverage-badge.sh` + CI step): computes coverage via `go tool cover -func`, picks color by threshold, rewrites the badge line in `README.md` in-place.
- **`TestMustRequestPanicsOnInvalidMethod`** (`httpspec`): closes `mustRequest` from 75% to 100%.
- **`docs/DOMAIN_LANGUAGE.md`** updated with CSRF Protection, Server-Timing, and KeyedRateLimiting bounded contexts (was stale since v0.7.x).

### Fixed

- **Data race in `httpspec` rate-limit spec test** (`cors_ratelimit_specs_test.go`): a shared `map[string]int` closure was accessed from 3 parallel subtests' goroutines. Each subtest now owns a private handler instance. Detected by `go test -race`; invisible to `go test -count=1`.
- **Data race in `stack_integration_test.go`**: a shared `atomic.Bool` across 5 parallel subtests. Each subtest now owns its own `called` flag and handler.
- **`AGENTS.md` race-detection documentation**: `go test -race` is now labeled as REQUIRED for tests with `t.Parallel()` or shared state, with an explicit warning that `go test -count=1` does NOT detect data races.

### Changed

- `server_timing_bench_test.go` migrated from `b.N` loops to `b.Loop()` (Go 1.24+ pattern), clearing 6 gopls warnings.
- `httpspec/benchmark_test.go` migrated from `b.N` to `b.Loop()` for consistency.
- Historical status reports (`docs/status/2026-07-*` through `2026-08-05`) annotated inline with per-item resolution markers.
- Living docs (`TODO_LIST.md`, `ROADMAP.md`, `FEATURES.md`, `CHANGELOG.md`, `AGENTS.md`) rebuilt for post-v0.8.0 accuracy: coverage figures corrected to 97.6% httputil / 99.3% httpspec, WORTH CONSIDERING split brains resolved, done items removed from TODO_LIST, CHANGELOG freeze policy documented.
- CI workflow hardened: added `go test -race -count=10` stress test step and coverage threshold gate (fail if < 95%).
- `README.md` Quality Gates section added with full verification command table; duplicate-bracket badge artifact fixed; coverage badge updated.
- `scripts/pre-commit.sh` added: runs `golangci-lint run` on staged Go files before commit.
- `httpspec` coverage improved from 96.0% to 99.3% by closing all 5 `cors_ratelimit_specs.go` gaps to 100%.

## [0.8.0] - 2026-07-31

### Added

- **CSRF protection** (`csrf.go`): double-submit cookie CSRF middleware backed by `justinas/nosurf` v1.2.0, with HTMX-aware helpers (`CSRFTokenHXHeaders`, `CSRFTokenHTMLMeta`, `CSRFTokenFormField`), trusted-proxy CIDR support, domain-level `TrustedOrigins`, per-handler `ValidateCSRF`, and `ConfigureNosurfHandler` for fine-grained control over the underlying nosurf handler.
- **W3C Server-Timing** (`server_timing.go`): `ServerTimingMiddleware`, `ServerTimingMiddlewareWhen`, `MeasureServerTiming`, `WrapServerTiming`, `RecordServerTiming`, `WithServerTiming`, and `ServerTimingFromContext` for response instrumentation with CRLF-injection-safe header values. Includes `delegatingWriter` for full Hijacker/Flusher/Pusher support.
- **Keyed rate limiting** (`ratelimit_keyed.go`): `KeyedRateLimiter` with O(log n) min-heap eviction, a `MaxKeys` cap, lazy `EvictionTTL` eviction, `Retry-After` headers, and a monitoring API (`ActiveKeys`). Replaces the deprecated `TokenBucketLimiter` (slated for removal at v1.0).
- `MiddlewareStack` name constants for the new middleware: `MiddlewareCSRF`, `MiddlewareServerTiming`, `MiddlewareKeyedRateLimit` (`stack.go`).
- Example functions: `ExampleCSRFMiddleware`, `ExampleServerTimingMiddleware`, `ExampleKeyedRateLimiterMiddleware` (required by `testableexamples` linter).
- `docs/migrating-to-keyed-rate-limiter.md` — deprecation migration guide with symbol mapping, before/after examples, behavioral differences table, and monitoring guidance.
- CI workflow: `scripts/check-changelog-links.sh` validates every `[version]` heading has a matching link definition and vice versa.
- CHANGELOG link reference at file bottom: `[0.8.0]`.

### Changed

- `docs/v1-stability.md` — all new types classified as Frozen/Additive. New sections: CSRF Protection (17 rows), Server-Timing (10 rows), expanded Rate Limiting (12 rows). Middleware constants count updated from 9 to 12.
- `docs/RELEASE.md` — added pre-release self-review step.
- `coverage` improved from 91.0% to 97.8% (`httputil`) / 98.3% (`httpspec`). New middleware (CSRF, Server-Timing, KeyedRateLimit) and pre-existing functions (`Server.Shutdown`, `id_generator.go`) closed to 100% or documented as defensive code paths. `httpspec.mustRequest` was at 75% at release (defensive path — `httptest.NewRequest` panics rather than returning the error branch); closed to 100% post-release (see [Unreleased]).
- `writeClassified` doc comment corrected from "single error-handling choke point" to "Write-path error-handling choke point" — documents that buffer-drain writes in `Close` and `flushPlainAndStream` call `compressWriteError` directly.
- `AGENTS.md` — error classification table expanded with CSRF error family (Rejection + Infrastructure).
- `CONTRIBUTING.md` — allowed dependencies updated to include `github.com/justinas/nosurf`.
- `README.md` — feature sections added for CSRF, Server-Timing, Rate Limiting; `CSRFConfig` and `KeyedRateLimiterConfig` field tables added; middleware ordering section updated.
- `go-error-family` upgraded from v0.9.0 to v0.10.0.
- `github.com/justinas/nosurf` v1.2.0 added as a dependency (CSRF protection).
- `nix run .#coverage` available in the devShell.
- GitHub Actions pinned to commit SHAs (supply-chain hardening): `actions/checkout`, `actions/setup-go`, `actions/upload-artifact`, `golangci/golangci-lint-action`, `softprops/action-gh-release`.

### Fixed

- `Server.Shutdown` 75% → 100% via `TestServerShutdownReturnsErrorOnContextExpiry` (uses manual `net.Listen` + blocking handler + expired context). Added `ReadHeaderTimeout` to suppress gosec G112.

### Deprecated

- `TokenBucketLimiter`, the `RateLimiter` interface, `RateLimitConfig`, `DefaultRateLimitConfig`, and `RateLimit()` middleware — superseded by `KeyedRateLimiter` and `KeyedRateLimiterMiddleware`. Will be removed at v1.0. Migration guide: `docs/migrating-to-keyed-rate-limiter.md`.

## [0.7.1] - 2026-07-29

### Fixed

- `FuzzParseUintQuery` panicked on query values containing characters invalid in URLs (e.g. spaces). Now uses `url.QueryEscape` so any string input is exercised safely.
- `FuzzHealthResponse_Encoding` (formerly `FuzzHealthHandler`) failed on invalid UTF-8 status values because the strict round-trip assertion did not account for JSON encoder normalization. Rewritten to verify no-panic and valid parseable JSON without asserting exact round-trip.

### Changed

- `FuzzHealthHandler` renamed to `FuzzHealthResponse_Encoding` and rewritten to fuzz `HealthStatus` JSON encoding instead of request paths (which the health handler ignores).
- Stale CORS test name `TestCORS_AllowlistFallsBackToWildcardForUnmatchedOriginByDefault` renamed to `TestCORS_BareLiteralFallsBackToWildcardForUnmatchedOrigin` (the "ByDefault" was misleading after the `DenyUnmatched` default flip in v0.7.0).

### Added

- Compression writer error-branch tests: all `compress_writer.go` and `compress_pool.go` functions now at 100% coverage (overall 95.2% → 97.2%).
- `TestCompression_FlushWhileCompressing`, `TestCompression_FlushNonFlushableCustomWriter`, `TestCompressWriter_PassthroughWriterRoundTrip`, and 9 more unit tests covering Flush, Close, streaming, pool, and factory error paths.
- v1-stability.md now lists all 8 `Default*` config constructors and 9 `Middleware*` name constants (previously missing).
- Integration docs (brotli-zstd, redis-ratelimiter, prometheus-metrics) fixed: undefined `mux` variables resolved, external-dependency notes added.

## [0.7.0] - 2026-07-29

### Changed

- **Breaking:** `RequestIDConfig.HeaderName` renamed to `ResponseHeader` — the field sets the outgoing response header, not a vague "header name."
- **Breaking:** `RequestIDConfig.ForwardHeader` renamed to `IncomingHeader` — the field reads an incoming request header, not forwards one.
- **Breaking:** `DefaultCORSConfig()` now sets `DenyUnmatched: true` — unmatched origins are denied by default instead of falling back to wildcard `*`. Set `DenyUnmatched: false` to preserve old behavior.
- Corresponding sentinel errors renamed: `errEmptyHeaderName` → `errEmptyResponseHeader`, `errEmptyForwardHdr` → `errEmptyIncomingHeader` (unexported, but test-visible).
- Test coverage improved from 93.9% to 95.2% total (94.4% `httputil`, 98.3% `httpspec`).
- Four historical status reports annotated with jsonv2 resolution notes (v0.6.1 fixed the build permanently).

### Added

- `docs/RELEASE.md` — release runbook with pre-release, release-time, and post-release checklists.
- `SECURITY.md` — vulnerability reporting policy, supported versions, and security posture documentation.
- Six config field tables in README: `ETagConfig`, `RateLimitConfig`, `MetricsConfig`, `SecurityHeadersConfig`, `RequestIDConfig`, `ServerConfig`.
- `docs/v1-stability.md` — v1.0 frozen API surface definition.
- `docs/research/deny-unmatched-default-evaluation.md` — CORS secure-by-default analysis.
- Extensibility examples: `docs/integrations/brotli-zstd.md`, `docs/integrations/redis-ratelimiter.md`, `docs/integrations/prometheus-metrics.md`.
- Fuzz tests: `FuzzParseUintQuery`, `FuzzCORSOriginMatching`, `FuzzEvictionTTL`, `FuzzHealthHandler`.
- Benchmark: `BenchmarkTokenBucketLimiter` and `BenchmarkTokenBucketLimiterWithEviction`.
- Example functions: `ExampleParseUintQuery`, `ExampleReadyHandlerWithProbe`.
- Test for compression custom factory without Reset support (covers `startCompression` fresh-writer path).
- Validate success-path tests for `MetricsConfig` and `RateLimitConfig`.
- CORS edge-case tests: wildcard with port, empty allowlist with DenyUnmatched.
- Health handler exact-byte test guarding JSON encoding stability.
- CONTRIBUTING.md expanded: govulncheck in quality gate, versioning policy, CHANGELOG contribution rules, nix flake app inventory, minimum Go version policy.
- README badges: coverage, govulncheck, Go version, license.
- `health.go` doc comment documenting `json.Encoder` trailing newline behavior.

## [0.6.1] - 2026-07-26

### Fixed

- **Build no longer requires `GOEXPERIMENT=jsonv2`.** `health.go` used `encoding/json/v2` and `json.MarshalWrite` (a Go 1.27 API), which broke `go build ./...` for anyone consuming the library via `go get` without the experiment flag. Reverted to `encoding/json` v1 (`json.NewEncoder`); response bytes are identical (`{"status":"up"}\n`). The `GOEXPERIMENT=jsonv2` workaround was removed from `flake.nix` (7 insertion points), `.github/workflows/ci.yml`, `README.md`, `CONTRIBUTING.md`, and `AGENTS.md`.

### Changed

- Compression writer error paths unified through a shared `compressWriteError` helper — every `ErrCodeCompressWriteFailed` now carries the negotiated `encoding` context uniformly (two buffered-write paths previously omitted it).
- `go-error-family` upgraded from v0.7.0 to v0.9.0.
- Go toolchain directive bumped from `1.26.4` to `1.26.5`.
- Nix flake inputs refreshed (nixpkgs, treefmt-nix) for reproducible builds.
- `docs/DOMAIN_LANGUAGE.md` corrected: compression descriptions updated from gzip-only to multi-encoding.
- Inline correction banners added to 3 historical HTML reports (`modularity.html`, `full-code-review.html`, `code-quality-scan.html`) — stale metric cards corrected in the first screenful.

### Added

- `.editorconfig` — enforces consistent tab indentation, trailing-whitespace trimming, UTF-8, and final-newline policy across editors and IDEs.
- `golang.org/x/time/rate` node added to both D2 architecture diagrams; both SVGs regenerated.

## [0.6.0] - 2026-07-22

### Added

- New `ParseUintQuery(r *http.Request, key string) uint` function: extracts a base-10 unsigned integer from a named query parameter. Returns 0 if missing, empty, or invalid.
- WebSocket upgrade integration test (`websocket_upgrade_test.go`): drives a real TCP connection through Compression + ETag, performs a full 101 Switching Protocols handshake, and asserts no Content-Encoding/ETag injection plus intact post-hijack byte exchange.

### Changed

- **Breaking:** `TokenBucketLimiter` now uses `golang.org/x/time/rate` internally. `NewTokenBucketLimiter(rate float64, burst int)` — the `burst` parameter changed from `float64` to `int` to match `rate.NewLimiter`. Token-refill math is now the library's responsibility; idle-bucket eviction and clock injection for tests are preserved.
- New dependency: `golang.org/x/time v0.15.0` (canonical Go extension for rate limiting). `.golangci.yml` depguard updated to allow it.
- Upgraded `go-error-family` from v0.6.1 to v0.7.0.
- `GOEXPERIMENT=jsonv2` is now required to build — `health.go` imports `encoding/json/v2` and uses `json.MarshalWrite`. Contributors must set this env var or pin Go 1.27+.
- Health handlers now write a trailing newline after the JSON response body.
- Replaced deprecated `mkShell` with `mkShellNoCC` in `flake.nix`.
- CI: replaced `govulncheck-action@v1` with a `go run` approach.

## [0.5.0] - 2026-07-06

### Added

- New `ReadyHandlerWithProbe(ready func() bool)` health handler: returns 200 `{"status":"up"}` when the probe function returns true, or 503 `{"status":"down"}` when it returns false. Enables Kubernetes to route traffic away from instances that are alive but not yet ready to serve (e.g., warming caches, waiting on dependencies).
- New `TokenBucketLimiter.EvictionTTL` field: opt-in lazy eviction of idle buckets. When non-zero, buckets not accessed within the TTL are swept on the next `Allow` call (amortized, at most one sweep per TTL interval). Zero (default) preserves the original unbounded-growth behavior.
- New `ETagConfig.HashFunc` field: pluggable hash algorithm for ETag computation. Defaults to FNV-64a (`defaultETagHash`). Provide a custom `func([]byte) uint64` for application-specific hashing.
- New `DefaultWriterFactoriesForLevel(level int)` function: returns a fresh default factory map at any compression level. `DefaultWriterFactories()` delegates to this at `gzip.DefaultCompression`.
- New `CORSConfig.DenyUnmatched` field: when true, withholds the `Access-Control-Allow-Origin` header for origins that match no `AllowedOrigins` entry (when `AllowAllOrigins` is false). Causes browsers to deny the cross-origin request, preventing the configured allowlist from being bypassed via the wildcard fallback.

### Changed

- **Breaking:** `NewTokenBucketLimiter` now returns `(*TokenBucketLimiter, error)` and validates that rate and burst are positive. Previously silently created broken limiters (rate <= 0 never refills tokens; burst <= 0 rejects every request). Acceptable at pre-1.0.
- `Compression()` now builds default factories from `cfg.Level` when `WriterFactories` is empty, instead of ignoring `Level` entirely. Previously `Level` had no effect unless custom factories were supplied.
- Upgraded `go-error-family` from v0.5.1 to v0.6.1 (module metadata correction, no API change).
- Excluded gosec G705 (XSS via taint analysis) globally in `.golangci.yml`. G705 is structurally a false positive for a response-writing library — every `ResponseWriter.Write` is intentional output.

### Removed

- **Breaking:** `CompressionConfig.QValues` field removed. It was documented and exposed but never read by the negotiator — a lying public API.

### Fixed

- **Security:** CORS allowlist bypass — when `AllowAllOrigins` is false and a request origin matched no `AllowedOrigins` entry, the middleware fell back to `Access-Control-Allow-Origin: *`, making the configured allowlist decorative. Set `DenyUnmatched: true` to suppress the header for unmatched origins.
- **Correctness:** ETag collision risk — replaced CRC32 (32-bit checksum, 50% collision probability at ~65K distinct bodies) with FNV-64a (64-bit, birthday bound ~4 billion). ETag values change from 8 to 16 hex characters, requiring one-time cache invalidation.

## [0.4.0] - 2026-07-02

### Added

- New `httputil/httpspec` subpackage: reusable behavioral HTTP spec suite with 18 standard specs that validate any `http.Handler` against common HTTP conventions. Specs cover routing (index reachability, unknown path 404s, long URL handling), method safety (HEAD, OPTIONS, TRACE, POST, CONNECT rejection), response headers (Content-Type on bodies and errors, Location on redirects, no duplicate headers, Accept header handling), and security (no leaked internals, no Server version fingerprinting, no X-Powered-By header, X-Content-Type-Options: nosniff presence). Includes helper builders (`ExpectStatus`, `ExpectNotStatus`, `ExpectHeader`, `ExpectHeaderAbsent`, `ExpectBodyContains`) for custom specs and options (`SkipSpec`, `WithExtraSpecs`, `WithIndexPath`) for configuration. `RunSerial` variant for handlers with shared mutable state.
- New `MaxBodySize(maxBytes)` middleware: limits request body size via `http.MaxBytesReader`.
- New `RateLimit(cfg)` middleware: token bucket rate limiting with pluggable `RateLimiter` interface. Includes `TokenBucketLimiter` built-in implementation with per-key buckets, configurable key extraction, and custom denial handlers.
- New `Metrics(cfg)` middleware: records per-request metrics (method, path, status, duration) via pluggable `MetricsRecorder` interface.
- New `MiddlewareStack` type: collects named middleware with duplicate prevention, ordering validation (Recovery must be outermost), and `Build()` method. Well-known name constants for all built-in middleware.
- New `DetectCapabilities(w)` function and `Capabilities` type: reports which optional `http.ResponseWriter` interfaces (Hijacker, Flusher) a writer supports.
- New `DefaultIncompressibleTypes()` function: returns the default content-type deny-list for compression, enabling users to extend rather than replace the list.
- `CompressionConfig.IncompressibleTypes` field: configurable content-type filtering for compression middleware. Nil uses defaults, empty slice compresses everything.

## [0.3.0] - 2026-06-18

### Added

- `Compression()` now negotiates encodings from `Accept-Encoding` using RFC 7231 q-values and a server priority order (brotli > zstd > gzip > deflate > identity).
- `deflate` encoding support via `DeflateWriterFactory()` and `compress/flate`.
- `WriterFactory` plugin interface and `DefaultWriterFactories()` for adding custom encodings (brotli, zstd, lz4) without core dependencies.
- Per-encoding `sync.Pool` for writer reuse (owned by the negotiator for each `Compression` instance), plus buffer pre-allocation to `max(minSize, 512)` in `compressWriter`.
- New `id_generator.go`: time-ordered 16-byte request IDs (Unix seconds + atomic counter + random tail) with amortized `crypto/rand` buffering.
- New tests: `compression_negotiator_test.go` and `id_generator_test.go`.
- New exports: `DefaultWriterFactories()`, `GzipWriterFactory()`, `DeflateWriterFactory()`.

### Changed

- `RequestID` default `GenerateID` now produces sortable, monotonic 32-character hex IDs instead of fully random 16-byte hex IDs.
- `Compression` benchmark memory profile now reports higher bytes/op due to `httptest.ResponseRecorder.Body` growth; this is a measurement artifact, not a production regression.
- `CORS()` pre-computes the joined `Access-Control-Allow-Methods/Headers/Expose-Headers` and `Max-Age` strings once at construction instead of on every request (removes 2-3 allocations/response, ~36% faster).
- `Compression` negotiator fast-paths single-token `Accept-Encoding` headers (e.g. `gzip`), skipping the q-value scanner (~7x faster for that common case).
- Documentation updated: `README.md`, `FEATURES.md`, `TODO_LIST.md`, `AGENTS.md`, and `docs/research/performance-review.html`.
- Test suite passes with >90% statement coverage; adds `FuzzCORSWildcardPattern`, compression writer error-branch tests, and a `ResponseRecorder` hijack-failure test.

### Removed

- `util.go` deleted: the unexported `itoa()` and `join()` helpers are replaced by stdlib `strconv` and `strings`. No public API change. The prior benchmark portraying `strconv.Itoa` as allocating was a dead-code-elision measurement artifact — in real usage `strconv.Itoa` is allocation-free.

- `http.Pusher` support removed: HTTP/2 Server Push was removed from Chrome in 2023 and is not part of HTTP/3. All Pusher-related code, error codes (`ErrCodePushUnsupported`, `ErrCodePushFailed`), and tests have been removed. This is a **breaking change**.

### Fixed

- `Compression` writer pool leak: pools were keyed by the address of a function parameter, which is unique per call, so a new pool entry was created on every request and writers were never reused (an unbounded memory leak that also defeated the documented pooling). Pools are now owned by the negotiator and keyed by encoding name, bounded to one pool per encoding per `Compression` instance.

## [0.1.1] - 2026-06-08

### Fixed

- `CORS()`: Eliminated data race where `allowOrigin` was a shared mutable closure variable across concurrent requests
- `Compression()`: Added nil guard in gzip writer pool — `gzip.NewWriterLevel` errors now panic at construction time instead of producing nil writers
- Removed unreachable `errPoolTypeMismatch` dead code, replaced with `panic()` for impossible states

### Changed

- Updated CHANGELOG, AGENTS.md, and status docs to reflect accurate metrics (112 tests, 91.2% coverage)

## [0.1.0] - 2026-06-08

### Added

- CORS middleware with configurable origins, methods, headers, credentials, and preflight handling
- CORS wildcard origin matching (e.g., `*.example.com`)
- `CORSConfig.Validate()`, `CompressionConfig.Validate()`, `RequestIDConfig.Validate()`, `ETagConfig.Validate()`, `SecurityHeadersConfig.Validate()` — all config types have startup validation
- `DefaultCORSConfig()` with permissive development defaults (allows all origins)
- Client IP extraction (`ClientIP`) with `X-Forwarded-For` → `X-Real-IP` → `RemoteAddr` precedence
- `WithClientIP()`, `ClientIPFromContext()`, `ClientIPMiddleware()` context helpers
- `ResponseRecorder` with `WriteHeader`, `Write`, `Flush`, `Hijack` support
- `HeaderSnapshot()` for capturing response headers
- `Chain()` for composing middleware in declaration order (first = outermost)
- Security headers middleware (`SecurityHeaders`) with sensible defaults
- Request ID middleware (`RequestID`) with propagation and generation
- `RequestIDFromContext()` context helper
- Panic recovery middleware (`Recovery`) with stack trace logging
- Request timeout middleware (`Timeout`) with context deadline enforcement
- Structured request logging middleware (`Logging`)
- Response compression middleware (`Compression`) with gzip, `sync.Pool`, content-type filtering, and bounded buffering
- `CompressionConfig.Validate()` for startup configuration validation (gzip levels, min size)
- `RequestIDConfig.Validate()` for startup validation (nil GenerateID, empty headers)
- `ETagConfig.Validate()` for startup validation (non-positive MaxBufferSize)
- `SecurityHeadersConfig.Validate()` for startup validation (all fields optional, consistent API)
- Classified errors via `go-error-family` integration for `ResponseRecorder` (`Write`, `Hijack`), `compressWriter`, and `etagWriter`
- 5 error code constants: `ErrCodeWriteFailed`, `ErrCodeHijackUnsupported`, `ErrCodeHijackFailed`, `ErrCodeCompressWriteFailed`, `ErrCodeETagWriteFailed`
- `RegisterErrorClassifications()` for stdlib HTTP error mapping
- Error message templates (`what/why/fix/wayOut`) for all classified errors
- `wrapper.go` shared `ResponseWriter` wrapper eliminating ~80 lines of duplication from compress/etag writers
- 112 tests, 11 example functions, 15 benchmarks, 5 fuzz tests
- 91.2% test coverage
- `golangci-lint` with ~70 linters, 0 issues
- GitHub Actions CI workflow (test, lint, build, vet)
- Release workflow with `govulncheck`
- Nix flake for reproducible development environment
- `CHANGELOG.md`, `FEATURES.md`, `TODO_LIST.md`, `AGENTS.md`
- `docs/DOMAIN_LANGUAGE.md` with domain glossary
- `doc.go` package-level godoc
- `CONTRIBUTING.md` and `CODE_OF_CONDUCT.md`

### Changed

- `util.go`: Fixed `itoa` MinInt overflow bug with per-digit absolute value
- `ResponseRecorder`: `Write`, `Hijack` return classified errors instead of bare `fmt.Errorf`
- `ResponseRecorder`: Fixed nil-wrapping bug where successful operations returned non-nil errors
- `CORS()`: Fixed data race where `allowOrigin` was a shared mutable closure variable across concurrent requests

---

[Unreleased]: https://github.com/larsartmann/httputil/compare/v1.9.1...HEAD
[1.9.1]: https://github.com/larsartmann/httputil/compare/v1.9.0...v1.9.1
[1.9.0]: https://github.com/larsartmann/httputil/compare/v1.8.0...v1.9.0
[endpoints/v0.1.0]: https://github.com/larsartmann/httputil/compare/v1.8.0...endpoints/v0.1.0
[1.8.0]: https://github.com/larsartmann/httputil/compare/v1.7.0...v1.8.0
[1.7.0]: https://github.com/larsartmann/httputil/compare/v1.6.0...v1.7.0
[1.6.0]: https://github.com/larsartmann/httputil/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/larsartmann/httputil/compare/v1.4.2...v1.5.0
[1.4.2]: https://github.com/larsartmann/httputil/compare/v1.4.1...v1.4.2
[1.4.0]: https://github.com/larsartmann/httputil/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/larsartmann/httputil/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/larsartmann/httputil/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/larsartmann/httputil/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/larsartmann/httputil/compare/v1.0.1...v1.1.0
[1.0.1]: https://github.com/larsartmann/httputil/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/larsartmann/httputil/compare/v0.12.0...v1.0.0
[0.12.0]: https://github.com/larsartmann/httputil/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/larsartmann/httputil/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/larsartmann/httputil/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/larsartmann/httputil/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/larsartmann/httputil/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/larsartmann/httputil/compare/v0.7.1...v0.8.0
[0.7.1]: https://github.com/larsartmann/httputil/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/larsartmann/httputil/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/larsartmann/httputil/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/larsartmann/httputil/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/larsartmann/httputil/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/larsartmann/httputil/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/larsartmann/httputil/compare/v0.2.0...v0.3.0
[0.1.1]: https://github.com/larsartmann/httputil/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/larsartmann/httputil/releases/tag/v0.1.0
