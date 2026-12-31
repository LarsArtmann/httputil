# Status Report — Issues #51 and #54 Worked to Completion (Recorder Transparency, Window Counter)

_Snapshot written 2026-12-31 18:06 CET after the session that worked `gh issue list`'s two
open issues to completion. Describes `git rev-parse --short HEAD` = `688f9f0`
(`master` == `origin/master`, pushed by the auto-commit daemon; CI on that exact head:
`CI: success`, read back from `gh run list` at report time)._

## Scope line — what this report verified, and what it did not

**Verified here (command → result):**

- `go build ./... && go vet ./...` → exit 0 at `688f9f0`.
- `golangci-lint run --timeout 20m` (local v2.16.0; CI pins 2.15.0) → exit 1 with exactly
  **two** findings, both `errchkjson` in files this session did not author:
  `health.go:83` (root) and `endpoints/render.go:34` (nested module, `golangci-lint run`
  inside `endpoints/`). The counter/recorder files are clean; the LSP panel's two warnings
  on `ratelimit_window.go` were a stale cache (cleared by an LSP restart, zero diagnostics after).
- `go test -race -count=5 ./...` (root, `httpspec`, `scripts/coverage-threshold`) → exit 0;
  `go test -race -count=1 ./...` in `server_timing/` and `endpoints/` → exit 0.
- Counter tests alone under `-race -count=20` → ok; the planted escaped-entry race is
  detected 10/10 at `count=1` by `TestKeyedWindowCounter_ConcurrentRecordAdmitsExactlyTheLimit`.
- erraudit: `--type legacy_as` (root), `--modules none --exclude scripts --type stdlib_constructor
  --enforce-go-error-family` (root), and both gates in `endpoints` + `server_timing` → all exit 0.
- `scripts/check-apidiff.sh` ×3 (`apidiff/httputil.export.zip` vs v1.7.0,
  `server_timing` vs v1.0.3, `endpoints` vs v0.1.0) → "no incompatible changes" each.
- `scripts/pre-sweep-check.sh` → exit 0 (build + vet + error-sentinel guards, three modules).
- `scripts/check-qvalue-corpus-sync.sh`, `scripts/check-changelog-links.sh`,
  `scripts/check-module-boundaries.sh` → exit 0.
- art-dupl clone baseline: A/B in a `git worktree` of the pre-#54 tree (`01ed62a`) vs the
  current tree, `-t 1` and `-t 2`, `--type-aware --suggest-generics` → **zero new clone groups**
  after extraction (the first draft had two: the constructor default-fill block and the peek prologue).
- `nix fmt` (treefmt) → 164 files processed, 0 changed.
- 28 documentation guard tests (`TestReadme_*`, `TestSkill_*`, error-code guards) → pass.
- Coverage (`go test -race -coverprofile`, go1.27.5): root **98.7%** (was 98.3% at the
  pre-session commit `64bf6b5`, measured in a worktree); `ratelimit_window.go` 100.0% on every function.
- Mutation checks (scratch copies, trashed afterwards): 8 counter mutations + the
  `responseWrapper.Push → return nil` mutant + the planted escaped-entry race — every one caught
  by at least one test after this session; before it, the Push mutant kept the **whole suite green**.
- Full gate log kept at `~/.cache/httputil-gates-54.log`.

**NOT verified here:**

- `nix flake check` and a full `buildflow --build-mode dev` run — not run this session
  (lint, vet, tests, erraudit, apidiff, pre-sweep and treefmt were run individually instead).
- The documented benchmark protocol (3s×5, `nix run .#bench`) — the four new
  `BenchmarkKeyedWindowCounter*` ran once for sanity only; `docs/benchmarks.md` / `.bench.txt` are untouched.
- `httpspec` per-function coverage — only the root package was re-measured; the `httpspec`
  rows of the FEATURES gap registry still carry 2026-10-25 figures.
