# Release Runbook

Step-by-step checklist for cutting an httputil release. Follow in order — each phase gates the next.

## Pre-Release Verification

Run every gate below. If any fails, fix it before proceeding.

**Automation:** `./scripts/prerelease-check.sh` runs gates 1-6 (plus the race-stress step 4b, the doc-snippet-refs step 5b, the erraudit gates, the coverage-threshold checker, changelog freshness, and `nix flake check` as its step 9) for all three modules (root, `server_timing`, `endpoints`) in one command and fails on the first violation. The script's step numbers (1-9, with 4b/5b/8b interleaved) are its own scheme and need not match the section numbers below; the manual commands remain the source of truth.

### 1. Clean build

```bash
go build ./...
go vet ./...
```

### 2. Full test suite with race detection

```bash
go test -race -count=1 ./...
```

The script adds step 4b, `go test -race -count=10 ./...` (CI parity): timing-dependent races pass `count=1` clean but fail repeated race builds — the 2026-08-05 lesson (`cors_ratelimit_specs_test.go`). Run it before any tag. CI's test steps additionally run with `-shuffle=on` (test-order randomization); the release gates keep the deterministic default order so a failing seed is always reproducible.

### 3. Coverage measurement

```bash
go test $(go list ./... | grep -v /scripts/) -coverprofile=coverage.out
go tool cover -func=coverage.out | go run ./scripts/coverage-threshold 95
```

Then refresh the badge and the quoted numbers from the root package alone
(the badge is root-scoped; a multi-package profile would read lower):

```bash
go test -race -coverprofile=coverage-root.out .
bash scripts/update-coverage-badge.sh coverage-root.out README.md
```

Record the per-package totals of that run in the README Quality Gates
table and in the FEATURES.md coverage headline if they moved.

Library packages only: the `scripts/` dev-tooling packages have no tests (or test themselves) and would drag the total below the gate. The checker exits nonzero below 95% (the documented gate threshold) and fails loudly on malformed reports.

### 4. govulncheck

```bash
govulncheck ./...
```

Must report "No vulnerabilities found." If vulnerabilities are found in a direct dependency, patch or document before releasing.

### 5. Lint gate

```bash
golangci-lint run --max-issues-per-linter=0 --max-same-issues=0
golangci-lint fmt
```

Must report zero issues.

### 6. Benchmarks (regression check)

```bash
go test -bench=. -benchmem -count=1 -run=^$ ./...
```

Compare against the previous release. Investigate any regression exceeding 10%.

Then refresh the recorded baseline in `docs/benchmarks.md` (3s × 5 protocol) so the doc reflects the release being cut. Note provenance for any row measured with a different harness or protocol than the rest.

### 6.7. server_timing sub-module drift check (coordinated cuts)

For any release that moves the `server_timing` sub-module tag, verify all four surfaces describe the same code before tagging:

```bash
ls server_timing/*.go   # compare against the arch-ref server_timing table
```

- `docs/architecture-reference.md` server_timing table has a row for every file the directory contains (the 2026-10-10 audit found `example_test.go` and `pattern_propagation_test.go` shipping unlisted).
- The root `CHANGELOG.md` section being cut documents the sub-module tag version (coordinated cuts tag both modules from one commit — see step 11).
- `server_timing/README.md` matches the actual exports (`grep -c '^func [A-Z]' server_timing/*.go`).

The same drift check applies to the `endpoints` sub-module whenever its tag moves (`ls endpoints/*.go` against the arch-ref endpoints table; `endpoints/README.md` matches the exports). Its FIRST release is a one-time setup: generate the `apidiff/endpoints.export.zip` baseline, wire `scripts/check-apidiff.sh` for the module into the ci apidiff job and prerelease gate 3b (replacing the pending-first-tag comments in both), and add the pkg.go.dev badge to `endpoints/README.md` (the ritual lives in [apidiff/README.md](../apidiff/README.md)).

### 6.5. Scripts and examples review sweep

Re-review `scripts/` and every `Example*` function — a prior pass claiming "clean" is not a substitute (the 2026-09-15 re-run found three real findings despite one). Check that examples still compile against the current API, their `// Output:` blocks are deterministic, and `scripts/` gates referenced by CI still exist and pass.

### 6.6. Workflow pins vs current Go patch

The Release workflow is **frozen at the tag** — a pin that is already stale ships a red Release run (the v1.5.0 run died on exactly this: its `GO_VERSION` predated the Go patch whose export data the pinned `GOLANGCI_LINT_VERSION` could not read). Before tagging, confirm the pinned `GOLANGCI_LINT_VERSION` (ci.yml Lint job + release.yml env, v2.15.0 since 2026-11-14) still lints the repo clean under the CURRENT Go patch: golangci-lint is built against one Go toolchain and chokes when a newer patch bumps stdlib export data past it (v2.13.2 vs go1.27.2, 2026-10-09; v2.15.0, built with go1.27.4, verified clean under the current toolchain). If it fails, bump golangci-lint BEFORE the tag. golangci-lint forces `GOTOOLCHAIN=local` internally, so job-env `GOTOOLCHAIN` pins never reach the linter — that is why the exact-Go-pin workaround existed and why the golangci version is the pin that matters.

