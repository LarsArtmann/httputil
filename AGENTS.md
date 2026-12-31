# httputil — AGENTS.md

## Hard Constraints (Will Break Your Code)

The non-obvious rules that cause immediate lint failures. Read before writing any code.

- **Allowed dependencies (`depguard`)**: `$gostd`, this module root + subpackages (explicit `github.com/larsartmann/httputil` + `/**` entries — `$module` does not expand in depguard v2.12.2), `…/httputil/server_timing` (explicit — `/**` does not match separate go.mod modules), `github.com/larsartmann/go-error-family`, `github.com/larsartmann/go-etag` (adapter removed v1.1.0; dep stays for its error-code registration), `golang.org/x/time`, `github.com/justinas/nosurf`. Nothing else.
- **`exhaustruct_v5`**: populate EVERY field of every struct literal (relaxed in test files; stdlib `os/exec.Cmd` ignored via config). Settings keys `enforce-patterns`/`ignore-patterns`; struct tags NOT honored — use `//nolint:exhaustruct_v5`.
- **`err113`**: no inline `errors.New()`/`fmt.Errorf()` sentinels. Pattern: `const codeFoo = Code("foo.failure")` + package-level `var errFoo = codeFoo.Rejection("message")`, return `errFoo.WithContext(...)`/`WithCause(...)` clones (With* copies — safe).
- **`wsl_v5`**: blank lines before `return`, after declarations, around control flow — run `golangci-lint fmt` after editing; manual whitespace will likely be wrong. `//nolint` directives must fit on ONE line within the 120-column golines width: a formatter split of a long directive orphans it and trips `nolintlint` (the compress_pool.go incident, root-caused by the treefmt golines-120 alignment).
- **`nonamedreturns`**: no named returns in signatures.
- **`noctx`**: `http.NewRequest` banned — use `http.NewRequestWithContext`; in tests, `httptest.NewRequest` findings are text-scoped-excluded (Go 1.27 added `httptest.NewRequestWithContext`, so the idiom could migrate — deliberately not done, it is the standard test constructor). The REAL context-less test sites were fixed 2026-10-10 (`http.Get`/`client.Get` → `Do(newTestGetRequest(t, url))`, `net.Listen` → `new(net.ListenConfig).Listen(ctx, …)`, `tls.DialWithDialer` → `tls.Dialer.DialContext`); anything else noctx flags in tests is a finding.
- **`godot`**: all comments end with a period.
- **`mnd`**: no magic numbers — named constants (`defaultMaxAge`, `defaultCompressionMinSize`).
- **`gosec` G705 excluded globally** (response writes are this library's purpose — structural false positive). Do NOT re-add per-site `//nolint:gosec` on response writes: fragile under `nolintlint` (gosec taint analysis is non-deterministic across cache states).
- **`paralleltest`**: every test calls `t.Parallel()` as its first line.
- **`noinlineerr`**: no `if err := foo(); err != nil` — separate assignment, then check.
- **`canonicalheader`**: canonical MIME header keys (`X-Api-Key`, not `X-API-Key`). `Get/Set/Add/Del` canonicalize silently; direct map access (`w.Header()["X-API-Key"] = …`) bypasses canonicalization and can split one header into two entries — never mix map-style with method-style access. All repo literals verified canonical (2026-08-29); zero nolint directives. Fetch-metadata keys are canonical with the exact browser casing: `Sec-Fetch-Site`, `Sec-Fetch-Mode` (capital S on Fetch/Site/Mode, lowercase the rest).
- **`testableexamples`**: every `Example*` has a `// Output:` directive.
- **`thelper`**: test helpers calling `t.Fatal`/`t.Error` start with `t.Helper()`.
- **No `Must*` APIs, never-panic API surface (owner directives 2026-09-10)**: panics are rejected as an API design tool; wiring/construction errors return errors (`MiddlewareStack.Add` is the pattern; ROADMAP Non-goal). `MiddlewareFunc.Then(nil)` wires a 500-stub; the dead `crypto/rand.Read` guards were deleted (documented never to error). Remaining panic sites are deliberate: `recovery.go` re-panics `http.ErrAbortHandler` (net/http contract), `compress_pool.go` factory-contract violations (inside `Recovery`'s envelope), `httpspec.go`'s unexported `mustRequest`.

## Commands

```bash
go test ./...              # Run tests
go test -race ./...        # Race detection (REQUIRED for tests with t.Parallel() or shared state)
go test -race -count=N ./... # Surface timing-dependent races — repeat N times
go vet ./...               # Vet
go test -bench=. ./...     # Benchmarks
golangci-lint run          # Lint (~70 linters, 0 issues) — full-package runs only: linting a file subset typechecks incompletely and reports phantom issues
golangci-lint run --fix    # Auto-fix what's possible
golangci-lint fmt          # Format (gofumpt + golines@120 + gci)

nix fmt                    # treefmt (Go via golangci-lint formatters; run before the auto-commit daemon sees the tree)
nix flake check            # Full flake gates (includes treefmt verification)
nix flake check --all-systems  # darwin accepted — evaluated + native checks pass (2026-10-10); safe for mac fleet members

# Local stopgap for the daemon's missing pre-sweep build gate: build + vet +
# the error-sentinel guards in all three modules (~30s). Run it before leaving a
# tree unattended so the daemon cannot commit a non-compiling state.
scripts/pre-sweep-check.sh

# OTEL interop fixture (separate module; the root dependency policy stays intact).
# CI job `otel-interop` runs exactly this; it compiles the docs/integrations/otel.md
# snippets and proves httpspec.RunTracing against the real otelhttp + go-appkit/otel.
(cd testdata/otelinterop && GOWORK=off go build ./... && GOWORK=off go test -race ./...)

# erraudit (aligned with go-error-family policy; NEVER --enforce-samber-oops).
# CANONICAL HOME for erraudit policy and residual verdicts — the BuildFlow
# residuals bullet and the honest-silence paragraph point here; update this
# block, not copies.
# Real gates (exit 0 required): legacy_as + stdlib_constructor below.
# --type-aware is ADVISORY-ONLY. CANONICAL LEDGER LANE = `--max` (owner ruling
# 2026-11-06; strictest form: --type-aware + --no-suppress + --explain + every
# --enforce-* — it additionally surfaces the 2 scripts/ enforce_generic_return
# advisories, policy-rejected 2026-10-11, see the scripts/ verdict below).
# MEASURED 2026-10-25 with erraudit 119791b:
# 53 `sentinel_concrete_type` (split by the tool itself into 36 labeled
# "load-bearing — keep the declaration" and 17 carrying a `var errX error`
# rewrite hint) + 1 `legacy_is` advisory
# (validation_classified_test.go:474, a correct sentinel-value match).
# RE-DERIVED 2026-11-06 with erraudit fa5575f via --max (now the canonical
# lane): 56 findings — 36 load-bearing + 17 hints (same sentinel names) + 1
# legacy_is + the 2 scripts/ enforce_generic_return advisories; the ledger
# held across tool builds. NEXT BUILD (5c841cf+, after the deployment
# refresh): 57 = +1 enforce_generic_return at endpoints/endpoints.go:111
# (Registry.Handle) — policy-rejected, a public API returning error is
# idiomatic Go; same class as the scripts/ verdict below.
# RE-CONFIRMED 2026-11-14 (post ×6-restore, local binary reports "dev" =
# newer than fa5575f, messages now say //nolint:legacyerrors): exactly 57 =
# 36 load-bearing + 17 hints + 3 enforce_generic_return (endpoints.go:111 +
# scripts/ ×2) + 1 legacy_is; the ledger held across the restore untouched.
# Multi-module handling is BUILD-DEPENDENT: the deployed fa5575f binary (up to
# the 2026-11-03 fixes, erraudit#12/#13/#14) analyzes the root module only,
# REJECTS --modules on lint, and its banner misleadingly hints
# "--modules=all" — run nested modules per-root (the prerelease 6b step;
# correct on both builds). HEAD builds accept --modules (default all) and
# analyze nested modules by default; after the deployment refresh the
# per-root runs become redundant but stay harmless. The
# advisory count collapsed from 49 to 1 because 119791b stopped flagging
# `errors.Is` sites whose target is a load-bearing concrete sentinel — a tool
# change, not a code change; the ledger is re-derived per tool build, never
# carried forward by arithmetic. (Prior 49-advisory deltas: +3 pool-contract
# matches e8e41fc/7f4b3f1, +2 Burst/retry matches.) Delta ledger: 45 at 02:42 → 50 at
# 3ebc428 06:16 = +4 language-middleware sentinels + errTrustedProxyCIDRInvalid
# (2539ab1) → 51 at 1c6809a = +errKeyedBurstTooLarge (ab90d9f) → 53 on
# 2026-10-25 = +errServerListenerNil/+errServerListenerConsumed (issue #41,
# hint-only: both are returned directly, no With*/clone call sites).
# server_timing clean; endpoints clean too (2026-11-06 at module creation: all
# three modes exit 0 — plain stdlib errors.New sentinels with concrete types, no
# errorfamily, no legacy patterns, so even the advisory lane is empty).
# BUILD CHANGE 2026-11-28 (erraudit cb96501): the same stdlib_constructor
# --enforce-go-error-family gate now flags EVERY package the walk reaches —
# endpoints (22 findings) and scripts/ (4) — although the flag's documented
# precondition ("use when the project enforces go-error-family") does not hold
# in either: both are deliberately errorfamily-free (endpoints is the
# zero-dependency module; scripts/ are standalone dev tools with zero
# consumers). The gates are scoped, not the code: the root run uses
# --modules none --exclude scripts, and the endpoints per-root run drops the
# enforce flag (adopting errorfamily there is a deliberate API decision, never
# a lint fix). The scripts/ findings join the policy-rejected list; re-derive
# this ledger after any erraudit build change, and never edit code to silence
# a gate whose precondition is false.
# The load-bearing `*errorfamily.Error` sentinels — do NOT migrate;
# declaring `var errX error` breaks WithContext/WithCause call sites.
# The 17 "declare it as the error interface" hints are ALSO rejected, and the
# proof is `ErrCSRFInvalid`: its only method call site is
# `ErrCSRFInvalid.WithContext("path", "/login")` in example_test.go:859, which
# the tool's load-bearing analysis misses because that analysis reads non-test
# files only. 15 of the 17 have no method call site today and are hinted purely
# for legacy_is noise reduction, which errorfamily's code+family `Is` semantics
# already handle. ACTOR (P05 verdict, 2026-10-23; corrected 2026-10-25): the
# sweep has TWO actors — agents applying a FLEET rule (BuildFlow
# docs/GOTCHAS.md #125: "sentinel variables MUST be declared as the error
# interface type") AND buildflow's own erraudit step, whose fix phase applies
# every SuggestedFix in-process. Both are wrong here because these sentinels
# are load-bearing. KEEP EVERY CONCRETE SENTINEL; the upstream corrections
# (erraudit hint vs test-file call sites, GOTCHAS #125's blanket wording) are
# owner-gated cross-repo items, not silent edits.
# RECURRENCE ×4 (2026-10-24): an automated sweep re-landed the annotations
# twice after deliberate reverts (28681f2 → e6431ce, a6e0a12 → 0ae65b9),
# leaving master red and pushed for 8 days, and AGAIN after the guards: commit
# 072e6db (08:19) applied all 15 erraudit rewrite hints at once, compile-broke
# `ErrCSRFInvalid.WithContext` (example_test.go:859) and sat red AND pushed for
# ≈3¾ hours (08:19 → 12:04 revert) — a doc-only commit failed the same CI,
# proving every push inherited the broken tree until the audit landed.
# RECURRENCE ×5 (2026-10-25, mechanism IDENTIFIED): the sweeper is buildflow
# itself — `buildflow --fix`'s erraudit repair node applies every SuggestedFix
# in-process (erraudit_sdk.go; no type filter, flag, or env knob), re-landing
# all 17 hints mid-run and compile-breaking example_test.go:927 (the
# coverage/test steps then fail on the broken tree). STOPGAP LANDED:
# `.buildflow.yml` skip_steps erraudit (go-auto-upgrade pattern); the REAL
# gates are unaffected (prerelease-check.sh step 6 runs legacy_as +
# stdlib_constructor, exit 0 required). Re-enable when erraudit stops
# emitting SuggestedFixes for load-bearing sentinels. Guards fire at TEST
# time and cannot stop a fix step that runs before them;
# scripts/pre-sweep-check.sh stays the stopgap for the AGENT actor
# (072e6db^ restore kept that commit's legitimate go.mod/flake.lock bumps).
# RECURRENCE ×6 (2026-11-14): a fleet-sweep actor applied all 17 hints AND
# deleted .buildflow.yml in one owner-instructed commit (850b3e5, message
# records the warning but obeyed "commit everything without fixing"), leaving
# master red AND pushed; buildflow full then failed test-race + govalid ×2 on
# the compile break. Restored the 17 declarations (sed + nix fmt) and the yml
# verbatim; guards + lint + -race green. LESSON: "commit everything" overrides
# MUST NOT outrank the compile gate — the sweep commit message itself carries
# the warning; if a requested state compile-breaks, commit it but flag the
# restore as the immediate next action, do not leave the tree red silently.
# MECHANICAL GUARDS (all three modules):
# `sentinels_type_test.go` parses the package and fails any err*/Err* var
# declared with an explicit `error` type (2026-10-23, commit 9aa4178; extended
# the same day with a record-reporter self-test that proves the detector is not
# vacuous, and mirrored into `server_timing/sentinels_type_test.go` and
# `endpoints/sentinels_type_test.go` because the sweep class is not root-only).
# scripts/pre-sweep-check.sh runs the guards plus build+vet for all three
# modules, and prerelease-check.sh step 4a names them explicitly;
# extend the guards, never hand-repair an annotation.
# Verdict history: docs/status/archived/2026-09-11_10-03 and archived/
# 2026-09-11_13-49 (also the `_ =` honest-silence discards and the scripts/
# exemptions; the 2 `enforce_generic_return` scripts/ advisories are
# policy-rejected 2026-10-11 — standalone dev tools, idiomatic wrapped/sentinel
# returns, zero consumers).
# Upstream tool bugs filed 2026-10-10: LarsArtmann/erraudit#10 (the
# rewrite hint does not compile for the 29 cloned sentinels), #11 (the
# legacy_is guard misses unexported err* sentinels — cause of the ~44).
# GOEXPERIMENT=jsonv2 prefix dropped 2026-10-09: json/v2 is standard in Go 1.27.
erraudit lint ./... --max
erraudit lint ./... --type legacy_as
erraudit lint ./... --modules none --exclude scripts --type stdlib_constructor --enforce-go-error-family

# Real gates in the nested modules (erraudit lint is root-only; verified exit 0
# across all six gate×module runs 2026-11-06):
(cd endpoints && erraudit lint ./... --type legacy_as && erraudit lint ./... --type stdlib_constructor)
(cd server_timing && erraudit lint ./... --type legacy_as && erraudit lint ./... --type stdlib_constructor --enforce-go-error-family)

# server_timing sub-module (run from server_timing/)
cd server_timing && go test -race ./... && golangci-lint run

# endpoints sub-module (run from endpoints/)
cd endpoints && go test -race ./... && golangci-lint run

# Documented 3s×5 benchmark protocol (see docs/benchmarks.md; the flake app
# covers ONLY the root module — run httpspec/ and server_timing/ in-module)
nix run .#bench

# Clone-detection baseline (see Accepted Code Duplication below). Canonical form
# is COMBINED mode (owner ruling 2026-10-24): one shared type-check feeds both
# the type-aware pass and the type-erased generics pass (ADR-0026). Expected
# (baseline 2026-11-06, after the endpoints module landed):
# -t 2 shows only the q-value family fragments (root compression_qvalue.go ↔
# endpoints/qvalue.go, plus the trim/trimOWS helper ↔ endpoints/negotiate.go);
# -t 1 adds the two long-standing pairs — anything NEW in either lane, or ANY
# generics candidate, is a finding. Record the
# generics-lane verdict with each re-measurement. Baseline stays prose (owner
# ruled against an enforcement gate, 2026-10-24).
# Tool pin: the flake's art-dupl pin and the stamp above name the SAME commit
# (93432fd910fb; combined mode only exists from 0.9.x on, so the old
# 0.7.0-81ce00b pin could not reproduce this ledger). Bump pin + stamp together.
# The package sets doCheck = false: upstream's own config tests fail under Go
# 1.27 json/v2 (json.Marshal refuses time.Duration), a fix that lives only on an
# unpushed fork HEAD. The nix-built binary reports version "dev" (buildGoModule
# disables VCS stamping); identify it by the pinned rev, not --version.
art-dupl --sort total-tokens -t 1 --type-aware --suggest-generics .
art-dupl --sort total-tokens -t 2 --type-aware --suggest-generics .

# Q-value parser parity oracle (the accepted root↔endpoints parser clone).
# Both modules' tests assert testdata/qvalue-corpus.txt — the root file is
# canonical, endpoints/testdata/ holds a byte-identical mirror (a nested module
# is excluded from the root module zip). Parser change and corpus change ship
# together, and art-dupl is re-measured in the same change.
./scripts/check-qvalue-corpus-sync.sh
go test -run TestParseQValue_Corpus . && (cd endpoints && go test -run TestParseQValue_Corpus .)

# Release: scripts/prerelease-check.sh automates the gates; runbook is
# docs/RELEASE.md. CHANGELOG [version] sections freeze at the tag.

# Workflow policy vet (adopted 2026-11-02; schemas + rationale live ONLY in
# the fleet sibling ~/projects/cue-policy — consumer repos carry no copies).
# cue pin: nixpkgs#cue 0.17.1 locally, go install cuelang.org/go/cmd/cue@v0.17.1
# in CI; the CI job (ci.yml policy-vet) pins the POLICY CHECKOUT by commit SHA,
# so schema changes need deliberate SHA bumps there. cue rejects non-canonical
# path arguments — pass the relative ../cue-policy, never the absolute path.
# API-compat floor (the apidiff gate, enforced by prerelease gate 3b + ci.yml):
GOWORK=off go run golang.org/x/exp/cmd/apidiff@v0.0.0-20261014143641-f0251eb4aa3e -m -incompatible apidiff/httputil.export.zip .
cd server_timing && GOWORK=off go run golang.org/x/exp/cmd/apidiff@v0.0.0-20261014143641-f0251eb4aa3e -m -incompatible ../apidiff/server_timing.export.zip .
cd endpoints && GOWORK=off go run golang.org/x/exp/cmd/apidiff@v0.0.0-20261014143641-f0251eb4aa3e -m -incompatible ../apidiff/endpoints.export.zip .
# Regenerate baselines ONLY in a release commit (apidiff/README.md has the ritual).
# Workflow policy (fails the CI gate on pin-format/allowlist/permission drift):
cue vet -d '#ReleaseWorkflow' ../cue-policy .github/workflows/release.yml
cue vet -d '#CIWorkflow' ../cue-policy .github/workflows/ci.yml
cue vet -d '#CIWorkflow' ../cue-policy .github/workflows/nightly-fuzz.yml
```

**Go 1.27 notes (changelog review 2026-10-09; json/v2 gotcha added 2026-10-15):** json/v2 is standard (the erraudit flag prefix was dropped); **`json.Marshal` now REJECTS invalid UTF-8 where v1 coerced to U+FFFD** — version-semantic (depends on the consuming module's `go` directive), bit the `FuzzCSRFTokenHTMLFormatters` smoke run (`CSRFTokenHXHeaders` fails closed to `""`); every `json.Marshal` over externally-influenced strings needs a verdict (the 2026-10-15 fleet audit lives in docs/status/2026-10-15_08-20_jsonv2-marshal-fleet-audit.md); vet's new printf `%w`-pointer check is clean here; the gofmt alignment change caused no drift; compress/flate output changed (round-trip fuzz invariants are robust to it); net/http gained `Server.MaxHeaderValueCount` (NOT reachable through the `Server` wrapper — `ServerConfig` exposes no raw-server override; documented as a pass-through boundary in README). **Toolchain security note (2026-11-14):** all three workflow `GOTOOLCHAIN` pins moved to go1.27.4 for GO-2026-6859 / CVE-2026-97054 (HTTP/1 crash via MaxBytesReader header race — this repo ships `http.MaxBytesReader` at maxbodysize.go:66); the CI pins were smoke-tested locally (`GOTOOLCHAIN=go1.27.4` build + race tests + a 15s fuzz pass, all green). The local nixpkgs-provided toolchain still reads go1.27.3 because go1.27.4 has NOT landed in nixpkgs yet: `nix flake update nixpkgs --refresh` (2026-11-14) proved the locked rev d4f25a3 IS the current gated nixos-unstable HEAD and `nix eval` shows go_1_27 = 1.27.3 at both the locked rev and the registry head — no vendorHash churn is possible until upstream packages it. Re-run `nix flake update nixpkgs` (expect a real rev change first) + `buildflow -s nix-hash-fix --fix` once nixpkgs ships 1.27.4; until then local govulncheck keeps flagging GO-2026-6859 (CI is protected by the pins).

**`go test -count=1` does NOT detect data races.** Only `go test -race` catches shared-state access between goroutines. After writing or modifying ANY test with `t.Parallel()`, shared fixtures, or closures over mutable state, run `go test -race -count=10 ./...` (a 2026-08-05 race passed `count=1` clean but failed 60% of `-race` runs — `cors_ratelimit_specs_test.go:138`).

`golangci-lint run` is the authoritative quality gate — it's configured with ~70 linters (see `.golangci.yml`). `go vet` alone is insufficient.

- Plain `buildflow` is the canonical gate (`--dry-run --verbose` first); never overlap two
  full BuildFlow runs (SQLITE_BUSY on every checkpoint).

### Auto-Git-Commit Daemon

An auto-git-commit daemon commits continuously; unexpected commits are expected, and inferred messages may be generic. For deliberate commits, run `git commit` explicitly with `--no-verify` when the pre-commit hook is unavailable (e.g., `dprint` missing). Interplay with BuildFlow: the daemon sweeps edits into heuristic commits within ~a minute, so an explicit `git commit` right after editing often finds "nothing to commit"; consolidate with `git reset --soft <last-pushed>` + one deliberate commit ONLY when every unpushed commit is verifiably yours (check file lists first — a parallel writer in the same window means their work rides the same daemon commits and the push must wait for their quiescence). Consequence: git-log co-change analysis is unreliable here — the daemon batches unrelated files into single commits, so use dependency graphs, not "changed together" evidence. The red-master class this causes (the daemon commits non-compiling intermediates; 2026-10-14 incident) has a build-gate proposal pending an owner ruling: [docs/planning/2026-10-15_02-35_daemon-presweep-build-gate-proposal.md](docs/planning/2026-10-15_02-35_daemon-presweep-build-gate-proposal.md).

**Parallel-writer protocol (2026-09-23 restore-war lesson):** parallel agent sessions run in this fleet; "vanished files" can be another writer's deliberate removal. Before restoring anything, `git log --format='%h %s' -10` and scan for NON-heuristic messages touching that path (reasoned message = deliberate act; `chore: auto-commit N file(s)` = the daemon). Deletions get an immediate deliberate commit (the daemon resurrects deleted paths); version-directive downgrades contradicting a dependency's `go` requirement are daemon casualties — verify against the tag and restore. Never cite daemon heuristic commits in external artifacts — reference CHANGELOG sections, tags, or deliberate commits. **Stale-lock corollary (T22 forensics, 2026-10-15):** a daemon killed mid-sweep leaves `.git/index.lock`, and its `conflict_strategy: abort` then silently skips EVERY cycle against its own stale lock — a multi-hour heuristic-commit gap means the daemon is locked out, not idle. After removing a stale lock, expect a catch-up burst; the interrupted operation is a staging pass (self-healed by the next sweep), and `git fsck` dangling commits from before the incident are unrelated. Daemon push behavior is config-controlled (`auto_push` flipped true→false during 2026-10-15) — never assume either way; check `git status -sb` before deep work.

### Next-Up List Hygiene (2026-11-14 lesson, from 01-58 §e.2)

Verify a next-up item's premise with one grep/read before writing it into a report's §f list: the §f.16 worry ("server_timing's Push would be silently dropped today") was disproven by a single grep — the delegation and three tests already existed, and the wasted todo cost a strike cycle. A 30-second check at list-writing time beats a wasted item at execution time.

### Session-Tail Discipline (recurring lesson: 2026-10-09 ×2)

Before declaring a session done: confirm the last commit is pushed (`git log origin/master..master` empty), CI green on that exact head, and the tree clean. The tail is where daemon/parallel-writer races bite (the 2026-10-09 unpushed-annotation and unwatched-tail-commit incidents). Never pipe release-critical commands through filters that eat errors or exit codes — redirect to a file and read `$?` from the command, not the pipe.

### Doc-Freshness Cadence

Living docs (`TODO_LIST.md`, `FEATURES.md`, `ROADMAP.md`, `CHANGELOG.md`) are verified via the `docs-health` skill before each version tag and at least monthly. Historical `docs/status/` reports get inline `~~item~~ done at <hash>` annotations when read; fully-resolved reports move to `<dir>/archived/` via `git mv` (`a)` FULLY DONE tables, `d)`/`e)` sections, and session timelines are historical records and are never struck). Check-rows (`[x]`) in FULLY-DONE tables are exempt from the `~~` annotation convention — they are already terminal markers. The archived-completeness gate (`grep -rLn '~~'` must print nothing) applies to `.md` files only — two archived `.html` reports are rendered twins of annotated `.md` siblings in the same directory and need no separate annotation. Files referenced by living docs stay in place. Struck-done TODO_LIST items are deleted at each docs-health rebuild (completed work lives in CHANGELOG), not accumulated.

### BuildFlow Pipeline

`buildflow` (source: `~/projects/BuildFlow`) orchestrates the quality pipeline. `dev` is a build MODE, not a command: full run is `buildflow --build-mode dev`; `buildflow --dry-run` previews (including `skip_steps`); `buildflow -s <step>` runs ONE step — multiple `-s` flags do NOT accumulate (last one wins). Detect-only tools (markdown-lint, lychee, branching-flow, erraudit, go-structure-linter, gomod-check) never fail the run unless `--fail-on-findings`. A full `--build-mode dev` run is expected to exit non-zero on the findings gate (the documented policy-rejected residuals below); treat only NEW finding classes or failed fixable steps as breakage.

- **`.buildflow.yml`** skips `go-auto-upgrade`: its suggestions require `samber/lo`, which the depguard allowlist bans (see Allowed Dependencies).
- **`.markdownlint.json`** disables MD001/009/010/012/013/022/024/026/028/029/031/034/036/037/040/051 — each disabled rule's findings were located and judged individually. Tool quirks: markdownlint-cli JSON output only appears with stderr merged (`-j '**/*.md' 2>&1`); lychee needs `--exclude-path vendor`.
- **Buildflow delivery (rewritten 2026-10-10):** the binary ships via `~/.nix-profile/bin/buildflow` → nix store (home-manager activation); the old `~/.local/bin` plain-copy trap is gone. Freshness check stays: `buildflow --version` must match `git -C ~/projects/BuildFlow rev-parse --short HEAD` — a mismatch means the store build predates the repo (rebuild/deploy BuildFlow's flake; `buildflow doctor` still flags staleness as `env/binary-freshness`).
- **No `vendor/` directory (removed 2026-09-11, owner decision):** the module cache is canonical for workspace AND `GOWORK=off` builds (both verified); `.gitignore` still lists `vendor/`; full runs auto-skip the vendor steps, and `buildflow -s go-mod-vendor` exits 69 ("no tools matched") — expected, don't. Vendoring-reintroduction pitfalls (modules.txt `## explicit; go <ver>` markers vs the gomod-check parser, `go work vendor` omitting replace-markers) are recorded in docs/status/archived/2026-09-11_13-49.
- **Result-cache gotcha:** deleting an untracked directory does NOT invalidate buildflow's result cache (keys cover tracked files only; findings replay for the 7-day TTL). Purge surgically: `nix shell nixpkgs#sqlite -c sqlite3 ~/.cache/buildflow/buildflow.db "DELETE FROM result_cache WHERE value LIKE '%<finding text>%';"`.
- **Ghost-module enumeration (2026-09-23):** after deleting a module directory, the golangci step can still enumerate and LINT it (stale workspace snapshot; `BUILDFLOW_NO_RESULT_CACHE=1` doesn't help) — confirm the directory is really gone (`ls`), then re-run; a lint failure naming a nonexistent path means the tree, not the cache, is the problem.
- **Sandboxed treefmt vs toolchain download (2026-09-23):** `nix flake check`'s treefmt gate fails with `go: download go1.27.1: ... connection refused` after a go-directive bump — nixpkgs goimports shells out to `go` and the sandbox has no network. Fixed in `flake.nix` by wrapping goimports with `GOTOOLCHAIN=local` + `go_1_27` and a TMPDIR GOCACHE fallback; the same pattern applies to ANY go toolchain call in a sandboxed check after a directive bump.
- **Snapshot before `--fix`:** `git status --short > /tmp/pre-buildflow.txt` before any `buildflow … --fix` step — with a foreign writer in the same window, attribution becomes guesswork (2026-09-23 misattribution incident). The rule extends to ANY multi-step lint/fmt interaction, not just buildflow: this repo runs parallel sessions plus the auto-commit daemon, so check `git status --short` before and after formatter passes on shared files (2026-10-10: a formatter×nolint fight was attributed three times before the snapshot discipline stuck).
- **The go-directive "downgrade" in buildflow format/fix runs is policy, not a bug (resolved 2026-10-15):** format mode = fast build-mode + AutoFix, and the go.mod/go.work directive surface is owned by `go-version-auto-configure`'s floor-safe patch strips — the same strip class that was an incident on 2026-09-23 became fleet policy on 2026-10-03 (go-etag v0.6.1 de-poisoning cascade: a patch-form floor re-poisons consumers through MVS; this repo's directives are deliberately minor-form `go 1.27`). Repos that must keep a patch floor opt out with the `honor-the-pin` knob (shipped 2026-10-14, honored fleet-wide by go-mod-normalize). Do NOT re-file the old downgrade issue or "repair" a minor-form directive back to patch form. Related casualty: a mid-cycle `go mod tidy` in a repo whose HEAD is unpushed zeroes internal requires to `v0.0.0-00010101000000-000000000000` (found in BuildFlow 2026-10-15) — restore from HEAD, never commit that state.
- **BuildFlow pins no lint-tool version** (verified 2026-10-15: CI installs golangci-lint @latest, flake has no golangci input) — fleet lint-version pins live in each repo's CI workflow (go-etag bumped v2.13.2→v2.14.0 that day; the config owner golangci-lint-auto-configure was already v2.14.0). Don't look for a fleet pin dial inside BuildFlow.
- **Residual detect-only findings are policy-rejected, not debt:** erraudit `_ =` "honest silence" discards (canonical verdict: the Commands erraudit block above), go-structure-linter (flat root package deliberate; its "compiled binary in git" claim is false), flake-meta-checker (project flake ships without a nixpkgs-style `meta` on purpose), jscpd (the root/`server_timing`/`endpoints` `.golangci.yml` triple is three per-module configs that must each be complete — YAML anchors cannot cross files), securitymd (fleet-wired 2026-10-08; its "Security Practices" section rule is satisfied in this repo — 2026-10-10; `missing-file` only trips repos without a SECURITY.md), ALL branching-flow sections (row-level census + per-class verdicts: docs/architecture-reference.md "Branching-flow residual baseline" + docs/review/lint/branching-flow-baseline-2026-10-10.md; re-run and diff — anything NEW is a finding), and BuildFlow's `go-file-too-large` rule (350-line budget, landed 2026-11-10): 36 findings, overwhelmingly test files plus deliberately-flat root files (`csrf.go`, `language.go`, `errors.go`, `server.go`) — this repo's one-file-per-middleware doctrine with standalone no-table tests and comprehensive examples is the structure, not an accident; policy-reject recorded 2026-11-14, owner may override by naming specific files worth splitting. These are the expected composition of the dev-mode findings gate's error count; anything outside these classes is NEW and needs triage. Do not bulk-fix without re-reading the decision docs.

## Architecture

Three Go modules in a workspace (`go.work`): the root `httputil` module (flat package with middleware + server lifecycle, and the `httputil/httpspec` subpackage for reusable HTTP behavior specs), the `httputil/server_timing` sub-module (W3C Server-Timing instrumentation, stdlib-only, zero external deps), and the `httputil/endpoints` sub-module (package `endpoints`: self-describing route registration — a `Registry` mounts handlers on an `*http.ServeMux` AND records them in one declaration — plus a content-negotiated `GET /endpoints` JSON/HTML listing; stdlib-only, zero external deps; released as `endpoints/v0.1.0` 2026-11-06, pre-1.0 iteration tier). The root module has four external dependencies: `github.com/larsartmann/go-error-family`, `golang.org/x/time`, `github.com/justinas/nosurf`, and `github.com/larsartmann/go-etag` (the `ETag()` passthrough adapter was removed in v1.1.0; the dependency remains for its error-code registration). Go 1.27+.

### CHANGELOG Freeze Policy

Once a version tag is created, the corresponding `[version]` section in `CHANGELOG.md` is **frozen** — immutable history; corrections for released work go in `[Unreleased]`. **Release mechanics live in RELEASE.md:** every version heading needs a trailing `[X.Y.Z]:` compare-link definition with `[Unreleased]:` retargeted at tag time (CI's changelog-link check enforces it — the v1.1.0 tag shipped red on it); master + ALL tags push in ONE `git push` (RELEASE.md step 12 — sequential pushes are how v1.1.0 AND v1.4.2 shipped red); and the Release workflow's `GO_VERSION`/`GOLANGCI_LINT_VERSION` pins are frozen at the tag (RELEASE.md gate 6.6 — golangci-lint forces `GOTOOLCHAIN=local`, so only exact setup-go pins reach it; bump it together with the Go patch).

### Tag Immutability (owner directive 2026-09-11: "We never retag!")

Tags are never deleted or re-cut — not even when the tag predates code its own changelog documents. Drift between a pushed tag and its frozen changelog section ships as a patch release with a correction-of-record note (the `v1.0.1` pattern). Re-cutting would break every consumer that pinned or cached the tag.

### Why the Root Package Is Flat (Deliberate, Not Debt)

One flat root package by decision (user-confirmed 2026-08-05, re-affirmed 2026-08-30): for a middleware library where everything shares one signature, a single import path (`httputil.CORS()`) beats fragmented namespaces; compression cannot be a public sub-package anyway (root-symbol cycle). Deferred: `internal/` extraction until post-v1.0 or ~50 non-test files. Analysis: `docs/modularization/2026-08-05_DECISION.html`.

**Code map:** the file-by-file export tables for the root package, the `httpspec` subpackage, and the `server_timing` + `endpoints` sub-modules live in [docs/architecture-reference.md](docs/architecture-reference.md) — refresh that page whenever files or exports change; do not re-grow tables here.

### `httpspec` subpackage

Reusable BDD-style HTTP behavior specifications. Point `httpspec.Run(t, handler)` at any `http.Handler` to validate standard HTTP conventions via parallel subtests with human-readable names.

**Middleware pattern:** All middleware is `func(http.Handler) http.Handler` (aliased as `Middleware` in `recorder.go`). `Chain()` and `Compose()` apply middlewares in declaration order (first = outermost); `Compose()` bundles them into one reusable `Middleware`. `MiddlewareStack` adds names, duplicate prevention, and opt-in ordering validation (`Validate()`: Recovery outermost when present; `Build()` does NOT auto-validate); `MiddlewareStack.Middleware()` nests the whole stack as one middleware.

The `server_timing` sub-module is a separate Go module (`github.com/larsartmann/httputil/server_timing`, package `servertiming`), stdlib-only with zero external deps, linked locally via `go.work` only — the root `go.mod` requires the published `server_timing` tag from the module proxy and must NEVER carry a filesystem `replace` for it (v1.6.0 shipped one and `go doc @v1.6.0` refuses the module for it; issue #43, fixed in v1.7.0). `ServerTimingMiddleware` injects `*servertiming.ServerTiming` via context; `servertiming.WrapServerTiming(w, r)` wraps manually; header values are CRLF-sanitized.

The `endpoints` sub-module is the same shape: a separate Go module (`github.com/larsartmann/httputil/endpoints`, package `endpoints`), stdlib-only with zero external deps, linked via `go.work` only, released as `endpoints/v0.1.0` (2026-11-06) and `endpoints/v0.2.0` (2026-11-28, coordinated with root `v1.9.1`) — the pre-1.0 iteration tier, 0.x semantics: breaking changes ship as minor bumps. The root `go.mod` does not require it (nothing in the root module imports it; if that ever changes it must be a proxy requirement from the published tag, NEVER a filesystem `replace` — the issue #43 poisoning class). Wiring errors are values, never panics (`ServeMux` panics from rejected patterns are translated via `muxRejectedError`; nil mux/handler, empty pattern, and non-UTF-8 pattern/summary are rejected at registration). `HandleNested` (issue #50, released in `endpoints/v0.2.0`) extends the one-declaration promise to a handler that owns its own route table: it mounts the subtree ONCE and records the child's child-relative manifest joined to the mount path (`/dashboard/` + `/-/versionz` → `/dashboard/-/versionz`; a child root `/` → `/dashboard/{$}`), publishing mount + manifest as ONE atomic snapshot. Manifest rows are validated before anything is mounted (`errMountNotSubtree` for a mount path not ending in `/`, `errChildPatternEmpty`, `errChildPatternNotRelative`, UTF-8 checks, `errNestedRouteDuplicate` via normalized `Route.key()` — method-in-pattern rows and method-in-`Method` rows compare equal, host-scoped patterns deliberately do not), and child patterns are never mounted, so consumers can still override individual child routes on the parent mux. Negotiation between JSON (default) and HTML is lenient-never-406 with `Vary: Accept` + `Cache-Control: no-store`; multiple Accept header lines are combined into one field value before parsing (RFC 9110 § 5.3, `combinedAccept`, pinned by the three `TestHandler_MultipleAcceptLines_*` tests); non-GET/HEAD gets 405 + `Allow`. The q-value parser is a deliberate clone of root `compression_qvalue.go` — Accepted Code Duplication below carries the sync duty, which is now mechanical: `endpoints/testdata/qvalue-corpus.txt` is a byte-identical mirror of the root corpus, both modules' `TestParseQValue_Corpus` assert it, and `scripts/check-qvalue-corpus-sync.sh` fails the gate on drift.

### Observability Lane — OTEL Ruling (2026-10-23)

**Two lanes, one owner each. Do not duplicate either in the other's repo.**

- **SDK/provider lane = `go-appkit/otel`** (`~/projects/go-appkit/otel`, import alias `appkitotel`): `Setup()` (OTLP exporter, sampler, resource), `Middleware()` (an `otelhttp` bridge that no-ops until `Setup` runs), `Recovery(logger)` recording `exception.*` span events, an instrumented `Transport`, `correlation_id` baggage, dashboards. It depends on `net/http` and OpenTelemetry, never on httputil internals.
- **Library/hooks lane = httputil (this repo)**: zero OTEL dependency, ever. This repo guarantees interop: `Middleware` is a type alias so `otelhttp.NewMiddleware` composes anywhere, every request-forking middleware writes `r.Pattern` back (`requestid.go`, `csrf.go`, `nonce.go`, `context.go`, `timeout.go`, `server_timing/server_timing.go`), writer wrappers preserve `Flusher`/`Hijacker`/`Pusher`, and `RecoveryConfig.OnPanic` is the nil-default bridge for exception events. The consumer guide is [docs/integrations/otel.md](docs/integrations/otel.md).

**Recorded non-goal:** an `httputil/otel` sub-module. It would be a split brain with `go-appkit/otel`, violates the reusable-library rule ("hooks, never a telemetry dependency"), and is gated by the unresolved go.work membership question. Revisit only if go-appkit/otel is proven insufficient for a real consumer and the owner rules on the sub-module policy.

## Error Model

Every error the package produces is classified via `go-error-family` and typed through the `Code`/`Domain` model in `code.go`:

- **`Code`** (`type Code string`, e.g. `cors.max_age_negative`) — machine-readable identity. Constructor methods (`code.Rejection(msg)`, `code.WrapTransient(cause, msg)`, ...) return `*errorfamily.Error`.
- **`Domain`** — the code prefix before the first dot (`cors`, `server`, `compression`, `decompression`, `ratelimit`, `stack`, `maxbodysize`, `requestid`, `security`, `metrics`, `nonce`, `http`, `csrf`). By component, not lifecycle — `Family` encodes lifecycle.
- **`DomainOf(err)` / `InDomain(err, domain)`** — hierarchy queries via `errors.AsType[errorfamily.Coded]` (Go 1.26 generic).
- **Sentinels**: package-level `err*` vars built from `Code` constructors. `errors.Is` matches by code+family (errorfamily `Is` semantics), so `WithContext`/`WithCause` clones still match their sentinel.
- **Exported `ErrCode*` string constants stay untyped** for backward compatibility; internal construction uses typed mirrors (`codeWriteFailed = Code(ErrCodeWriteFailed)`). Do NOT create parallel exported `Code` aliases.
- **Config errors are `Rejection`** (fix the config, never retry); runtime write/hijack failures are `Transient`; shutdown and pool-contract violations are `Infrastructure`; corrupt compressed bodies are `Corruption`. Legacy CSRF config codes stay `Infrastructure` with `WithCause(ErrCSRFConfig)` chaining for backward compatibility, and use the historical underscore spelling (`csrf_samesite_insecure`, no dot).
- **Message templates**: `errors.go` holds an `errorTemplates` map (what/why/fix/wayOut per code, `{key}` placeholders from context). `errors_templates_test.go` asserts completeness — when adding a code, add it to the map, the list, and the domain test, then sweep the doc side in the same change: FEATURES.md inventory, docs/v1-stability.md, and the README/architecture-reference classification tables.

Per-source error codes, families, retryability, and triggers: [docs/architecture-reference.md](docs/architecture-reference.md) Error Classification section. Classified errors implement `Coded`, `Classified`, `Contextual`, `Retryable`; use `errorfamily.Classify(err)` for retry decisions and `httputil.InDomain(err, domain)` to route by component; sentinels live next to their validators.

## Non-Obvious Behaviors

- **`Start`/`StartTLS` clear listener state before delivering a Serve error** — `clearListener()` and `started.Store(false)` run before the error is sent to the returned channel, so receiving an error implies (happens-before) `ListenerAddr()` reports not-listening and a retry `Start` is possible. Never move cleanup back into a `defer` after the send: the buffered channel send completes before the defer runs, which re-opens the race caught by `TestServer_StartTLS_ListenerClearedOnCertFailure` (2026-09-11).
- **`Server.Start`/`StartTLS` are single-shot** — a second call returns `server.already_started` (Rejection, `errServerAlreadyStarted`) instead of binding an untracked orphan listener; the guard is an `atomic.Bool` CAS, and both the started flag and the listener are cleared when Serve/ServeTLS returns or fails, so a retried `Start` is legal. `ListenerAddr()` reports `(nil, false)` whenever the server is not currently listening (never started, failed to bind, or shut down).
- **`NewServerListener(ln, cfg, handler)` is the caller-bound-listener seam (issue #41)** — `Start`/`StartTLS` serve the injected listener and NEVER bind; `cfg.Addr` is overwritten from `ln.Addr()` (the bound listener is the authority — a hand-set Addr is ignored), and `ListenerAddr()` reports the injected listener from CONSTRUCTION (pre-Start truthfulness for post-bind startup hooks). Single-serve by ownership: `net/http`'s Serve closes the listener when serving ends, so a retried start after the first serve finished returns `server.listener_consumed` (the `consumed` atomic is stored BEFORE `started.Store(false)`, so a CAS-winning retry always observes it — do not reorder); retry-rebind is only legal for `NewServer` servers. Nil listener → `server.listener_nil`, and a construction error leaves the caller's listener untouched. Any `net.Listener` works (unix sockets, socket-activation fds).
- **`Shutdown` before `Start` is a no-op returning nil (both server kinds, 2026-10-25)** — it must NOT reach `net/http`: stdlib marks the embedded `http.Server` inShutdown on ANY `Shutdown` call, and a later `Serve` then returns `ErrServerClosed` instantly and SILENTLY (no serve, no error on the channel — the pre-fix bug for `NewServer` servers too). The `!srv.started.Load()` early return in `Shutdown` is load-bearing; `TestServerShutdownBeforeStart_IsNoOpAndStartStillServes` (both variants) is mutation-probed against its removal. The consumed-store ordering note above is defensive polish whose nanosecond window is untestable without seams — the pinned observable contract is the consumed-CHECK (removing it fails two tests, incl. the 16-goroutine `TestServerListener_ConcurrentStarts_ExactlyOneServesAndRetriesAreClassified`).
- **`ResponseRecorder.Status()` returns `0`** (not `200`) when `WriteHeader` hasn't been called. Check `WroteHeader()` to distinguish "no status set" from "status was actually 0".
- **`ResponseRecorder` and `responseWrapper` always satisfy `http.Pusher`** (issue #47) — `Push` delegates via `pushDelegate`: classified `http.push_unsupported` (Infrastructure) when the underlying writer lacks `http.Pusher`, `http.push_failed` (Transient, cause preserved) when the push fails. The compression wrapper inherits the same delegation, so HTTP/2 server push survives `Compression`.
- **`ResponseRecorder` is transparent to `http.ResponseController`; the compression writer deliberately is not** (issue #51) — `ResponseRecorder.Unwrap()` exposes the wrapped writer, so the controller's `SetReadDeadline`/`SetWriteDeadline`/`EnableFullDuplex` reach it (a recorder chain is walked link by link), and `ResponseRecorder.FlushError()` reports a failed flush as `http.flush_failed` (Transient) or `http.flush_unsupported` (Infrastructure, cause `http.ErrNotSupported`). Two facts that read as surprises: (1) `Flush` and `Hijack` were never lost through the recorder — it implements `http.Flusher`/`http.Hijacker`, so the controller matches those before it would ever unwrap; what the missing `Unwrap` cost was the deadline/full-duplex methods plus flush *errors*, because the controller prefers a `FlushError() error` method over `Flush()` and the recorder only had the error-less `Flush()` (the stdlib server writer implements `FlushError`, server.go in go1.27). (2) A `ResponseController(recorder).Flush()` test proves nothing about `Unwrap` — it passes without the method — so the pins use the deadline methods, a nested chain and a real `httptest.Server` (`recorder_test.go`). `compressWriter` gets NO `Unwrap` on purpose: it transforms bytes, so an exposed raw writer lets a handler write around the advertised `Content-Encoding`; pinned by `TestCompression_WrapperStaysOpaqueToResponseController` — do not add `Unwrap` to `responseWrapper` without overturning that decision.
- **`ClientIP` trusts proxy headers blindly** — it does not validate X-Forwarded-For or X-Real-IP. Only safe behind a reverse proxy that strips/overwrites these headers. The gated alternative (`KeyExtractorFromTrustedClientIP`/`TrustedProxySet`, `ratelimit_keyed_trusted.go`) walks XFF right-to-left skipping trusted peers and falls back to the RemoteAddr host; "empty cidrs means loopback-only trust" is a deliberate zero-value substitution (execution-probe pinned — do not "fix" it to no-trust, that silently equals `KeyExtractorFromRemoteAddr`), an invalid CIDR fails construction loudly (`ratelimit.trusted_proxy_cidr_invalid`) because silent loopback-fallback would collapse every client onto the proxy's one bucket. Design: docs/planning/2026-10-10_05-50_trusted-client-ip-extractor-design.md.
- **`Compression` negotiates encodings** per request from `Accept-Encoding` using RFC 7231 q-values and a server priority order (brotli > zstd > gzip > deflate > identity). A missing header (or an empty one) is served uncompressed by default — `CompressionConfig.AbsentEncoding` (zero value `AbsentEncodingIdentity`, issue #4); `AbsentEncodingFirstConfigured` restores the pre-v1.2 behavior of picking the highest-priority configured encoding. Validate rejects unknown policy values (`compression.absent_encoding_invalid`).
- **`Compression` pools writers per encoding**, so gzip and deflate each have their own `sync.Pool` owned by the negotiator (one pool per encoding per `Compression` instance). Custom factories can opt into pooling by implementing `Reset(io.Writer)`.
- **`Compression` short-circuits identity encoding** — when the client requests `identity` (or no encoding is negotiated), the middleware passes the raw `ResponseWriter` through without wrapping. This means `nopCloserWriter`, `nopFlushCloser`, and `passthroughFactory` are only reachable via direct `compressWriter` construction (unit tests), not through the `Compression()` middleware. They are defensive code for the `WriterFactory` contract.
- **`Compression` sniffs Content-Type when the handler left it absent** (issue #49) — every header-commit path (compressed start, plain flush, small-response Close) calls `maybeSniffContentType()` BEFORE `writeHeaderToUnderlying()`, reproducing net/http's `DetectContentType` answer that the self-committed header would otherwise lose (CT-less handlers shipped with NO Content-Type and rendered as plain text under `nosniff`). Guards mirror net/http exactly: explicit CT never overridden, nothing invented for 1xx/204/304 (`bodyAllowedForStatus`), handler-set Content-Encoding suppresses the sniff (net/http issue 31753); the compressed path sniffs BEFORE installing its own `Content-Encoding`, so the type describes the decoded representation.
- **`RequestID` default generator** produces a 16-byte time-ordered ID (Unix seconds + atomic counter + random tail) and amortizes `crypto/rand` syscalls across ~256 IDs via a generation-swapped immutable ring: published generation buffers are never written again (reader copies are race-free), and slot claims are monotonic and generation-stamped, so no slot is drawn twice across refills. Hot path costs one extra atomic pointer load; don't "simplify" it back to a single shared buffer — that reintroduces the copy-vs-refill torn-read race.
- **`CORS` denies unmatched origins by default** — `DefaultCORSConfig()` sets `DenyUnmatched: true`. When `AllowAllOrigins` is false and the origin matches no `AllowedOrigins` entry, no `Access-Control-Allow-Origin` header is sent. Bare `CORSConfig{...}` literals get the zero value (`false`), which falls back to `"*"` — set `DenyUnmatched: true` explicitly or start from `DefaultCORSConfig()`.
- **`CORS` `AllowPrivateNetwork` is preflight-only and opt-in** — when true, only the middleware-generated preflight 204 carries `Access-Control-Allow-Private-Network: true` (Chrome's Private Network Access / Local Network Access check), never on actual requests and never with `OptionsPassthrough`. It is sent unconditionally on the preflight rather than echoed (matching the Chromium-verified dnsblockd consumer implementation — do not "simplify" it into an echo; Chrome-side signal changes would silently break every LNA-gated fetch). Default `false`. **Spec-churn note (2026-09-23):** the header is the PNA draft (on hold); shipping LNA (Chrome 142+) gates via a user permission and ignores this header — the middleware stays as-is (harmless, self-documenting, honored by PNA-era builds), but current-Chrome LNA compliance comes from the permission flow.
- **`Compression` uses `Level` when `WriterFactories` is empty** — `Compression()` builds factories from `cfg.Level` (defaulting to `gzip.DefaultCompression` when Level is 0 — "0 means unset" is the field's one documented meaning; a genuinely uncompressed stream is not expressible via Level). When `WriterFactories` is supplied, it takes precedence and `Level` is ignored — accordingly the Level range check applies only when `WriterFactories` is empty, and the constructor checks the level at its use site (before filling), so configs that set both never get a spurious warning. `DefaultWriterFactoriesForLevel` takes a raw stdlib level where `0` means `gzip.NoCompression`.
- **`CompressionConfig.IncompressibleTypes`** — nil uses `DefaultIncompressibleTypes()` (backward compatible); an empty slice compresses everything (including images/video). Use `DefaultIncompressibleTypes()` to extend rather than replace the list.
- **`TokenBucketLimiter` / `RateLimit()` are removed** (v1.1.0, per the pre-declared deprecation window) — use `KeyedRateLimiterMiddleware` (`ratelimit_keyed.go`) instead; migration guide: [docs/migrating-to-keyed-rate-limiter.md](docs/migrating-to-keyed-rate-limiter.md).
- **`KeyedRateLimiter` uses O(log n) min-heap eviction** — when `MaxKeys` is set, the oldest accessed key is evicted when capacity is reached. Without `MaxKeys`, growth is unbounded. `EvictionTTL` provides lazy time-based eviction. Both can be combined.
- **`KeyedRateLimiterConfig.Now` is the single clock seam** (issue #45) — last-use stamps, TTL eviction, AND token refill all read through it (admission is `AllowN(now, 1)`, not `Allow()`); nil defaults to `time.Now`. A clock that runs backwards is safe (`x/time/rate` clamps to the last event). Refill/eviction tests are deterministic with an injected clock — no real sleeps.
- **`CSRFMiddleware` wraps `justinas/nosurf`** — the CSRF middleware requires the `github.com/justinas/nosurf` dependency (the third external dep). The middleware uses a double-submit cookie pattern. `CSRFConfig.Validate()` enforces secure defaults. HTMX-aware helpers (`CSRFTokenHXHeaders`, `CSRFTokenHTMLMeta`, `CSRFTokenFormField`) expose the token in formats templ/HTMX can consume.
- **`KeyedWindowCounter` is failure counting, not admission** (issue #54, `ratelimit_window.go`) — it sits beside the token-bucket `KeyedRateLimiter` because the two answer different questions ("how many failures so far" vs. "may this request pass"), and it deliberately diverges in four places: keys are plain strings (no `KeyExtractor` — consumers resolve the client address themselves, and bank-sync's two call sites deliberately ignore `X-Forwarded-For`), there is no middleware form (which response counts as a failure is the handler's decision), there is no `TTL` knob (an expired window carries no state, so window expiry is the only expiry, swept lazily when a key next records), and `MaxKeys` evicts the window CLOSEST TO EXPIRY, not the least recently used. Windows are anchored at a key's FIRST RECORDED EVENT (not a wall-clock boundary) and `Record` saturates: a refused event leaves count and window unchanged (a refused event that extended the window would be a sliding window, pinned by `TestKeyedWindowCounter_RefusedRecordDoesNotExtendTheWindow`); the event that uses the last unit is still `Allowed` with `Remaining == 0` — that is the signal a sign-in handler branches on to answer the exhausting attempt with 401 and the next with 429. `Limit` above `math.MaxInt32` is rejected (then logged and clamped) because `Remaining` is an `int`. Both limiters share ONE `evictionHeap` (`ratelimit_keyed.go`) ordered by a `rank time.Time` — last use for the bucket, window expiry for the counter — do not add a second heap; the stale-node guard (`entry.resetAt.Equal(oldest.rank)`) is the same shape as the limiter's. The constructors share `fillRateDefaults`/`clockOrDefault` (`ratelimit_keyed.go`) — "zero means the default" is filled in ONE place, pinned by execution-probe tests on BOTH constructors (`TestNewKeyedRateLimiter_ZeroLimit…`/`…NonPositiveWindow…` had no counterpart before 2026-12-31). The peeks (`Remaining`/`Blocked`) go through `peekWindow`, which COPIES the window into a `windowPeek` snapshot UNDER the read lock — a helper that returned the `*windowEntry` after `RUnlock` raced with `Record`'s `count++` (introduced and removed 2026-12-31 during the clone extraction; `go test -race -count=1` passed three times before a repeat run caught it — the repo's "-count=1 does not detect races" rule applies to refactors of passing code too; the 16-goroutine × 200-attempt test now detects the planted race 10/10 at count=1). art-dupl baseline: any new clone group between the two limiter files is a finding — extract into the shared helpers rather than accepting it.
- **CSRF treats HTTP QUERY (RFC 10008) as spec-safe** (issue #48) — `isUnsafeCSRFMethod` lists QUERY with GET/HEAD/OPTIONS/TRACE, AND the middleware registers a method-scoped nosurf `ExemptFunc` (nosurf v1.2.0's own safeMethods list does not know QUERY and would still challenge it — the two halves must stay in sync). QUERY responses still seed the CSRF cookie (nosurf regenerates before its exemption check); the attestation-consistency check skips QUERY entirely (it gates state-changing requests only).
- **CSRF origin-attestation trust boundary (verified at nosurf v1.2.0)** — nosurf's `ensureSameOrigin` short-circuits ALL Origin/Referer validation on a literal `Sec-Fetch-Site: same-origin` header. Browsers set `Sec-*` truthfully (forbidden header names), so this is safe against the classic cross-site attacker, and it is what lets non-browser API clients with valid tokens work; but `CSRFMiddleware` additionally rejects (403, `ErrCSRFAttestationConflict`) unsafe-method requests whose client-supplied attestation is contradicted by an `Origin` that nosurf itself would reject (cross-origin, not in `TrustedOrigins`, or unparseable). `Origin: null` is exempt (nosurf treats it as absent). The check runs before `SetPlaintextHTTPOrigin` and mirrors nosurf's own scheme+host comparison, with two trust-model refinements: the host comparison is case-insensitive (`strings.EqualFold` — DNS hosts are), and the client-facing scheme comes from `requestScheme(r, cfg)`, which honors `X-Forwarded-Proto` **only when the request arrives from a configured `TrustedProxies`/`TrustedProxiesCIDR` address** — behind TLS termination the browser's `Origin: https://site` otherwise reads as a forged attestation against the plaintext local view. With no trusted proxies configured the header is never honored (it is attacker-controlled from anywhere else).
- **CSRF `SameSite=None` without `Secure` falls back to `Secure=true` at construction (2026-09-15)** — rfc6265bis §5.7 makes such cookies unstorable in current browsers, so the misconfiguration already broke every state-changing browser request. `CSRFMiddleware` applies `withSecureFallback()` (keeps the `None` intent, forces `Secure=true`, logs `csrf_samesite_insecure`); `InvalidateCSRFCookie` applies the same fallback — do not bypass the helper in new cookie-writing paths. `AllowInsecureSameSiteNone` opts out verbatim for legacy clients; `Validate()` still rejects the combo; `ConfigureNosurfHandler` stays the verbatim low-level configurator. Design: docs/planning/archived/2026-09-15_csrf-security-degrading-config-design-note.md.
- **CSRF `TrustedOrigins` parsing is all-or-nothing on both sides (2026-09-14)** — `parseTrustedOrigin` (`csrf.go`) is the single parse point (mirroring `nosurf.StaticOrigins`): both Validate's shape gate and the attestation check call it, and `parseTrustedOriginURLs` returns nil when ANY entry fails, so the attestation check can never trust a different set than the nosurf handler enforces. `Validate` rejects non-`scheme://host` entries with `csrf.trusted_origin_invalid` (Rejection, cause-chained to `ErrCSRFConfig`) — the old skip-invalid-keep-rest parsing silently split the trust semantics. Construction stays log-only: the fallback is same-origin-only validation, loudly logged.
- **`ServerTimingMiddleware` lives in the `server_timing` sub-module** — import `github.com/larsartmann/httputil/server_timing` (package `servertiming`). It injects `*servertiming.ServerTiming` via context — use `servertiming.ServerTimingFromContext(ctx)` or `servertiming.MeasureServerTiming(ctx, name)` to record metrics inside handlers. `servertiming.WrapServerTiming(w, r)` provides manual wrapping without the middleware. Header values are sanitized against CRLF injection.
- **`MiddlewareStack.Validate()` is opt-in** — `Build()` does NOT call `Validate()`. The caller decides whether to check ordering. `Validate()` enforces that Recovery is outermost when present.
- **`MiddlewareStack` is safe for concurrent use** — entries publish as atomic immutable snapshots (`atomic.Pointer[[]middlewareEntry]`, CAS publication in `Add`), so `Add` during `Build`/`Middleware`/`Names`/`Validate` is race-free and readers observe either the pre- or post-add state, never a torn mixture. `Add("")` is rejected (`stack.name_empty`, Rejection) instead of silently defeating duplicate detection. Stress-tested with 8 writers × 200 adds vs 8 readers under `-race`.
- **All middleware constructors call `Validate()` at construction** — every constructor (`CORS`, `SecurityHeaders`, `Compression`, `Decompression`, `MaxBodySizeMiddleware`, `Metrics`, `RequestID`, `KeyedRateLimiterMiddleware`, `CSRFMiddleware`, `Nonce`) calls `cfg.Validate()` via a shared `validateConfig(name, err)` helper in `recorder.go`. Invalid configs are logged via `slog` (JSON handler record with structured `code`, `family`, and `domain` fields when the error is classified) but do NOT abort construction — the middleware falls back to default values where applicable. This is the validate-and-log pattern, not validate-and-abort. The one constructor with no `Validate()` is `RecoveryWithConfig`: every `RecoveryConfig` field has a defined zero-value behavior (nil `Logger` → `slog.Default`, nil `OnPanic` → hook disabled), so there is no invalid state to report. For constructors with default-filling logic (Compression fills `WriterFactories`, KeyedRateLimiter fills `Limit`/`Window`), `Validate()` runs **after** defaults are applied to avoid false-positive warnings on zero-value fields. Tests that swap `slog.SetDefault` must NOT use `t.Parallel()` (global mutation races with constructor tests that log).
- **`Nonce` generates a per-request CSP nonce** — `Nonce()` produces a cryptographically random base64-encoded value (default 20 bytes / 160 bits), stores it in context via `WithNonce()`, and optionally sets the `Content-Security-Policy` header via `CSPBuilder`. Set `CSPBuilder` to nil for context-only mode (no CSP header). The nonce value in context is the raw base64 string (no `'nonce-'` prefix) — use it directly in HTML `nonce="..."` attributes or via `NonceAttr(r)` which returns `nonce="<value>"`. `Nonce()` calls `Validate()` at construction via the shared `validateConfig` helper; `Size == 0` is valid and uses the default. When `Size` is non-zero but below `minNonceSize` (16), the constructor logs a warning and falls back to `defaultNonceSize` (20) — it does NOT use the insecure small size. Two CSP builders: `RecommendedCSPWithNonce` (script-src + style-src) and `ProductionCSPWithNonce` (adds object-src/base-uri/frame-ancestors). When chaining with `SecurityHeaders`, place `Nonce` **after** (inner to) `SecurityHeaders` so the nonce-bearing CSP overwrites any static CSP — the default `SecurityHeadersConfig` sets no CSP, so there is no conflict unless you explicitly set `ContentSecurityPolicy` in both. That double-writer case is now DETECTED: with a CSP header already present on the response, `Nonce` logs `security.csp_conflict` (log-only diagnostic, served behavior unchanged — the nonce CSP wins; request-time detection sees only the outer-writes-first order, the reverse stays silent). Keep exactly one CSP writer per chain. Responses with per-request nonces must not be cached (set `Cache-Control: no-store`).
- **`Language` negotiates content language and preserves declared spellings** — `Language()` resolves one supported tag per request via a first-wins `LanguageExtractorChain` (the default config extracts from Accept-Language only; extra legs are caller-composed and the first leg yielding candidates decides the input — tests pin path-over-header and cookie-over-header) and a precompiled matcher: exact case-insensitive match first, then primary-subtag (`de-AT` serves `de`); `TagMatcher` is the plugin hatch for full BCP 47 matching (docs/integrations/x-text.md). Each extractor returns `([]string, ok)` — the list shape is deliberate, a single-tag extractor cannot reach an Accept-Language header's second candidate. The served value is the DECLARED spelling from `SupportedTags` (`zh-Hans` stays `zh-Hans` in `Content-Language`); only comparisons are lowercased. `DisableContentLanguage`/`DisableVary` are inverted flags so the zero value keeps both headers ON; `Vary: Accept-Language` is RFC-strict by default (stamped even when a cookie/query leg drove the negotiation) — `DisableVary` opts out for cookie/query-only chains. Tag charset `[a-zA-Z0-9-]` is an injection guard for `Content-Language`. Ordering: outside `CSRFMiddleware`, inside `CORS`. Four Rejection codes (`language.tags_empty`, `language.tag_invalid`, `language.default_tag_unsupported`, `language.extractor_nil`) in the `language` domain; constructor follows validate-and-log. Accept-Language parsing reuses the compression q-value grammar (`parseQValue`). Integration guides: docs/integrations/x-text.md, docs/integrations/go-i18n.md; opt-in httpspec contract checks: `httpspec.LanguageSpecs()`. Locale formatting (dates/numbers/currency) is OUT OF SCOPE by design — both guides route readers to `golang.org/x/text/message` per-request printers; do not re-discover the gap as news or add formatting helpers without an owner demand signal.
- **`Server` mutates the `*tls.Config` you hand it (via stdlib `ServeTLS`)** — `http.Server.ServeTLS`/`ListenAndServeTLS` append h2 ALPN protocols to `TLSConfig.NextProtos`. Never share one `*tls.Config` between a `Server` and a TLS client without cloning; the test suite caught exactly this race (`TestServerStartTLSServesHTTPSWithSelfSignedCert`).
- **Request-body nil-vs-`http.NoBody` convention** — `httptest.NewRequest(GET, ...)` yields `http.NoBody`, while a raw constructed request may carry a nil `Body`. Middleware must treat BOTH as "no body" and must never replace a nil `Body` with a typed nil reader (and must not panic on either). `MaxBodySize` and `Decompression` guard `r.Body == nil` explicitly before wrapping; `MaxBodySize` leaves the body untouched for methods it does not wrap. Fuzz tests (`recorder_fuzz_test.go`, `decompression_fuzz_invariants_test.go`) pin these invariants.
- **Post-header-commit writes discard errors by design ("honest silence")** — after `WriteHeader` is called, the HTTP response is in-flight and write failures cannot be surfaced to the client or caller. Error-response body writes go through the `writeCommittedBody(w, body)` helper in `recorder.go` (used by `Recovery()`, `CSRFMiddleware()`, `KeyedRateLimiterMiddleware()`). Other intentional discards with inline comments: `compressWriter.Flush()` (post-handler body flush); `Compression()` defer Close (cleanup); `limitedReader.Read()` bomb-protection Close. The erraudit-policy side of the `_ =` discards lives in the Commands erraudit block (canonical).
- **pkg.go.dev license gating — all three modules are MIT** (owner decisions 2026-10-08 for `server_timing`, 2026-10-09 for the root, `endpoints` MIT from creation 2026-11-06; recorded in CHANGELOG [1.5.0]) — pkg.go.dev hides READMEs AND all docs for non-redistributable licenses (empirically verified 2026-10-08: the root page at `v1.4.2`, 18 importers, rendered neither the 782-line root `README.md` nor any documentation), and it re-indexes per tagged release, so visibility arrives only from the first tag cut after a LICENSE change (`v1.5.0` root, `server_timing/v1.0.2` sub-module; the `endpoints` page arrives with its first tag). The old "root stays Proprietary — do NOT mirror the MIT switch without an explicit owner decision" guard is resolved; do not reintroduce a Proprietary LICENSE in this repo without an explicit owner decision.

## Testing Conventions

### Test Naming and Assertion Conventions

Codified 2026-08-30 (source: `06-12:f.6` — "test names must match what they assert"):

- **Name = claim.** A test name must describe exactly what is asserted, no more. `TestChain_CompressionETag_HijackPassthrough` implied byte passthrough but only asserted interface delegation — the name was a lie. If the name promises more than the body checks, add the assertions or rename.
- **Shape:** `Test<Component>_<Behavior>` with an optional `_Condition` suffix (e.g. `TestResponseRecorder_Hijack_Unsupported`, `TestNegotiator_Property_SelectsHighestQAvailable`). Benchmarks: `Benchmark<Subject>`, with `b.Run` groups when one benchmark family varies by parameter (see `BenchmarkETagAdapterOverhead`, `BenchmarkDecompression`). Fuzz targets: `Fuzz<Subject>`.
- **Helpers:** constructors `newXxx()`, assertions `assertXxx(t, ...)` starting with `t.Helper()`, doubles as unexported structs in `testutil_test.go`.
- **Assertion messages:** `got = %v, want %v` style with the expression under test first; `t.Fatalf` when continuing is meaningless, `t.Errorf` otherwise.
- **Mutation-check preservation tests:** any test whose name says "preserves"/"passthrough" must fail when the preserved behavior is mutated away, not merely when the symbol disappears. Interface-assertion-only tests get a companion delegation call (see `TestServerTimingMiddleware_PreservesHijacker`, mutation-verified 2026-08-30). Second trap, found 2026-12-31: a preserves-test can be vacuous because the middleware SHORT-CIRCUITS before the wrapper exists — `TestChain_Compression_PreservesPusher` sent no `Accept-Encoding`, so `Compression` passed the raw recorder through and `responseWrapper.Push` sat at 0.0% while a `return nil` mutant kept the whole suite green. A preserves-test through a middleware with an identity/passthrough path must assert the wrapper is really in the chain (type-assert the concrete wrapper inside the handler, or assert the on-the-wire evidence such as `Content-Encoding`), not only that the call succeeded.
- **Never assert sync.Pool instance reuse across Put→Get** — a same-goroutine Put-then-Get is not GC-stable under parallel test load (a single GC between the two statements clears the slot), so identity assertions flake. Test pool-path selection with a fake `pool.New` returning a sentinel, and factory-call-count bounds, instead.
- **Benchmark harnesses must reset mutated request state every iteration** (2026-08-30 rule, born from the Decompression incident): middleware that consumes the request body or deletes headers (`Decompression` removes `Content-Encoding`/`Content-Length`) leaves a reused `*http.Request` in a degraded state, so a benchmark that constructs the request once decompresses on iteration 1 and then times no-ops. Restore `req.Body` and the deleted headers inside `b.Loop`. Eyeball the implied bytes/second (`SetBytes` ÷ ns/op): anything above memory bandwidth (~50 GB/s) is a broken harness, not a fast benchmark.
- **Every "0 means X" config claim gets an execution-probe test** (2026-08-30 rule): two consecutive sessions found documented zero-value semantics that were false (`MaxDecompressionSize: 0` "disables" — it selects the 16 MiB default; `MaxBytes: 0` "unlimited" — it rejects any non-empty body). When documenting a zero-value special case, pin it with a test that executes the behavior (`TestMaxBodySize_ZeroLimitRejectsNonEmptyBody` is the pattern).
- **Fuzz invariants over line coverage for response-transforming code** (2026-08-30 rule): 96.9% line coverage missed the compression exact-fill duplication bug; a decode-and-compare round-trip invariant found it in seconds. Every component that transforms response bytes gets a gunzip-and-compare (or equivalent) invariant in its fuzz target. Reference decoders inside fuzz targets must be bounded (`io.LimitReader`) so corrupt input cannot OOM the runner.
- **Fuzz oracles model Go's normalization, not raw ABNF** (2026-09-15/10-28 rule, born from the `HealthResponse` encoding oracle): an oracle stricter than the stdlib flags valid inputs. Where Go trims/normalizes (OWS `" \t"` around header values, encoding quirks), the oracle applies the same normalization before comparing — and sweep ALL fuzz oracles for this class when one is found, not just the one that crashed.
- **The oracle must mirror the parser's LENIENT postures, not the spec's strict grammar** (2026-10-10 rule, born from `FuzzParseAcceptLanguage`): 45 seconds of differential fuzzing found three real divergences, all in the same class — the hand-written oracle encoded the ABNF grammar while the parser deliberately accepts lenient postures (sign prefix on q-values, `q <= 1` with a fraction falling back to the default weight, empty-fraction `"0."` = 0.0). Build the oracle from the parser's documented fallback table first, grammar second; a parity-exact oracle (same `strconv` calls) finds divergences, a stricter one just generates noise.
- **Attribute allocation movement before writing it into docs/benchmarks.md** (2026-11-14 rule, born from the sniff-cost pin): when `allocs/op` moves between tables, A/B the OLD TAG in a `git worktree` under the CURRENT toolchain before attributing the delta to code — v1.8.0-at-go1.27.3 still reporting 12 allocs proved the Compression +1 was session code, while the health trio's +1 B/op on untouched paths was runtime-patch class. Also remember Go benchmark output omits the `B/op`/`allocs/op` columns entirely for benchmarks that neither call `b.ReportAllocs()` nor allocate — a "blank" cell in a raw file can mean "not measured", so never parse those columns with state that carries across lines (an awk column-carryover bug invented phantom allocations this day).
- **A guard for a machine-read file must model the machine's parse, not match text** (2026-11-28 rule, born from the unloadable skill): `.agents/skills/httputil/SKILL.md` (the repo-local Crush router, symlinked into `~/.config/crush/skills/`) was rejected by Crush at every session start from its first commit on 2026-11-27 and shipped broken in `v1.9.1`, while all four `TestSkill_*` guards stayed green because they regex-matched the file. Its frontmatter is YAML (Crush parses it with yaml.v3) and a plain `description:` scalar ends at the first `": "` in its prose (`yaml: line 2: mapping values are not allowed in this context`), so the description MUST stay a folded block scalar: `description: >-`, two-space-indented lines, none blank or deeper-indented. `skillDescription` in `skill_refs_test.go` folds that block exactly as yaml.v3 does and `TestSkill_FrontmatterDescriptionIsBlockScalar` pins the shape (22-case mutation probe: red on the original file, on a line that lost its indentation, and on a blank line; green on the fixed file and with `license:` or a nested `metadata:` after it). The repo has no YAML dependency (depguard), which is why the guard pins a shape instead of parsing. Skill discovery is a session-start snapshot: a new or repaired skill shows up only in a NEW Crush session, so prove a load there (the skill under `<available_skills>`, or the `Skill turn summary active_total=` log line), never by the test suite alone.

### Example Conventions

Codified 2026-09-22 (plan: `docs/planning/archived/2026-09-22_23-04_superb-examples.md`):

- **Examples are self-contained.** An `Example*` function must not reference `testutil_test.go` helpers (`newNoOpHandler`, `newWriteStatusHandler`, `newPanicHandler`) — unexported symbols from other test files are invisible on pkg.go.dev, making the example uncopy-pasteable. Inline handler doubles as local closures instead.
- **Deterministic outputs over raw prints.** Random values (tokens, request IDs, durations) are asserted via boolean probes or deterministic prefixes (`strings.HasPrefix`), never printed raw; a fully deterministic `// Output:` (like `ExampleNewServerTiming`'s wire-format walkthrough) beats a non-empty assertion when achievable.
- **Each Go module carries its own examples** in `example_test.go` — per-module examples attach to that module's pkg.go.dev page (the `server_timing` examples live in `server_timing/`, not root).
- **Headline features get end-to-end examples against real entry points** — e.g. CSRF token rendering through `CSRFMiddleware` output, error routing through `CORSConfig.Validate`, not synthetic error values.

### Coverage Methodology

Coverage is measured per module with `go test -race -coverprofile` (race detector on — the race build exercises different paths than the plain build); the per-module percentages are reported separately (httputil, httpspec, server_timing, endpoints), never averaged. Sub-100% functions are not chased to 100%: each remaining gap is individually documented in FEATURES.md with the reason it stays uncovered (kernel-level fault injection, unit-only-reachable internal paths, nosurf-internal branches). A gap without a documented reason is a bug in the docs, not a pass.

- **Same package** (`package httputil`, not `package httputil_test`) — tests can access unexported symbols
- **Plain `testing`** — no assertion libraries
- **No table-driven tests** — each case is a standalone `func Test*(t *testing.T)`; the one deliberate exception is `TestParseQValue_Corpus` in both modules, which asserts the committed `testdata/qvalue-corpus.txt` instead of per-case functions (the contract is the shared file — see Accepted Code Duplication)
- **`t.Errorf`** for non-fatal, `t.Fatalf` for fatal assertions
- **`httptest.NewRecorder()`** + `httptest.NewRequest()` for HTTP doubles
- **Shared test helpers** in `testutil_test.go`: `newNoOpHandler()`, `newCountingHandler()`, `newTestRequest()`, `newRecorder()`
- **Test files split by middleware** — each middleware has its own `*_test.go`; chain integration in `chain_test.go`; the full file map lives in [docs/architecture-reference.md](docs/architecture-reference.md). Server-Timing tests/benchmarks/fuzz live in the `server_timing` sub-module; endpoints tests/benchmarks/fuzz/examples live in `endpoints/`.

## Pre-Existing Lint Warnings

There are **0 active warnings** across ~70 linters. Site-specific suppressions: `//nolint:makezero` on pre-allocated direct-index writes (`recorder.go`, `stack.go`, `nonce.go`, `id_generator*`); `varnamelen` ignores `w`, `r`, `n`, `rw`; noctx's `httptest.NewRequest` test findings are text-scoped-excluded in all three `.golangci.yml` files. In `_test.go` files generally: `exhaustruct_v5`, `testpackage`, `gochecknoglobals`, `funlen`, `cyclop`, `goconst`, `unused` are suppressed. Other active linters worth knowing: `wrapcheck`, `godox`, `forbidigo`, `gosec`, `cyclop` (max 12), `gocritic`, `ireturn`, `varnamelen`, `makezero`, `modernize`, `nolintlint` — per-linter detail in [docs/architecture-reference.md](docs/architecture-reference.md) (lint profile).

**Lint pin v2.15.0 (bumped from v2.14.0 on 2026-11-14, both CI pins together per RELEASE.md gate 6.6):** v2.15's wrapcheck gained signature-based detection and flagged all 47 errorfamily clone call sites (`WithContext`/`WithContextAny`/`WithContextf`/`WithCause`) as "unwrapped external" — false positives, those methods return `*errorfamily.Error`, the classification wrapper itself. Triaged via four `ignore-sigs` additions in `.golangci.yml`, matching the pre-existing `.Wrap(` entries; verified 0 issues on BOTH v2.15.0 and v2.14.0 with the same config, nested modules unaffected (stdlib-only, no errorfamily). The fleet ripple (other repos' CI pins) is a TODO_LIST row, not this repo's gate.

## Accepted Code Duplication

Clone baseline (re-measured 2026-11-06 after the `endpoints` sub-module landed, with the canonical COMBINED mode, art-dupl v0.9.1-0.20261017225421-93432fd910fb `--type-aware --suggest-generics`; type-aware lane: the accepted clones below, generics lane: no candidates; re-confirmed unchanged 2026-11-06 at this session's re-run): **`-t 2` shows exactly the q-value family fragments** — the parser five (`compression_qvalue.go` ↔ `endpoints/qvalue.go`, added 2026-11-06) plus the two `trim`/`trimOWS` whitespace-helper fragments (`compression_qvalue.go` ↔ `endpoints/negotiate.go`); `-t 1` adds the `Middleware` alias pair and the `scripts/doc-snippet-refs` if-err pair — anything NEW at these thresholds is a finding. The baseline stays prose — an enforcement gate was proposed and owner-REJECTED 2026-10-24, do not re-raise without new evidence. The five accepted clone families and their rationale (Middleware alias across the module boundary; the q-value parser family — carrying a SYNC DUTY at TWO endpoints sites, `endpoints/qvalue.go` for the parser and `endpoints/negotiate.go` for the `trim`/`trimOWS` helper; that duty is now MECHANICAL: `testdata/qvalue-corpus.txt` is asserted by both modules' parser tests, `endpoints/testdata/` holds a byte-identical mirror enforced by `scripts/check-qvalue-corpus-sync.sh` (CI, release, prerelease 8c, pre-sweep), and art-dupl is re-measured in the same change; `mw1`/`mw2`; `newTypedBodyHandler`; the scripts if-err pair): [docs/architecture-reference.md](docs/architecture-reference.md) Accepted Code Duplication section.
