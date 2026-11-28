package endpoints

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// DefaultPattern is the ServeMux pattern [Register] mounts the listing handler at.
const DefaultPattern = "GET /endpoints"

const (
	allowGetHead        = "GET, HEAD"
	cacheControlNoStore = "no-store"
	// headerAccept names the request header negotiated on; it is also the
	// Vary value, since the two representations share one URL.
	headerAccept   = "Accept"
	listingSummary = "Endpoint listing (this page)"
)

// Route describes one endpoint in the registry listing.
type Route struct {
	// Method is the HTTP method part of the ServeMux pattern ("GET" for
	// "GET /users/{id}"), or "" when the pattern matches every method.
	Method string `json:"method"`

	// Pattern is the full ServeMux pattern as registered, including any
	// method and host segments, e.g. "GET /users/{id}". Rows recorded through
	// [Registry.HandleNested] carry the joined form instead: the mount's path
	// with the child pattern appended ("/dashboard/version"), while the
	// mount row itself keeps its pattern exactly as registered.
	Pattern string `json:"pattern"`

	// Summary is an optional one-line human description shown in the
	// listing; "" omits it from the JSON representation.
	Summary string `json:"summary,omitempty"`
}

// Registry records HTTP routes at registration time and serves a
// content-negotiated listing of them. Because *http.ServeMux cannot enumerate
// its patterns, the registry is the source of truth: routes registered through
// [Registry.Handle] / [Registry.HandleFunc] are mounted on the mux AND
// recorded in the listing in one declaration, and [Registry.HandleNested]
// extends that promise to a handler that owns its own route table.
//
// The zero value is an empty registry ready for [Registry.Handle];
// [NewRegistry] exists for explicitness at call sites.
//
// A Registry is safe for concurrent use: Routes and the listing handler read
// immutable snapshots published atomically by Handle, so routes can be added
// while a listing is serving (each request then sees either the pre- or
// post-add state, never a torn mixture).
type Registry struct {
	routes atomic.Pointer[[]Route]
}

// muxRejectedError reports a pattern the ServeMux refused to register,
// translated from the panic ServeMux raises for malformed or duplicate
// patterns so this module keeps a never-panic API surface.
type muxRejectedError struct {
	pattern string
	reason  any
}

// Error describes the rejected pattern and the ServeMux's reason.
func (e *muxRejectedError) Error() string {
	return fmt.Sprintf("serve mux rejected pattern %q: %v", e.pattern, e.reason)
}

var (
	// errMuxNil is returned when no mux is provided to register on.
	errMuxNil = errors.New("mux must not be nil")

	// errHandlerNil is returned when no handler is provided to mount.
	errHandlerNil = errors.New("handler must not be nil")

	// errPatternEmpty mirrors MiddlewareStack's empty-name rejection: an
	// empty pattern defeats the listing's purpose and hides wiring bugs.
	errPatternEmpty = errors.New("pattern must not be empty")

	// errPatternInvalidUTF8 rejects patterns that are not valid UTF-8.
	errPatternInvalidUTF8 = errors.New("pattern must be valid UTF-8")

	// errSummaryInvalidUTF8 rejects summaries that are not valid UTF-8;
	// encoding/json v2 refuses to marshal invalid UTF-8, and rejecting at
	// registration time keeps the listing renderable by construction.
	errSummaryInvalidUTF8 = errors.New("summary must be valid UTF-8")

	// errMethodInvalidUTF8 rejects route methods that are not valid UTF-8,
	// for the same json/v2 reason as errSummaryInvalidUTF8.
	errMethodInvalidUTF8 = errors.New("method must be valid UTF-8")

	// errChildPatternEmpty rejects an empty pattern in a nested manifest: an
	// unnamed child route cannot be joined to the mount point at all.
	errChildPatternEmpty = errors.New("nested route pattern must not be empty")

	// errChildPatternNotRelative rejects a child pattern that is a full
	// ServeMux pattern ("GET /x") instead of a path beneath the mount ("/x"),
	// which would otherwise be joined into a pattern no mux can parse.
	errChildPatternNotRelative = errors.New(`nested route pattern must be child-relative, starting with "/"`)

	// errMountNotSubtree rejects a nested registration whose mount cannot
	// serve descendants: child routes are only reachable beneath a mount
	// pattern ending in "/", so anything else is a wiring bug, and recording
	// its manifest would put unreachable routes in the listing.
	errMountNotSubtree = errors.New(`nested mount pattern must end with "/"`)

	// errNestedRouteDuplicate rejects a manifest row that would render as a
	// route already in the listing.
	errNestedRouteDuplicate = errors.New("nested route duplicates a recorded route")
)

