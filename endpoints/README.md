# endpoints

[![Go Reference](https://pkg.go.dev/badge/github.com/larsartmann/httputil/endpoints.svg)](https://pkg.go.dev/github.com/larsartmann/httputil/endpoints)
[![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Self-describing HTTP route registration for Go's `http.ServeMux`: register your routes through a `Registry` and get a `GET /endpoints` listing of them all — JSON for API clients, an HTML table for humans, picked by content negotiation on the `Accept` header.

`*http.ServeMux` cannot enumerate the patterns registered on it, so a listing needs its own source of truth. The registry is that source: every route registered through it is mounted on the mux AND recorded in one declaration, so the listing can never drift from what is actually served. A handler that owns its own route table (a sub-mux, or a library UI that publishes its manifest) enters through `HandleNested`, which mounts the subtree once and lists the routes it serves beneath it.

Zero dependencies. This module is stdlib-only, so you can add it to a service without pulling in the full [`httputil`](https://github.com/larsartmann/httputil) dependency set.

## Install

```bash
go get github.com/larsartmann/httputil/endpoints
```

## Quick Start

```go
package main

import (
	"net/http"

	"github.com/larsartmann/httputil/endpoints"
)

func main() {
	routes := endpoints.NewRegistry()
	mux := http.NewServeMux()

	// One declaration mounts the route AND records it for the listing.
	err := routes.HandleFunc(mux, "GET /users/{id}", getUser, "Fetch one user")
	if err != nil {
		// Wiring errors are values, never panics: nil mux, empty pattern,
		// or a pattern ServeMux rejects (malformed or duplicate).
		panic(err)
	}

	// Mounts "GET /endpoints" — the listing includes itself.
	if err := endpoints.Register(mux, routes); err != nil {
		panic(err)
	}

	http.ListenAndServe(":8080", mux)
}
```

`curl :8080/endpoints` (no `Accept` header) serves JSON:

```json
{
  "endpoints": [
    {
      "method": "GET",
      "pattern": "GET /endpoints",
      "summary": "Endpoint listing (this page)"
    },
    {
      "method": "GET",
      "pattern": "GET /users/{id}",
      "summary": "Fetch one user"
    }
  ]
}
```

The same URL in a browser (`Accept: text/html,...`) serves a plain HTML table.

## Nested Handlers

A handler that owns its own route table — a sub-mux, or a library UI such as [cqrs-htmx's `dashboardui`](https://github.com/larsartmann/cqrs-htmx) — mounts once and publishes its manifest. `HandleNested` records both the mount and the routes the child serves beneath it, so the listing shows the sub-surface route by route instead of one opaque subtree row:

```go
manifest := make([]endpoints.Route, 0, len(dash.Routes()))
for _, route := range dash.Routes() {
	manifest = append(manifest, endpoints.Route{
		Method:  route.Method,
		Pattern: route.Pattern, // child-relative, e.g. "/version" or "/-/versionz"
		Summary: route.Why,
	})
}

err := routes.HandleNested(mux, "/dashboard/", dash.Handler(), "Event-store UI", manifest)
```

- The handler is mounted **once**, at the mount pattern, exactly as `Handle` mounts it; the manifest rows only describe it. Overriding an individual child route elsewhere on the mux (rewriting a stylesheet, say) keeps working.
- Child patterns are **child-relative** (`/version`), with the method carried in `Route.Method` — the shape a library manifest already has. The listing renders them joined to the mount: `/dashboard/` + `/version` → `/dashboard/version`. The child owns its path shape and the registry never invents a segment; `dashboardui` puts its own machine routes under a `/-/` reserved namespace, so its `/-/versionz` row lists as `/dashboard/-/versionz`. A child root `/` renders as the mount's exact-match form, `/dashboard/{$}`.
- An empty manifest records just the mount. A mount whose path does not end in `/` cannot serve descendants, so it is rejected with its manifest rather than listing routes that are unreachable.
- Child rows are validated like any other row (non-empty, relative, UTF-8), and a joined pattern already in the listing is rejected with the pattern named — all before anything is mounted.

The manifest is your statement about what the child serves; the registry cannot verify it, but recording it at the mount site keeps it next to the wiring instead of in a separate, drift-prone list.

## Content Negotiation

Proactive negotiation (RFC 9110) between two representations:

- `text/html` (and `text/*`) → HTML
- `application/json` (and `application/*`, `*/*`, or no `Accept` header) → JSON

Highest q-value wins; ties break toward JSON, the machine default — so browsers get the table and `curl` gets JSON from one URL. Multiple `Accept` header lines are combined into one comma-joined field value (RFC 9110 § 5.3), so a client splitting its media ranges across lines is negotiated exactly like one that sends a single line. The response carries `Vary: Accept` (caches must not cross the two representations) and `Cache-Control: no-store` (a stale route listing after a redeploy is worse than a refetch). Unparseable Accept entries are skipped rather than rejected — the listing never answers 406, mirroring httputil's `Language` middleware posture.

## Concurrency

A `Registry` is safe for concurrent use. Reads (`Routes`, the listing handler) run off immutable atomic snapshots, so you can add routes while a listing is serving; every request sees a consistent pre- or post-add state.

## Security Notes

- **The listing documents your attack surface.** Mount it deliberately; on public services, consider registering it only behind your admin/auth middleware.
- The HTML table carries no inline styles or scripts, so it renders under a strict CSP. All route fields are HTML-escaped (fuzz-tested).
- Patterns and summaries are validated as UTF-8 at registration; encoding/json v2 refuses invalid UTF-8, and rejecting at the seam keeps the listing renderable by construction.

## Composability

The listing is a plain `http.Handler`; wrap it in any middleware chain (compression, auth, logging). With [`httputil`](https://github.com/larsartmann/httputil), it composes like any other handler — but it never requires the root module.

## Consumers

- **CV** (private repository; since v0.1.0, 2026-11-17) — the first consumer. CV routes its entire surface through one `http.ServeMux` via a `BuildHandler` split (pattern + wrapped handler without mounting), then mounts every route — engine routes, raw-mux entries, and `GET /endpoints` itself — through `Registry.Handle`, so the listing is derived from the actual registration site and cannot drift. The listing is served API-key-guarded at the same posture as its `/metrics` surface.
- **mr-sync** (private repository; since v0.1.0, 2026-11-27) — the reference adoption this fleet's later consumers mirror: a `mount`/`mustMount` seam in `cmd/mr-sync/dashboard_server.go` (rejected declarations are boot-fatal, exactly as raw ServeMux panics were), the six-test battery (set-equality against an explicit table, HTML negotiation, HEAD through a real server, non-GET, auth posture, static regex guard over the routing package), and the flake `publicDeps` entry that keeps the module resolving from the proxy.
- **go-appkit** (public repository; master, core tag pending) — the framework-level adoption: `Service` owns a `Registry` exposed as `Service.Routes`, `Service.Handle`/`HandleFunc` are the seam, and an opt-in `ServiceConfig.Endpoints` mounts the listing. Satellites on PUBLISHED appkit releases build before that tag ships, so they create a local `NewRegistry()` and pass it to their own registrars instead.
- **pbx-lens** (public repository; since v0.1.0, 2026-11-28) — web and identity routes mount through one seam; the listing sits behind the same session gate as the dashboard it documents; a static guard test scans `internal/web` and `internal/identity` for raw registrations.
- **timesheets** (private repository; since v0.1.0, 2026-11-28) — `mountLibrary` records library-owned route tables by mounting each configured pattern on a throwaway mux that is never served, with a shadow-mux `servesPattern` check keeping option-dependent rows honest.
- **dynamic-markdown-site** (public repository; since v0.1.0, 2026-11-28) — a `registeredHandler` wrapper records every route in the same declaration, including dev-only routes (probed by the dev-tag build) and library-owned rows recorded via throwaway muxes.
- **RedditParse** (private repository; since v0.1.0, 2026-11-28) — the API handler's `mount`/`mountFunc`/`mustMount` seam covers the whole JSON surface, with the six-test battery pinning the listing to an explicit route table.
- **crush-daily** (private repository; since v0.1.0, 2026-11-28) — routing moved onto a `mount`/`mountLibrary` seam with per-surface registration helpers, an 8-test routing suite, and library rows recorded through never-served muxes.
- **media-atlas** (private repository; since v0.1.0, 2026-11-28) — every registrar takes the registry; the CLI's `apikeyProtected` wrapper covers `/endpoints` like the routes it documents, and the repo's committed `vendor/` carries the module.
- **quotaboard** (private repository; since v0.1.0, 2026-11-28) — one registry at the composition root feeds `MountRoutes`, health, version and the asset handler; the listing is mounted open on purpose (the service has no authentication anywhere, so the listing adds no exposure beyond `/api/quotas`).
- **InboxClean** (private repository; since v0.1.0, 2026-11-28) — every dashboard route registers and records via one seam; the listing is deliberately NOT auth-exempt (the same token middleware guards it), pprof rows carry opt-in summaries, and the go-cqrs-lite docserver subtree is one truthful mount row (a `HandleNested` candidate).

## License

[MIT](LICENSE)