When bumping the `go` directive in `go.work`/`go.mod`, CI's **Toolchain skew preflight** job (ci.yml, runs before Test/Lint) is the automated gate for the related failure class: it fails the push when any workflow's exact `GOTOOLCHAIN: goX.Y.Z` pin is older than the highest `go` directive — the skew that produced the 2026-10-05..09 nightly false-crash streak.

## Release-Time Steps

### 7. Update CHANGELOG.md

Move entries from `[Unreleased]` to a new `[X.Y.Z] - YYYY-MM-DD` section. Follow [Keep a Changelog](https://keepachangelog.com/en/1.0.0/) format.

Mark breaking changes with **Breaking:** prefix.

### 8. Update FEATURES.md

Ensure the feature inventory reflects the current state. Move completed items from PLANNED to DONE.

### 9. Annotate historical reports

Search for open claims that this release resolves:

```bash
rg -l 'GOEXPERIMENT|json/v2|biggest open risk|open question' docs/
```

Append a resolution note to each matching report (see the `update-old-docs` skill convention: non-destructive inline correction or end-of-file appendix).

### 10. Commit all changes

```bash
git add -A
git commit -m "release: vX.Y.Z"
```

### 11. Tag (SSH-signed annotated)

```bash
git tag -a -s vX.Y.Z -m "Release vX.Y.Z"
```

Verify the signature:

```bash
git tag -v vX.Y.Z
```

### 12. Push (master and tags in ONE command)

```bash
git push origin master vX.Y.Z server_timing/vX.Y.Z  # append endpoints/vX.Y.Z when its tag is part of the cut
```

Push master and ALL release tags together, never sequentially. The CHANGELOG's new `[X.Y.Z]:` compare links and the retargeted `[Unreleased]:` reference the tag being created — if master lands first, its CI run fails the lychee link check on compare URLs whose tags do not exist yet (the exact mechanism behind the v1.4.2 red release run: master pushed at 18:57, tag links unresolvable until the tag ref landed).

### 12.5. Wait for CI green on the exact tag commit

Never create the GitHub Release before the CI run on the tagged commit is green — all jobs, including the CHANGELOG link check:

```bash
gh run watch "$(gh run list --branch vX.Y.Z --limit 1 --json databaseId --jq '.[0].databaseId')"
```

The v1.1.0 tag shipped red on the docs-only link check (2026-09-11) because this step was implicit; implicit steps get skipped. A red check on the tag is permanent — the release page inherits it.

### 13. Create GitHub Release

The Release workflow auto-creates the object on tag push (it re-runs every gate on the exact tag commit first). If it must be created or healed by hand, extract the CHANGELOG section for this version as release notes:

```bash
gh release create vX.Y.Z --notes "$(awk '/^## \[X.Y.Z\]/{f=1} f{print} /^## \[/{if(f&&!first){exit}; first=1}' CHANGELOG.md)"
```

Or write custom notes for major releases.

Sub-module tags get Release objects too (owner decision 2026-10-09): the workflow's tag trigger includes `server_timing/v*` and `endpoints/v*`, so a coordinated cut — ONE commit, all tags, one push — produces the objects automatically. Auto-generated notes for a sub-module tag list the whole-repo diff; curate afterwards by extracting the sub-module bullets from the coordinated CHANGELOG section.

### 14. Verify the release

```bash
gh release view vX.Y.Z
```

Confirm the tag, release notes, and source tarball appear on the GitHub releases page.

## Post-Release

### 15. Consumer verification

In a clean environment:

```bash
go get github.com/larsartmann/httputil@vX.Y.Z
go mod verify
govulncheck ./...
```

Then prove the published module actually builds and serves — the proxy can serve a tag whose source does not compile as a consumer module (workspace `replace` directives mask exactly this):

```bash
cd $(mktemp -d)
cat > main.go <<'EOF'
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	httputil "github.com/larsartmann/httputil"
)

func main() {
	handler := httputil.Recovery(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
	fmt.Println(rec.Code, rec.Body.String())
}
EOF
go mod init consumer && go mod tidy && go mod edit -require=github.com/larsartmann/httputil@vX.Y.Z && go mod tidy && go run .
```

Expect `200 ok`. Substitute one middleware per capability the release touched (compression, CSRF, rate limiting need their configs) — the default probe exercises the module boundary, not every feature.

### 16. Clean up

```bash
trash-put coverage.out  # or add to .gitignore
```

## Versioning Policy

- **0.x**: Breaking changes are acceptable in minor versions. Semver 0.x convention.
- **1.0+**: Breaking changes require a major version bump. The frozen API surface is documented in `docs/v1-stability.md`.

## Superseded Releases

If a prior tag on origin is broken for consumers, note it in the GitHub Release for the fix:

> **Note:** vX.Y.Z-1 contained a build-breaking issue. Upgrade to vX.Y.Z.

Do not delete or re-create historical tags — they are immutable history.

## Architecture Diagram Regeneration

The D2 diagrams in `docs/architecture-understanding/` are rendered with the
`d2` binary pinned in `flake.nix` (devShell package, version follows the
locked nixpkgs input — currently d2 v0.7.1 with the elk layout engine).
Regenerate after editing a `.d2` source:

```bash
nix develop -c d2 --layout elk docs/architecture-understanding/<file>.d2 docs/architecture-understanding/<file>.svg
```

Do not render with an ad-hoc d2 install — different versions produce
different SVG layouts, which makes historical diffs noisy.