// NewRegistry returns an empty registry ready for [Registry.Handle].
func NewRegistry() *Registry {
	empty := []Route{}

	registry := &Registry{
		routes: atomic.Pointer[[]Route]{},
	}
	registry.routes.Store(&empty)

	return registry
}

// Handle registers handler on mux under pattern and records the route in the
// listing. pattern is a ServeMux pattern ("GET /users/{id}", "/health",
// "example.com/{$}", ...); the mux remains the pattern authority — a pattern
// it rejects (malformed, or already registered) comes back as an error instead
// of the panic ServeMux would raise. summary is optional.
//
// Safe for concurrent use.
func (r *Registry) Handle(mux *http.ServeMux, pattern string, handler http.Handler, summary string) error {
	if mux == nil {
		return errMuxNil
	}

	if handler == nil {
		return errHandlerNil
	}

	err := validateRoute(pattern, summary)
	if err != nil {
		return err
	}

	err = registerOnMux(mux, pattern, handler)
	if err != nil {
		return err
	}

	r.recordAll([]Route{{Method: methodOf(pattern), Pattern: pattern, Summary: summary}})

	return nil
}

// HandleNested mounts handler on mux under pattern and records both that mount
// and the manifest of routes handler serves beneath it. It is [Registry.Handle]
// for a handler that owns its own route table — a sub-mux, or a library UI such
// as cqrs-htmx's dashboardui — which the registry could otherwise only list as
// one opaque subtree row.
//
// pattern is the subtree mount ("/dashboard/", "GET /dashboard/", ...) and is
// registered on the mux exactly as [Registry.Handle] registers it: once, with
// the mount's own handler. child is the handler's manifest, child-relative: a
// child pattern is a path beneath the mount ("/version", "/") and the method
// is carried in Route.Method, matching the shape dashboardui.Routes returns.
// The child owns its patterns: the registry lists whatever the manifest
// declares and never invents a segment (dashboardui's own rows use a "-/"
// reserved namespace, e.g. "/-/versionz", which lists as
// "/dashboard/-/versionz").
//
// Child rows are recorded with the mount's path joined to the child pattern:
// "/dashboard/" + "/version" records "/dashboard/version", and a child
// root "/" records the mount's exact-match form "/dashboard/{$}" (the rule for
// ServeMux's subtree-versus-root distinction). Nothing else is mounted, so a
// consumer that overrides one child route elsewhere on the mux — bank-sync
// rewrites two dashboard CSS assets — keeps working.
//
// An empty child manifest records just the mount, exactly like
// [Registry.Handle]. Child rows are validated like [Registry.Handle] rows, and
// a mount that cannot serve descendants (a path not ending in "/") or a joined
// pattern that is already listed is rejected with the pattern named, before
// anything is mounted. The manifest is the caller's statement about handler's
// routes; the registry cannot verify it, but recording it at the mount site
// keeps it next to the wiring instead of in a separate, drift-prone list.
//
// Safe for concurrent use.
func (r *Registry) HandleNested(
	mux *http.ServeMux,
	pattern string,
	handler http.Handler,
	summary string,
	child []Route,
) error {
	if mux == nil {
		return errMuxNil
	}

	if handler == nil {
		return errHandlerNil
	}

	err := validateRoute(pattern, summary)
	if err != nil {
		return err
	}

	nested, err := r.nestedRoutes(pattern, child)
	if err != nil {
		return err
	}

	err = registerOnMux(mux, pattern, handler)
	if err != nil {
		return err
	}

	recorded := make([]Route, 0, len(nested)+1)
	recorded = append(recorded, Route{Method: methodOf(pattern), Pattern: pattern, Summary: summary})
	recorded = append(recorded, nested...)

	r.recordAll(recorded)

	return nil
}

// HandleFunc is [Registry.Handle] for a bare handler function.
func (r *Registry) HandleFunc(
	mux *http.ServeMux,
	pattern string,
	handler func(http.ResponseWriter, *http.Request),
	summary string,
) error {
	if handler == nil {
		return errHandlerNil
	}

	return r.Handle(mux, pattern, http.HandlerFunc(handler), summary)
}

