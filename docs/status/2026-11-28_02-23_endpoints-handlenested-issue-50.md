# Status: `endpoints.HandleNested` (issue #50) — implementation session

_Date: 2026-11-28 02:23 CET · Repo: `~/projects/httputil` · Scope: `endpoints` sub-module only_

- **Issue:** [LarsArtmann/httputil#50](https://github.com/LarsArtmann/httputil/issues/50) — "endpoints: no way to list the routes a nested handler serves"
- **Starting HEAD:** `e30abf8` (matches the issue's verified-against commit)
- **Work landed in:** two daemon commits (`c20ceec`, `6d652c0`); `origin/master` is in sync with `master` as of this report (the auto-commit daemon pushed — `auto_push` is evidently on right now, contrary to the 2026-10-15 note in AGENTS.md)
- **Open at report time:** `FEATURES.md` header edit uncommitted (daemon sweep pending); no release tag

---

## a) FULLY DONE

| # | Item | Evidence |
|---|------|----------|
| a1 | Issue read end-to-end, including the proposed API, semantics list, and rejected alternatives | `gh issue view 50` |
| a2 | `Registry.HandleNested(mux, pattern, handler, summary, child)` implemented — the issue's preferred API, not the `Record` fallback | `endpoints/endpoints.go:190` |
| a3 | Mount-once invariant: the child handler is registered exactly once, at the mount pattern, through the same `registerOnMux` panic-translation path as `Handle` | `endpoints.go:215`; `TestHandleNested_DoesNotMountChildPatterns` |
| a4 | Child rows recorded child-relative joined to the mount path: `"/dashboard/" + "/-/versionz" → "/dashboard/-/versionz"` | `joinNestedPattern`; `TestHandleNested_MountsSubtreeOnceAndRecordsMountAndManifest` |
| a5 | Child root `"/"` rule pinned to one documented form: `/dashboard/{$}` (ServeMux exact-match form; avoids colliding with the mount row) | `joinNestedPattern`; `TestHandleNested_ChildRoot_RendersExactMatchForm`; documented in `HandleNested` godoc, README, CHANGELOG |
| a6 | Method handling: mount keeps `methodOf(pattern)` + raw pattern (exactly like `Handle`); child rows carry `Route.Method` separately, joined pattern stays path-only | `TestHandleNested_MethodMount_KeepsMethodOnMountRowOnly` |
| a7 | Host-scoped mounts (`example.com/dashboard/`) join on the path segment only | `pathOf`; `TestHandleNested_HostMount_JoinsThePathSegment` |
| a8 | Empty manifest degrades to `Handle` behavior (mount row only) | `TestHandleNested_EmptyManifest_RecordsTheMountAlone` |
| a9 | All validation happens BEFORE any mount or record: nil mux, nil handler, empty mount pattern, non-UTF-8 mount pattern/summary, empty/non-relative/non-UTF-8 child pattern, non-UTF-8 child method/summary, non-subtree mount, duplicate joined pattern | 8 rejection tests + `assertNestedRegistrationRejected` (asserts nothing recorded AND nothing mounted) |
| a10 | New guard `errMountNotSubtree`: a manifest under a mount path not ending in `/` is rejected — its children would be unreachable, so listing them would be the drift the module exists to prevent | `endpoints.go:108`; `TestHandleNested_MountWithoutTrailingSlash_…`; `TestHandleNested_MountWithoutPath_RejectsManifest` |
| a11 | Duplicate detection normalized across both registration styles via `Route.key()`: `"GET /x"` (method in pattern) and `{Method: GET, Pattern: "/x"}` compare equal; host-scoped patterns deliberately do not (`GET example.com/x` ≠ `GET /x`) | `Route.key`; `TestHandleNested_DuplicateOfRecordedRoute_…`; `TestHandleNested_HostScopedRecordedRoute_IsNotAChildDuplicate` |
| a12 | Duplicate rejection names the pattern (`"GET /dashboard/-/versionz"`), and method-less duplicates name the bare pattern | `TestHandleNested_DuplicateChildPattern_…`; `TestHandleNested_DuplicateMethodLessChild_…` |
| a13 | Mount + manifest publish as ONE atomic snapshot (`record` generalised to `recordAll`), so a nested registration is never half-listed | `recordAll`; `TestHandleNested_ConcurrentRegistrations_AreRaceFree` (8 writers × 5 mounts, 8 readers) |
| a14 | `Handle` refactored onto a shared `validateRoute` helper — behavior identical, 15 duplicated validation lines removed | `endpoints.go:362`; entire pre-existing `endpoints_test.go` still green |
| a15 | Dead code removed rather than suppressed: the `recordAll` `len(routes)==0` early return was unreachable (every caller records ≥1 row); deleted, not `//nolint`-ed | coverage identified it at 98.3%, then 100.0% |
| a16 | 26 new tests in a new concern file `endpoints/nested_test.go` (not appended to the 604-line registry file) | `grep -c '^func Test' endpoints/nested_test.go` = 26 |
| a17 | Runnable example `ExampleRegistry_HandleNested` with a deterministic `// Output:` showing mount row + `/-/versionz` + `{$}` + the listing itself | `endpoints/example_test.go` |
| a18 | Coverage restored to **100.0%** under `-race` (it dropped to 98.3% first; four gaps closed: mux-rejection path, dead guard, method-less duplicate branch, no-slash `pathOf`) | `go test -race -coverprofile … && go tool cover -func` |
| a19 | `golangci-lint run` = 0 issues (v2.15.0 config, ~70 linters), `go vet` clean, `go build` clean | module + repo runs |
| a20 | `go test -race -count=5` green (repeat runs to surface timing-class flakes in the new concurrency test) | endpoints module |
| a21 | apidiff API-compat floor: additive only, `-incompatible` exits 0 against `apidiff/endpoints.export.zip` | `GOWORK=off go run …apidiff@… -m -incompatible` |
| a22 | `scripts/pre-sweep-check.sh` green (build + vet + error-sentinel guards + q-value corpus oracle, all three modules) | 4/4 steps OK |
| a23 | `scripts/check-changelog-links.sh`, `scripts/check-module-boundaries.sh`, `scripts/doc-snippet-refs` (root README + docs/integrations AND `endpoints/README.md`) green | exit 0 each |
| a24 | `nix fmt` (treefmt: golangci-lint formatters + markdown) → 0 files changed | 13 ms run after the last edit |
| a25 | `nix flake check` → "all checks passed!" (treefmt check, gowork-off builds for endpoints + server_timing, root build, vendorHash) | background job 021 |
| a26 | Docs refreshed in one pass with the code: package doc (`doc.go`), `endpoints/README.md` (new "Nested Handlers" section + inlined manifest adapter snippet), `CHANGELOG.md` `[Unreleased]/Added`, project `AGENTS.md`, `FEATURES.md` (section bullet + example count 3→4 + dated `_Updated_` note), `docs/architecture-reference.md` (exports column, new `nested_test.go` row, example count) | diffs in `c20ceec`, `6d652c0`, and the pending FEATURES edit |
| a27 | No dependency added; module stays stdlib-only (depguard `$gostd`) | `endpoints/go.mod` unchanged |

---

## b) PARTIALLY DONE

| # | Item | State | What remains |
|---|------|-------|--------------|
| b1 | `FEATURES.md` `_Updated:` header note | written, **uncommitted** at report time | daemon sweep; verify it lands verbatim |
| b2 | Release plumbing | `[Unreleased]/Added` entry only | no tag; `HandleNested` is unreleased after `endpoints/v0.1.0`. Next tag must be cut per RELEASE.md (redo apidiff baseline zip in the release commit) |
| b3 | apidiff baseline `apidiff/endpoints.export.zip` | **deliberately not regenerated** (README ritual: only in a release commit) | the next release commit MUST regenerate it, otherwise the baseline stops describing master |
| b4 | Issue #50 communication | ~~not commented, not closed~~ **done 2026-11-28 02:31** — [comment](https://github.com/LarsArtmann/httputil/issues/50#issuecomment-7231651638) posted (voice-checked against `github-voice`) and the issue closed `completed`; the comment states the API, the join rules, the `errMountNotSubtree` addition, and that it is unreleased | — |
| b5 | Consumer adoption (bank-sync `eventstoredashboard.go:124`, the issue's motivating call site) | not done — different repo | swap the single `routes.handle(...)` subtree row for `HandleNested` + `dash.Routes()` mapping; bank-sync's ADR-025 gets amended |
| b6 | Atomicity proof | the concurrency test asserts rows are prefixed, not that a mount row can never be observed without its manifest | a stronger test would need an interleaving hook; either add one or document the invariant as design-by-construction |
| b7 | Root `README.md` audit | only the symbol-drift checker ran over it | I did not verify whether the root README carries an `endpoints` API table that should mention `HandleNested` |
| b8 | Docs for the new sentinels | godoc comments only | the endpoints module has no error table (root module does); five new sentinels (`errChildPatternEmpty`, `errChildPatternNotRelative`, `errMethodInvalidUTF8`, `errMountNotSubtree`, `errNestedRouteDuplicate`) are undocumented outside godoc/CHANGELOG |

---

## c) NOT STARTED

| # | Item | Why it matters |
|---|------|----------------|
| c1 | Fuzz/property target for `joinNestedPattern`, `pathOf`, `Route.key` | pure string functions on caller-supplied manifests — cheap invariants (join never produces a double slash, `key` is idempotent, `pathOf(displayPattern(m,p)) == p` for pure patterns). The module already runs 3 fuzz targets nightly; these fit |
| c2 | art-dupl re-measurement (`-t 1` / `-t 2`, combined mode) | five new helpers landed without re-deriving the accepted-clone baseline; AGENTS' duplication ledger was not touched, and new duplication is a finding |
| c3 | `buildflow --build-mode dev` full run | only `pre-sweep-check.sh` + flake checks were run; BuildFlow's detect-only residuals were not re-read for new finding classes |
| c4 | `nix flake check --all-systems` | darwin accepted per AGENTS but not re-verified this session |
| c5 | `HandleNestedFunc` convenience wrapper | not requested; `HandleFunc` exists for symmetry, so a consumer may eventually ask |
| c6 | `Record(route Route)` minimal API (issue's fallback design) | deliberately not built — the issue asked to pick the mount-proof design first |
| c7 | Benchmarks for nested registration | `bench_test.go` covers listing/snapshot paths; `HandleNested`'s N-row record was not measured |
| c8 | Golden-file JSON listing including nested rows | byte-exact JSON is asserted only in the example's `// Output:` |
| c9 | Release note / announcement text for the new API | nothing written beyond CHANGELOG |
| c10 | Pre-existing drift noticed but untouched: `endpoints/.golangci.yml` pins `run.go: 1.26.4` while `endpoints/go.mod` says `go 1.27` (root `.golangci.yml` says `"1.27"`) | lint type-checks the module as 1.26.4 while consumers build 1.27; unverified whether this was deliberate |

---

## d) TOTALLY FUCKED UP (this session, honestly)

1. **First test expectations were invented, not derived.** The `Routes()` order `want` was written in the order I imagined (`/dashboard/-/versionz` first) instead of the comparator's (`Pattern` then `Method`, so `/dashboard/` < `/dashboard/-/versionz` < `/dashboard/{$}`). Failure surfaced it. Rule: derive expected sort order from the comparator, never from intuition.
2. **A test encoded a duplicate rule the code did not have.** `TestHandleNested_DuplicateOfRecordedRoute` pre-recorded a method-less `Handle` row and expected it to collide with a method-carrying manifest row. It failed; the right response was the `Route.key()` normalization (method-in-pattern ≡ method-in-field), not weakening the test. The improvement came out of a wrong test — luck, not method.
3. **Shipped a dead branch** (`recordAll`'s `len(routes)==0` guard, unreachable from both call sites) and only noticed it because coverage fell to 98.3%. Coverage caught what review did not.
4. **Wrote a README snippet calling a function that does not exist** (`dashboardRoutesToEndpoints(...)`, the issue's illustrative name). `doc-snippet-refs` cannot catch it (it resolves package symbols, not local helpers), so this would have shipped as a doc lie. Rewrote as an inline adapter loop.
5. **Did not measure coverage immediately after writing tests** — the 98.3% state existed for several steps before I looked.
6. **Chased a stale LSP diagnostic** (`unparam: assertNestedRegistrationRejected - mount always receives "/dashboard/"`) for ~3 tool calls after the code was already fixed; `golangci-lint run` said 0 issues each time. Lesson: trust the module lint over a stale LSP cache, and re-run the LSP only when its advice is actionable.
7. **Assumed push policy, then reality changed.** I planned around "never push", then the daemon pushed the work to `origin/master` mid-session. I did not re-read `git status -sb` until the end, so my mental model of what is public was stale by ~20 minutes.

---

## e) WHAT WE SHOULD IMPROVE (systemic, from this session's friction)

1. **Definition-of-done checklist per touched module:** build → vet → `-race` (repeat) → lint → **coverage ≥ the module's standing number** → docs sweep → apidiff → pre-sweep → fmt. Coverage is the one that caught a real defect; make it non-optional.
2. **Finish the doc-snippet gate.** `doc-snippet-refs` should type-check fences inside a synthetic package (or at least flag undefined identifiers in the same fence), so illustrative helpers cannot ship as API claims.
3. **Resolve the `.golangci.yml` go-pin drift in `endpoints`** (1.26.4 vs `go 1.27`). Either align it or document why a nested module lints at an older language version.
4. **Error-sentinel inventory for `endpoints`.** The module grows a private error vocabulary (now 14 sentinels — 10 in `endpoints.go`, 4 in `qvalue.go`) with no table; add one section to README/`docs/architecture-reference.md` listing sentinel → trigger → which registration path returns it.
5. **Naming review of the new API.** "Nested" describes the shape, not the domain. Candidates: `HandleSubtree(..., manifest Manifest)`, `Manifest []Route`. `dashboardui` calls it `Routes()`/`Route`; the registry already calls its flat set "routes". A named `Manifest` type would read better at call sites and could eventually carry the child-root rule.
6. **Concurrency claim hygiene.** Duplicate detection is snapshot-based: two concurrent `HandleNested` calls can both pass the check. Either state that explicitly in the godoc ("best-effort under concurrent registration; the mux still rejects duplicate mounts") or serialize the check.
7. **One-rule doc placement.** The child-root → `{$}` rule lives in three docs; `Route.Pattern`'s godoc only gestures at it. Duplicating a rule invites divergence — pick the canonical sentence and link to it.
8. **Fixture over prose for join rules.** A golden table (`mount`, `child`, `joined`) shared by tests and docs would make the `{$}`, host, and method-stripping rules mechanically verifiable.
9. **Verify "what is already public" before finishing.** One `git status -sb` at the start and end; the daemon's push mode flips.
10. **Notice parallel-writer commits before writing docs claims.** `README.md`, `TODO_LIST.md`, and `docs/status/*` changed under me via the daemon; I did not touch them, but a status report that says "tree clean" would have been wrong.

---

## f) NEXT 50 THINGS (ordered by impact; all scoped to this work and its immediate edges)

1. Commit the pending `FEATURES.md` header edit (or let the daemon sweep it) and verify it landed.
2. Comment on issue #50 with the shipped API, the `{$}` rule, and the added mount-must-end-in-`/` guard — **done 2026-11-28 02:31**: commented and closed as completed (`gh issue comment 50`, `gh issue close 50 --reason completed`).
3. Decide and record the version plan: `endpoints/v0.2.0` (new exported API, 0.x minor) vs `v0.1.1`.
4. In the release commit, regenerate `apidiff/endpoints.export.zip` (it must include `HandleNested` + `Registry`/`Route` doc changes).
5. Add the `[Unreleased]` → `[endpoints/v0.2.0]` section move with a compare-link definition at tag time (CI's changelog-link check enforces it).
6. Adopt `HandleNested` in bank-sync's `eventstoredashboard.go` and amend ADR-025; delete the now-redundant single-subtree comment.
7. Add a fuzz target `FuzzJoinNestedPattern` asserting: no `//` produced, idempotent under re-join, `pathOf(join(m,c))` prefix-stable.
8. Add a property test `pathOf(displayPattern(m,p)) == p` for pure method+path patterns.
9. Add a `Route.key()` table test: method-in-pattern vs method-in-field, host-scoped vs host-less, wildcards.
10. Re-run art-dupl (`-t 1`, `-t 2`, combined) and record whether the new helpers added a clone family; update the Accepted Code Duplication baseline if they did.
11. Add a golden JSON listing fixture containing nested rows, and assert it byte-exactly.
12. Benchmark `HandleNested` with 1 / 10 / 50 manifest rows (`BenchmarkHandleNested`) to make the atomic copy cost visible.
13. Add a benchmark for `Routes()` after 100 nested registrations (snapshot copy cost).
14. Document the duplicate-check concurrency caveat in `HandleNested`'s godoc (one sentence).
15. Add the endpoints error-sentinel table (README or architecture-reference) — 14 sentinels, which path returns each.
16. Align `endpoints/.golangci.yml` `run.go` with `go 1.27` (or document the pin).
17. Decide on the `Manifest []Route` named type + `HandleSubtree` naming; if adopted, do it before the tag so there is no rename after release.
18. Add `HandleNestedFunc` only if a consumer asks (record the YAGNI decision in ROADMAP instead of code).
19. Extend `doc-snippet-refs` to type-check fences (separate change; it protects every future README snippet).
20. Add a test asserting the mount row and its manifest rows are published atomically — e.g. via a `Registry` test hook or by asserting `Routes()` length only ever takes the values `n` and `n+k`.
21. Add a `TestHandleNested_ZeroValueRegistry_Works` (zero value + HandleNested, not just `Handle`).
22. Add a `TestHandleNested_InvalidUTF8MountPattern` variant with a child manifest present (currently the mount-UTF-8 test uses `nil` children).
23. Add a `TestHandleNested_RepeatedChildAcrossTwoMounts_JoinsIndependently` (same child pattern under two mounts, no false duplicate).
24. Add a test that a child pattern identical to the mount path minus the trailing slash is joined, not rejected (`"/dashboard"` mount rejected; document why).
25. Add a test that `Routes()` stays flat/sorted when a nested row sorts between two `Handle` rows.
26. Add a test showing the HTML representation renders nested rows escaped (`<`/`&` in a child summary).
27. Re-read the root README for an endpoints API table and add `HandleNested` if one exists.
28. Add a "Nested handlers" bullet to the root README's sub-module section (if present).
29. Add a `docs/integrations/` style note? (Probably unnecessary — the endpoints README covers it; record the decision.)
30. Check whether CV (the first consumer) has a manifest-owning sub-surface that would use this; if not, note that in the Consumers section.
31. Mark the `FEATURES.md` endpoints row "released 0.1.0" vs the new unreleased bullet clearly (currently a parenthetical).
32. Add a CHANGELOG note that `endpoints` remains stdlib-only after this change (the depguard claim now has a second data point).
33. Run `buildflow --build-mode dev` once and triage any NEW finding class (the 36 `go-file-too-large` findings will grow with `nested_test.go`).
34. Decide whether `nested_test.go` (26 tests, ~600 lines) should be split (`nested_validation_test.go`, `nested_join_test.go`) before the next policy review of the 350-line budget.
35. Add `-count=10` for `TestHandleNested_ConcurrentRegistrations_AreRaceFree` in the pre-release runbook step (cheap flake coverage).
36. Extend `scripts/pre-sweep-check.sh` commentary so it names the nested tests? (No — it already runs the module suite; skip.)
37. Verify `scripts/coverage-threshold` still reports 100% for endpoints (it may hard-code the module list).
38. Add the new sentinels to the module-level sentinel guard's expectations? (The guard only forbids explicit `error` types — no change needed; confirm.)
39. Sweep `docs/status/` for a prior report claiming the registry "cannot list sub-surfaces" and annotate it.
40. Update `docs/status/archived` annotations if any report lists issue #50 as open.
41. Add `HandleNested` to the pkg.go.dev-facing package doc example list (doc.go has one example; consider a second short fence).
42. Add a `godoclint`-friendly note? (Already passes; no action — record as verified.)
43. Confirm the `{$}` rule against Go's ServeMux docs once more and cite the release note in the godoc (the rule is subtle enough to warrant the citation).
44. Consider rejecting child patterns containing `?` or `#` (not valid in ServeMux paths) — decide and either validate or document.
45. Consider whether child `Method` should be validated as an RFC 9110 token (currently only UTF-8).
46. Add a test for a child pattern with a wildcard (`"/-/x/{id}"`) — joining must preserve `{id}` untouched.
47. Add a test for a child pattern that already ends in `{$}` (`"/{$}"`) — confirm the join produces `"/dashboard/{$}"` and does not double up.
48. Add the "child root vs explicit `{$}` child are the same row" collision test (both joined identical → duplicate rejected).
49. Re-read the finished `HandleNested` godoc cold, as a consumer, and cut anything that restates the signature.
50. Decide how this report's §f items land: TODO_LIST rows (2–5, 7–10, 15–17, 20–27) vs ROADMAP (naming/`Manifest` debate, doc-snippet upgrade) — then file them so they are not lost.

---

## g) Questions I cannot answer myself

1. **Version/tag plan:** should this land as `endpoints/v0.2.0` (new exported API under the pre-1.0 "breaking changes are minor" rule) or as `v0.1.1`, and do you want the tag cut in this session or deferred to a release batch?
2. **API naming:** keep `HandleNested(... child []Route)`, or is this the moment to adopt `HandleSubtree(..., manifest Manifest)` with a named `Manifest []Route` type — before the tag, so no rename churn is ever published?
3. ~~**Issue handling and commit authorship:** may I comment on and close issue #50 …~~ **answered 2026-11-28: comment + close approved, done at 02:31** (draft kept at `docs/drafts/2026-11-28_02-30_issue-50-closing-comment.md`). Still open: do you want a deliberate conventional commit replacing the twin `chore: auto-commit N file(s)` daemon commits (soft-reset + one authored commit, only if every unpushed commit is verifiably mine — the daemon has already pushed, so this now needs a new branch or an accepted amend-on-master)?

---

_Generated from this session's actual run. Nothing in §a was inferred; each row names its evidence. §d is the honest failure list, not a summary._