- CI with the pinned golangci-lint 2.15.0 on a local run — CI itself is green on `688f9f0`,
  but the local 2.16.0 parity run (two `errchkjson` findings) was not reproduced under 2.15.0.
- `cue vet` workflow-policy checks, nightly fuzz, markdownlint/lychee lanes — not run.
- pkg.go.dev rendering of the new example — it can only be checked after a release tag.
- The bank-sync consumer against the real counter — the hand-off is a TODO row, nothing was
  compiled in that repo.

## Self-review — what I forgot, what I could have done better, what to improve

**Forgot / did wrong (all caught and fixed in-session, listed so the pattern is visible):**

1. The `lastUsed → rank` heap rename missed `evictionHeap.Less`. The tree did not compile for
   ~1.5 minutes and the daemon committed that state as `aea026c` (test tree broken, build
   fine) and later pushed it. CI never ran on that commit (runs happen on push heads only).
2. I overwrote the existing `ratelimit_keyed_bench_test.go` with `write` while creating the
   counter benchmarks. Restored byte-identical from `HEAD` within a minute (`git diff` empty).
3. The first counter draft cloned the limiter's constructor default-fill block and the peek
   prologue. I found it only because the clone baseline was re-measured near the end.
4. The clone extraction introduced a real data race (a peek returned the `*windowEntry` after
   `RUnlock`; `Remaining` then read `entry.count` outside the lock). `go test -race -count=3`
   passed **three times** before a later repeat run reported it.
5. The README counter snippet declared `decision` and never used it; I compile-checked the
   snippet in a scratch module only at the very end.
6. Two FEATURES edit batches were rejected with "modified since read"; one of them (the
   coverage paragraph) was never re-applied and I noticed only when a later edit failed on it.
7. My final chat summary said "27 unpushed commits". By report time the daemon had pushed
   (0 unpushed, CI green) — a stale claim, corrected in the scope line above.

**Could have done better:**

- Cross-file field renames through `lsp_rename`, then an immediate `go build` — a grep for the
  old field name before building would have found `Less`.
- Run the art-dupl A/B **before** the docs sweep, not after; the clone families were design
  feedback, not a gate to pass at the end.
- After any refactor that touches a lock or a helper's return shape, run the package's
  concurrency tests at `-race -count=20` (≈2 s) before moving on.
- Realign only the rows I edited. My realigner re-padded whole tables: `docs/DOMAIN_LANGUAGE.md`
  shows 248 changed lines and `README.md` 213 for a handful of content rows — blame noise.
- Never `write` a new file whose name I did not just checked for non-existence.

**Still to improve:** see (e) and (f) — the mechanical guards (clone-baseline script,
coverage-registry check, higher race repeat in pre-sweep) exist precisely so these seven do
not depend on remembering.

---

## a) FULLY DONE