// Routes returns the registered routes sorted by pattern (then method). The
// result is a defensive copy; callers may mutate it.
func (r *Registry) Routes() []Route {
	current := r.routes.Load()
	if current == nil {
		return nil
	}

	routes := make([]Route, len(*current)) //nolint:makezero // pre-allocated with known length, filled by copy
	copy(routes, *current)

	slices.SortFunc(routes, func(a, b Route) int {
		return cmp.Or(
			strings.Compare(a.Pattern, b.Pattern),
			strings.Compare(a.Method, b.Method),
		)
	})

	return routes
}

// Handler returns the listing handler. It serves GET and HEAD (other methods
// get 405 with an Allow header) and negotiates the representation from the
// Accept request header (all Accept header lines combined, RFC 9110 § 5.3):
// text/html renders a plain HTML table,
// application/json (and */*, and absent Accept headers) render JSON. Every
// request reads a fresh snapshot, so routes added after Handler was called
// still appear.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(r.serveListing)
}

// Register mounts the listing handler on mux at [DefaultPattern]
// ("GET /endpoints"), recording it in the registry so the listing includes
// itself.
func Register(mux *http.ServeMux, registry *Registry) error {
	return registry.Handle(mux, DefaultPattern, registry.Handler(), listingSummary)
}

// combinedAccept joins all Accept header lines into one field value. RFC
// 9110 § 5.3 lets a recipient combine multiple field lines of one name into a
// comma-joined line without changing the semantics, so a client that splits
// its media ranges across lines is negotiated exactly like one that sends a
// single line.
func combinedAccept(req *http.Request) string {
	return strings.Join(req.Header.Values(headerAccept), ",")
}

// serveListing writes the negotiated listing representation.
func (r *Registry) serveListing(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		w.Header().Set("Allow", allowGetHead)
		w.WriteHeader(http.StatusMethodNotAllowed)

		return
	}

	routes := r.Routes()

	w.Header().Set("Cache-Control", cacheControlNoStore)
	w.Header().Add("Vary", headerAccept)

	if negotiateRepresentation(combinedAccept(req)) == representationHTML {
		w.Header().Set("Content-Type", contentTypeHTML)
		w.WriteHeader(http.StatusOK)
		writeCommitted(w, renderHTML(routes))

		return
	}

	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(http.StatusOK)
	writeCommitted(w, renderJSON(routes))
}

// registerOnMux registers handler on mux, translating the panic ServeMux
// raises for a malformed or duplicate pattern into a returned error.
func registerOnMux(mux *http.ServeMux, pattern string, handler http.Handler) error {
	var muxErr error

	func() {
		defer func() {
			if rejected := recover(); rejected != nil {
				muxErr = &muxRejectedError{
					pattern: pattern,
					reason:  rejected,
				}
			}
		}()

		mux.Handle(pattern, handler)
	}()

	return muxErr
}

// recordAll publishes routes as one new immutable snapshot, retrying when a
// concurrent publication won the race. Recording the mount and its manifest in
// a single snapshot keeps a nested registration from ever being half-listed.
func (r *Registry) recordAll(routes []Route) {
	for {
		current := r.routes.Load()

		var currentRoutes []Route
		if current != nil {
			currentRoutes = *current
		}

		next := make([]Route, 0, len(currentRoutes)+len(routes))
		next = append(next, currentRoutes...)
		next = append(next, routes...)

		if r.routes.CompareAndSwap(current, &next) {
			return
		}
	}
}

// validateRoute checks the arguments [Registry.Handle] mounts and records.
func validateRoute(pattern, summary string) error {
	if pattern == "" {
		return errPatternEmpty
	}

	if !utf8.ValidString(pattern) {
		return fmt.Errorf("%w: %q", errPatternInvalidUTF8, pattern)
	}

	if !utf8.ValidString(summary) {
		return fmt.Errorf("%w: %q", errSummaryInvalidUTF8, summary)
	}

	return nil
}