| #  | Item                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Evidence                                                                                                                                                                                                                                                                   | Scope                                                                          |
| -- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| 1  | **#51 — `ResponseRecorder` transparent to `http.ResponseController`**: `Unwrap()` returns the wrapped writer; `FlushError()` reports flush errors (`http.flush_unsupported`, Infrastructure; `http.flush_failed`, Transient)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | `recorder.go`, `wrapper.go` (`flushErrorDelegate`), `errors.go`, `errors_templates_test.go`; 17 test functions added or renamed in `recorder_test.go`, `errors_test.go`, `compression_behavior_test.go`; mutation-pinned (Unwrap→nil: 5 red; swallowed flush error: 5 red) | Root package; issue's "Flush/Hijack are lost" claim corrected in the CHANGELOG |
| 2  | **#51 docs sweep** — CHANGELOG Added entry, README (hand-rolled row, Response Recording paragraph, error table, What's-new, methods table), FEATURES, v1-stability, architecture-reference, DOMAIN_LANGUAGE, streaming guide, AGENTS bullet                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | Commits `c350edc`…`01ed62a` (daemon heuristic commits; 50 since session start, 29 files, +2299/−319 in total)                                                                                                                                                              | Docs only                                                                      |
| 3  | **#54 — `KeyedWindowCounter`** (`ratelimit_window.go`, 311 lines): `Record` (saturating, window anchored at the first recorded event), `Remaining`, `Blocked`, `Reset`, `ActiveKeys`; `KeyedWindowCounterConfig{Limit, Window, MaxKeys, Now}` + `Validate()`; three Rejection codes                                                                                                                                                                                                                                                                                                                                                                                                                                                                       | 28 tests in `ratelimit_window_test.go` + 1 classified-validation test + `ExampleNewKeyedWindowCounter` (verified `// Output:`) + 4 benchmarks; 100.0% per-function coverage; 8 mutations caught; hot paths 0 allocs/op (Record ≈100 ns, Remaining ≈87 ns)                  | Root package; heap and constructor helpers shared with `ratelimit_keyed.go`    |
| 4  | Shared helpers extracted, clone baseline restored: `fillRateDefaults`, `clockOrDefault` (both constructors), `evictionHeap.rank` (last use / window expiry), `peekWindow` snapshot under the read lock                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | art-dupl A/B vs `01ed62a`: zero new groups at `-t 1` and `-t 2`                                                                                                                                                                                                            | `ratelimit_keyed.go`, `ratelimit_window.go`                                    |
| 5  | Token-bucket zero-value defaults now execution-probed (`TestNewKeyedRateLimiter_ZeroLimitDefaultsToDefaultRateLimit`, `…NonPositiveWindowDefaultsToDefaultRateWindow`) — there was no such test before                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | Both fail when the shared helper's default is removed (M7/M8)                                                                                                                                                                                                              | `ratelimit_keyed_test.go`                                                      |
| 6  | **HTTP/2 push behind `Compression` is now pinned**: `TestChain_Compression_PreservesPusher` asserts the handler sees a `*compressWriter` (it used to pass through the identity short-circuit) and `TestResponseWrapper_PushDelegatesTargetAndOptions` pins the delegation                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | `responseWrapper.Push` 0.0% → 100%; the `return nil` mutant now fails two tests (previously the whole suite stayed green)                                                                                                                                                  | `chain_hijack_test.go`, `capabilities_test.go`                                 |
| 7  | No-sniff guard fully covered: the 1xx and 304 arms of `bodyAllowedForStatus` got tests (`TestCompression_NoContentTypeSniffed_ForInformationalStatus`, `…ForNotModified`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | `compress_writer.go:300` 60.0% → 100%                                                                                                                                                                                                                                      | `compression_behavior_test.go`                                                 |
| 8  | **#54 docs sweep** — CHANGELOG Added + Fixed entries, README (hand-rolled row, "Not included" row, new subsection "Counting failures instead of requests" with a snippet compile-checked in a scratch module, API row, `KeyedWindowCounterConfig` fields, methods table, error table, What's-new, troubleshooting row), FEATURES (19-row table, Rate Limiting bullets, counts re-derived, coverage registry refreshed), v1-stability (4 rows), architecture-reference (file row, validators list, clone note), DOMAIN_LANGUAGE (entities, value objects, commands, events, new "Keyed Window Counting Rules"), DECISION_LOG (2 rows), AGENTS (counter bullet, race lesson, preserves-test lesson), ROADMAP lockout line, TODO_LIST bank-sync hand-off row | Commits `9db758a`…`688f9f0`; treefmt 0 changed; 28 doc guard tests green                                                                                                                                                                                                   | Docs only                                                                      |
| 9  | `AbsentEncodingPolicy` bullet moved from "Keyed Rate Limiting Rules" to "Compression Rules" in DOMAIN_LANGUAGE (found misplaced while editing)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | `docs/DOMAIN_LANGUAGE.md`                                                                                                                                                                                                                                                  | Docs only                                                                      |
| 10 | `.golangci.yml` exhaustruct ignore-pattern for `KeyedWindowCounterConfig`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Commit `3377670`                                                                                                                                                                                                                                                           | Config                                                                         |

## b) PARTIALLY DONE

| Item                                    | Works now                                                                                                         | Open                                                                                                                                                                                            | Blocker                                                     | Effort |
| --------------------------------------- | ----------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------- | ------ |
| #54 public API acceptance               | Shipped on master, CI green, apidiff additive-only                                                                | Issue #54 is AI-drafted with the "MANUALLY REVIEWED by @Lars Artmann" box **unchecked**; ROADMAP line 52: "public-surface growth is an owner product decision"                                  | Owner ruling                                                | S      |
| Local lint at 0 issues                  | Only two `errchkjson` findings remain, both pre-existing v2.16.0 drift (`health.go:83`, `endpoints/render.go:34`) | CI pins golangci-lint 2.15.0 (RELEASE.md gate 6.6 freezes pins at the tag); the `health.go` discard is an owner-gated TODO item                                                                 | Owner decision on fix vs. pin bump                          | S      |
| FEATURES coverage registry              | Root rows refreshed to the 2026-12-31 measurement (98.7%)                                                         | `httpspec` rows still carry 2026-10-25 figures; not re-measured                                                                                                                                 | None — not attempted                                        | S      |
| Benchmarks for the counter              | 4 benchmark functions exist and run (0 allocs on hot paths)                                                       | Not in `docs/benchmarks.md` / `docs/benchmarks.bench.txt` (documented 3s×5 protocol not run); FEATURES says so explicitly                                                                       | None — the protocol run was out of this session's scope     | M      |
| Release                                 | CHANGELOG `[Unreleased]` carries both issues; apidiff is additive-only against all three baselines                | No tag cut; `apidiff/*.export.zip` untouched (release-commit-only ritual); v1-stability rows say "Added post-v1.9.1"                                                                            | Owner release decision                                      | M      |
| GitHub issue hygiene                    | Both issues fully addressed in code and docs                                                                      | #51 and #54 still open, no comment linking the CHANGELOG entries                                                                                                                                | Owner review (and the `github-voice` skill for the wording) | S      |
| Status-report indexing (skill step 3–4) | This file written                                                                                                 | This repo has **no** `docs/status/README.md` index and no `scripts/docs-index-check.sh` (55 reports live as plain files); the index row and the check were therefore **not** done — see (f) #39 | Repo convention differs from the skill's assumption         | M      |

## c) NOT STARTED

- **Cut the release** (`v1.10.0` or whatever the owner picks): CHANGELOG section freeze +
  compare links, `apidiff/` baseline regeneration for three modules (release commit only),
  `scripts/prerelease-check.sh`, master + tags in ONE push, GitHub Release notes.
- **Workflow pin bump** golangci-lint 2.15.0 → 2.16.0 (both workflows) with the two
  `errchkjson` findings resolved — RELEASE.md gate 6.6.
- **bank-sync adoption** of `KeyedWindowCounter` (`internal/server/auth_ratelimit.go`,
  `sca_send_ratelimit.go`; call sites `auth.go:110,125,169`, `sca.go:500,707,723`) — the
  TODO_LIST hand-off row exists; nothing compiled in that repo. The consumer's shape
  (`blocked`/`record`/`reset`, `allow`/`remaining`, keying on `r.RemoteAddr`, XFF deliberately
  ignored — verified by reading its source) maps 1:1 onto the counter.
- **Benchmark protocol run** and `docs/benchmarks.md` update.
- **`nix flake check`** and a full **`buildflow --build-mode dev`** diff against the
  policy-rejected findings baseline (expect the known `go-file-too-large` class to grow by
  one: `ratelimit_window_test.go` is 716 lines).
- **Mechanical guards** proposed in (e): clone-baseline script, coverage-registry check,
  higher race repeat in pre-sweep.
- **pim-sync** libs review (`docs/review/libs/httputil.md` F3): re-check after the release
  whether its finding is answered by the counter.
- **Daemon pre-sweep build gate** — proposal pending an owner ruling since 2026-10-15
  (`docs/planning/2026-10-15_02-35_daemon-presweep-build-gate-proposal.md`); this session
  produced one more data point (`aea026c`).

## d) TOTALLY FUCKED UP

Nothing is broken at `688f9f0`. Radical-honesty entries, ranked by how bad they **were**:

1. **An unguarded guarantee since issue #47 (pre-existing, now fixed).** `responseWrapper.Push`
   — the method that keeps HTTP/2 server push alive behind `Compression` — had **0.0% executed
   coverage** and no behavioural test: with its body replaced by `return nil` the entire suite
   stayed green (verified by mutation on 2026-12-31). Root cause: `TestChain_Compression_PreservesPusher`
   sent no `Accept-Encoding`, so `Compression` took its identity short-circuit and the handler
   pushed through the raw recorder. Severity: silent loss of server push for any consumer behind
   `Compression` if the method ever regressed. Mitigation: fixed (two tests), lesson in AGENTS.md.
2. **A pushed non-compiling intermediate (`aea026c`, this session).** My rename missed one
   reference; the daemon committed the broken test tree and pushed it. Build was fine, tests did
   not compile at that single commit; the next commit fixed it and CI ran green on the push heads.
   Severity: none now; class: the known daemon red-intermediate hazard (see (c), last item).
3. **A data race I introduced and removed within the hour (this session).** A refactored peek
   returned the entry after releasing the read lock; `-race -count=3` passed three times first.
   Severity: would have been a real race in a `t.Parallel()` consumer; caught before push.
4. **Local lint can never be at 0 issues (pre-existing).** golangci-lint 2.16.0 flags two
   `errchkjson` sites the CI pin (2.15.0) does not. Severity: low; it trains people to ignore
   "1 issues". Root cause: tool drift plus an owner-gated discard in `health.go`.
5. **The FEATURES gap registry was wrong in both directions (pre-existing, root fixed).** Three
   sub-100% root functions were absent or stale (`Push` 0.0% absent, `bodyAllowedForStatus`
   60.0% absent, figures off by 3–13 points), and one listed function (`buildKeyedRateLimiter`)
   was covered. The repo's own rule: "a gap without a documented reason is a bug in the docs".
   `httpspec` rows are still stale (see (b)).
6. **Stale worktree entry** `/tmp/httputil-ciparity` (`git worktree list` shows it prunable) —
   not mine, left alone; `git worktree prune` is a one-liner for the owner.

## e) WHAT WE SHOULD IMPROVE

| #  | Suboptimal pattern                                                                                      | Impact                                                                    | Concrete fix                                                                                                                                                                         |
| -- | ------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1  | Clone baseline is prose; the A/B I ran (worktree of the base ref, art-dupl group diff) was manual       | New clones are found late or never; I wrote two before measuring          | `scripts/check-clone-baseline.sh <base-ref>`: `git worktree add` → art-dupl `-t 1`/`-t 2` in both trees → diff of group lists; wire into pre-sweep                                   |
| 2  | Coverage registry in FEATURES is hand-maintained                                                        | Three wrong rows survived for weeks; a 0.0% function was undocumented     | `scripts/check-coverage-registry.sh`: every sub-100% function from `go tool cover -func` must have a `file:line Name` row in FEATURES; run in pre-sweep                              |
| 3  | Race detection relies on one `-race` pass per gate                                                      | My refactor's race passed three `count=3` runs                            | Pre-sweep and pre-commit run `go test -race -count=5` for packages with concurrency tests (≈2 s per package here)                                                                    |
| 4  | "Preserves" tests through middlewares with an identity short-circuit can be vacuous                     | Issue #47's guarantee was unguarded for months                            | Rule recorded in AGENTS.md (2026-12-31); a mechanical version would be a `preserves`-name test that must reference the concrete wrapper type or wire evidence                        |
| 5  | Table realignment re-pads whole tables                                                                  | 248 changed lines in DOMAIN_LANGUAGE for ~10 content rows; blame noise    | Realign only contiguous edited rows, or accept and note; a dprint plugin that pads per-row would remove the script                                                                   |
| 6  | Cross-file renames by hand                                                                              | One missed reference produced `aea026c`                                   | `lsp_rename` for fields/methods, then `go build ./...` before anything else                                                                                                          |
| 7  | README snippets are compile-checked only when marked `<!-- mirrors: … -->`                              | My counter snippet had an unused variable until a manual scratch compile  | Give the counter subsection a mirrored godoc example, or a tiny snippet harness that compiles fenced blocks with stub helpers                                                        |
| 8  | Zero-value constructor defaults had no probe on the limiter (repo rule: every "0 means X" gets a probe) | The shared helper's behaviour was pinned by the counter's tests only      | Done for both constructors now; add the rule to the coverage-registry check (a `Validate`-rejects test without a constructor probe is a smell)                                       |
| 9  | This repo has no `docs/status/README.md` index while the `status-report` skill assumes one              | Step 3–4 of the skill cannot run; "Latest snapshot" bookkeeping is absent | Either create the index + `docs-index-check.sh` here, or record in AGENTS.md that this repo deliberately keeps status reports unindexed (cadence lives in the Doc-Freshness section) |
| 10 | The status-report skill's own "Top #25" vs the user's "up to 50"                                        | A 50-item list is a brainstorm; HARVEST must route with rigor             | This report marks each (f) row TODO / ROADMAP / DECISION so `docs-health` HARVEST can route without re-reading                                                                       |

## f) Up to 50 things to get done next (ranked by impact; route = where `docs-health` HARVEST should put it)

| #  | Task                                                                                                                                                                                                                    | Impact   | Effort | Category           | Route     |
| -- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------- | ------ | ------------------ | --------- |
| 1  | **Owner ruling on #54's public surface as shipped** — name `KeyedWindowCounter`, `CountDecision`, plain-string keys, no middleware form, no TTL; tick or amend the issue's review box                                   | Critical | S      | Decision           | DECISION  |
| 2  | **Cut the release** per `docs/RELEASE.md`: freeze the CHANGELOG section with compare links, regenerate the three `apidiff/*.export.zip` in the release commit, `scripts/prerelease-check.sh`, master + tags in ONE push | Critical | M      | Release            | TODO_LIST |
| 3  | Comment on / close #51 and #54 with the CHANGELOG and release references (after the ruling; `github-voice` for wording)                                                                                                 | High     | S      | Documentation      | TODO_LIST |
| 4  | Decide the golangci-lint pin (CI 2.15.0 → 2.16.0) and resolve the two `errchkjson` findings (`health.go:83` owner-gated discard, `endpoints/render.go:34`) so local and CI lint agree                                   | High     | M      | CI / Quality       | DECISION  |
| 5  | bank-sync: replace `auth_ratelimit.go` + `sca_send_ratelimit.go` with `KeyedWindowCounter` once the tag ships (TODO_LIST hand-off row exists)                                                                           | High     | M      | Feature (consumer) | TODO_LIST |
| 6  | HARVEST this section into `TODO_LIST.md` / `ROADMAP.md` (`docs-health`)                                                                                                                                                 | High     | M      | Documentation      | TODO_LIST |
| 7  | Run `nix flake check` on the current head (not run this session)                                                                                                                                                        | High     | M      | CI                 | TODO_LIST |
| 8  | Run `buildflow --build-mode dev` and diff the findings against the policy-rejected baseline; expect only the known `go-file-too-large` class to grow by one (`ratelimit_window_test.go`, 716 lines)                     | High     | M      | Quality            | TODO_LIST |
| 9  | Rule on the daemon pre-sweep build gate proposal (2026-10-15); `aea026c` is a fresh data point                                                                                                                          | High     | M      | Decision / Tooling | DECISION  |
| 10 | `scripts/check-clone-baseline.sh <base-ref>` — encode the worktree art-dupl A/B; wire into pre-sweep                                                                                                                    | Medium   | M      | Tooling            | TODO_LIST |
| 11 | `scripts/check-coverage-registry.sh` — sub-100% functions must appear in FEATURES; wire into pre-sweep                                                                                                                  | Medium   | M      | Tooling            | TODO_LIST |
| 12 | Raise the race repeat in `scripts/pre-sweep-check.sh` (and the pre-commit hook) for packages with concurrency tests                                                                                                     | Medium   | S      | Quality            | TODO_LIST |
| 13 | Benchmark protocol run (3s×5) and update `docs/benchmarks.md` + `docs/benchmarks.bench.txt` with the four `BenchmarkKeyedWindowCounter*` rows; update the FEATURES counts after                                         | Medium   | M      | Documentation      | TODO_LIST |
| 14 | Re-measure `httpspec` coverage and refresh its FEATURES registry rows                                                                                                                                                   | Medium   | S      | Documentation      | TODO_LIST |
| 15 | Mutation-probe the two new sniff tests (delete the 1xx arm, then the 304 arm, in a scratch copy) — each should fail exactly one test                                                                                    | Medium   | S      | Quality            | TODO_LIST |
| 16 | Make the README counter snippet compile-checked (mirrored godoc example via `<!-- mirrors: … -->`, or a snippet harness)                                                                                                | Medium   | S      | Quality            | TODO_LIST |
| 17 | `KeyedWindowCounter` churn property test: replace the weak `Remaining ≤ 3` check with a map-based model oracle (counts per key, window anchors) and assert `Blocked ⇔ Remaining == 0` on a live window                  | Medium   | M      | Quality            | TODO_LIST |
| 18 | `.agents/skills/httputil/SKILL.md`: add a "login / OTP throttling" trigger phrase so adoption reviews route to the counter (block-scalar description; `TestSkill_*` guards)                                             | Medium   | S      | Documentation      | TODO_LIST |
| 19 | Decide on a `docs/status/README.md` index (+ `docs-index-check.sh`) or record in AGENTS.md that this repo keeps status reports unindexed                                                                                | Medium   | M      | Documentation      | DECISION  |
| 20 | Move the two cross-project lessons to crush-config `references/lessons.md` (preserves-test × identity short-circuit; peek helpers must copy under the lock) — by commit in the crush-config repo                        | Medium   | S      | Documentation      | TODO_LIST |
| 21 | `ratelimit_keyed.go:370 limiter` at 78.3% — the RLock-hit-but-TTL-expired race path: add a seam or accept and document                                                                                                  | Low      | M      | Quality            | TODO_LIST |
| 22 | `docs/integrations/reverse-proxy.md`: one paragraph that `KeyedWindowCounter` keys are caller-chosen strings (no `X-Forwarded-For` trust implied)                                                                       | Low      | S      | Documentation      | TODO_LIST |
| 23 | ROADMAP "won't do" note: no `DefaultKeyedWindowCounterConfig()`, no middleware form, no `TTL` for the counter (rationale in the CHANGELOG / DECISION_LOG)                                                               | Low      | S      | Documentation      | ROADMAP   |
| 24 | pim-sync `docs/review/libs/httputil.md` F3: re-check after the release whether the counter answers it; add a hand-off row if so                                                                                         | Low      | S      | Documentation      | TODO_LIST |
| 25 | `git worktree prune` (stale `/tmp/httputil-ciparity`)                                                                                                                                                                   | Low      | S      | Cleanup            | TODO_LIST |
| 26 | Local parity run with the CI pin: `golangci-lint@v2.15.0 run` once before the release to prove 0 issues under the pinned version                                                                                        | Medium   | M      | CI                 | TODO_LIST |
| 27 | `ExampleKeyedWindowCounter_maxKeys` — expiry-ordered eviction walkthrough with a fake clock and a deterministic `// Output:`                                                                                            | Low      | S      | Documentation      | TODO_LIST |
| 28 | `go doc KeyedWindowCounter` / `CountDecision` read-through once on the tag; fix anything that reads badly before pkg.go.dev indexes it                                                                                  | Low      | S      | Documentation      | TODO_LIST |
| 29 | After the tag: verify the new example renders on pkg.go.dev (MIT gating is fine; indexing is per tag)                                                                                                                   | Low      | S      | Documentation      | TODO_LIST |
| 30 | `scripts/update-coverage-badge.sh` after the release (root 98.7%)                                                                                                                                                       | Low      | S      | Documentation      | TODO_LIST |
| 31 | v1-stability rows "Added post-v1.9.1" → the real version at release; `scripts/prerelease-check.sh` baseline labels (lines 45–47) → the new tags                                                                         | Low      | S      | Release            | TODO_LIST |
| 32 | GitHub Release notes at the tag (`go-release` skill)                                                                                                                                                                    | Medium   | S      | Release            | TODO_LIST |
| 33 | Scan the other DOMAIN_LANGUAGE "Rules" sections for misplaced bullets (found one: `AbsentEncodingPolicy` under rate limiting)                                                                                           | Low      | S      | Documentation      | TODO_LIST |
| 34 | `docs-health` BUILD over FEATURES.md: the "Updated" header chain carries four prior entries; compress                                                                                                                   | Low      | M      | Documentation      | TODO_LIST |
| 35 | Optional state-machine fuzz `FuzzKeyedWindowCounter_Model` (random Record/Reset/Advance sequence vs a map model) — only if the model oracle from #17 proves cheap                                                       | Low      | M      | Quality            | ROADMAP   |
| 36 | Optional `CountDecision` convenience for `Retry-After` header seconds (`retryAfter` → integer seconds, ceil) — YAGNI until a second consumer asks                                                                       | Low      | S      | Feature            | ROADMAP   |
| 37 | Narrow the realigner to edited rows only (script lives in `~/.cache/httputil-tools/realign_table.py`, not committed) — commit a version under `scripts/` if it stays useful                                             | Low      | S      | Tooling            | ROADMAP   |
| 38 | architecture-reference: mention `fillRateDefaults` / `clockOrDefault` in the `ratelimit_keyed.go` row (they are unexported but shared)                                                                                  | Low      | S      | Documentation      | TODO_LIST |
| 39 | README "What's new" Unreleased row is long — split into one row per feature when the release heading is cut                                                                                                             | Low      | S      | Documentation      | TODO_LIST |
| 40 | Consider whether `KeyedRateLimiter`'s own "preserves" tests have the same identity-short-circuit vacuity (a 30-minute audit of `*_hijack_test.go` / `chain_test.go`)                                                    | Medium   | S      | Quality            | TODO_LIST |

Items 1, 4, 9 and 19 are decisions, not work — they sit in (g) as well.

## g) Questions I can not answer myself

1. **#54's public surface:** ship `KeyedWindowCounter` exactly as it landed on master (name,
   `CountDecision{Allowed, Remaining, RetryAfter}`, plain-string keys, no middleware form, no
   `TTL`), change something before the release, or hold it? I could not answer this because
   the issue is AI-drafted with your review box unchecked and ROADMAP line 52 reserves
   public-surface growth to you; the bank-sync consumer's shape matches, but fit is not a ruling.
2. **Lint parity:** do you want the CI golangci-lint pin moved 2.15.0 → 2.16.0 now, and for the
   two `errchkjson` findings that then appear (`health.go:83` — an owner-gated `_ =` discard
   per AGENTS.md — and `endpoints/render.go:34`) a fix in code, or a per-site `//nolint:errchkjson`
   with a reason? Both are policy calls AGENTS.md reserves to you.
3. **Release timing and issue hygiene:** do you want `v1.10.0` cut now with both issues (which
   regenerates the three apidiff baselines in the release commit), or held until bank-sync has
   adopted the counter — and should #51 and #54 be closed at the tag or only after your review
   comment? I did not cut or close anything because both are irreversible public acts.