// nestedRoutes validates the child manifest and returns the rows to record,
// each prefixed by the mount's path. Nothing is recorded or mounted here: the
// caller mounts only after the whole manifest is accepted.
func (r *Registry) nestedRoutes(pattern string, child []Route) ([]Route, error) {
	if len(child) == 0 {
		return nil, nil
	}

	mountPath := pathOf(pattern)
	if !strings.HasSuffix(mountPath, "/") {
		return nil, fmt.Errorf("%w: %q", errMountNotSubtree, pattern)
	}

	taken := make(map[routeKey]struct{}, len(child))
	for _, route := range r.Routes() {
		taken[route.key()] = struct{}{}
	}

	nested := make([]Route, 0, len(child))

	for _, route := range child {
		err := validateNestedRoute(route)
		if err != nil {
			return nil, err
		}

		joined := Route{
			Method:  route.Method,
			Pattern: joinNestedPattern(mountPath, route.Pattern),
			Summary: route.Summary,
		}

		key := joined.key()
		if _, listed := taken[key]; listed {
			return nil, fmt.Errorf("%w: %q", errNestedRouteDuplicate, displayPattern(key.method, key.pattern))
		}

		taken[key] = struct{}{}

		nested = append(nested, joined)
	}

	return nested, nil
}

// validateNestedRoute checks one child-relative manifest row.
func validateNestedRoute(route Route) error {
	if route.Pattern == "" {
		return errChildPatternEmpty
	}

	if !strings.HasPrefix(route.Pattern, "/") {
		return fmt.Errorf("%w: %q", errChildPatternNotRelative, route.Pattern)
	}

	if !utf8.ValidString(route.Pattern) {
		return fmt.Errorf("%w: %q", errPatternInvalidUTF8, route.Pattern)
	}

	if !utf8.ValidString(route.Method) {
		return fmt.Errorf("%w: %q", errMethodInvalidUTF8, route.Method)
	}

	if !utf8.ValidString(route.Summary) {
		return fmt.Errorf("%w: %q", errSummaryInvalidUTF8, route.Summary)
	}

	return nil
}

// routeKey identifies a listing row: two rows with the same method and the same
// path render as the same endpoint, so they are duplicates regardless of
// summary.
type routeKey struct {
	method  string
	pattern string
}

// key normalizes a route for duplicate detection. A ServeMux pattern carries
// its method inside the pattern string ("GET /users/{id}") while a nested
// manifest row carries it in Method, so both are reduced to (method, path); a
// host-scoped pattern keeps its full form, since "example.com/x" is not the
// same endpoint as a host-less "/x".
func (route Route) key() routeKey {
	method := methodOf(route.Pattern)
	if method == "" {
		return routeKey{method: route.Method, pattern: route.Pattern}
	}

	path := strings.TrimLeft(route.Pattern[len(method):], " \t")
	if !strings.HasPrefix(path, "/") {
		return routeKey{method: method, pattern: route.Pattern}
	}

	return routeKey{method: method, pattern: path}
}

// displayPattern renders a route the way ServeMux writes a pattern: the method,
// when present, then the path.
func displayPattern(method, pattern string) string {
	if method == "" {
		return pattern
	}

	return method + " " + pattern
}

// joinNestedPattern joins a child-relative pattern to the mount's path:
// "/dashboard/" + "/version" is "/dashboard/version", and a child root
// "/" renders as the mount point's exact-match form "/dashboard/{$}".
func joinNestedPattern(mountPath, childPattern string) string {
	mount := strings.TrimSuffix(mountPath, "/")

	if childPattern == "/" {
		return mount + "/{$}"
	}

	return mount + "/" + strings.TrimPrefix(childPattern, "/")
}

// pathOf extracts the path segment of a ServeMux pattern — everything from the
// first '/' after any method and host — so nested child patterns can be joined
// to it. It returns "" for a pattern without a '/' (ServeMux rejects those
// before a route is recorded).
func pathOf(pattern string) string {
	rest := pattern
	if sep := strings.IndexAny(pattern, " \t"); sep >= 0 {
		rest = strings.TrimLeft(pattern[sep:], " \t")
	}

	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return ""
	}

	return rest[slash:]
}

// methodOf extracts the method segment of a ServeMux pattern: the first
// whitespace-delimited field when it contains no '/'. Patterns without a
// method ("example.com/" or "/users/{id}") return "".
func methodOf(pattern string) string {
	sep := strings.IndexAny(pattern, " \t")
	if sep < 1 {
		return ""
	}

	method := pattern[:sep]
	if strings.ContainsRune(method, '/') {
		return ""
	}

	return method
}

// writeCommitted writes a response body after the status line is committed;
// write failures cannot be surfaced to the client ("honest silence", the same
// convention as the root module's health and recovery body writes).
func writeCommitted(w io.Writer, body string) {
	_, _ = io.WriteString(w, body)
}
