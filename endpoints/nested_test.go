package endpoints

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// newSubtreeHandler answers every path it is reached at, standing in for a
// handler that owns its own route table.
func newSubtreeHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("subtree " + r.URL.Path))
	})
}

// newDashboardManifest is the shape a library UI publishes: child-relative
// patterns with the method carried separately.
func newDashboardManifest() []Route {
	return []Route{
		{Method: http.MethodGet, Pattern: "/", Summary: "Dashboard root"},
		{Method: http.MethodGet, Pattern: "/-/versionz", Summary: "Build info"},
	}
}

func TestHandleNested_MountsSubtreeOnceAndRecordsMountAndManifest(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(
		mux,
		"/dashboard/",
		newSubtreeHandler(),
		"Event-store UI",
		newDashboardManifest(),
	)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard/-/versionz", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	if got, want := rec.Body.String(), "subtree /dashboard/-/versionz"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}

	want := []Route{
		{Method: "", Pattern: "/dashboard/", Summary: "Event-store UI"},
		{Method: "GET", Pattern: "/dashboard/-/versionz", Summary: "Build info"},
		{Method: "GET", Pattern: "/dashboard/{$}", Summary: "Dashboard root"},
	}
	got := registry.Routes()

	if len(got) != len(want) {
		t.Fatalf("len(Routes()) = %d, want %d: %+v", len(got), len(want), got)
	}

	for i, route := range want {
		if got[i] != route {
			t.Errorf("Routes()[%d] = %+v, want %+v", i, got[i], route)
		}
	}
}

func TestHandleNested_ChildRoot_RendersExactMatchForm(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	err := registry.HandleNested(
		http.NewServeMux(),
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "/"}},
	)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	routes := registry.Routes()

	if len(routes) != 2 {
		t.Fatalf("len(Routes()) = %d, want 2: %+v", len(routes), routes)
	}

	if got, want := routes[1].Pattern, "/dashboard/{$}"; got != want {
		t.Errorf("child root pattern = %q, want %q", got, want)
	}
}

func TestHandleNested_RecordsChildMethodSeparatelyFromPattern(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	err := registry.HandleNested(
		http.NewServeMux(),
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodPost, Pattern: "/-/reload", Summary: "Reload"}},
	)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	routes := registry.Routes()

	if got, want := routes[1], (Route{Method: "POST", Pattern: "/dashboard/-/reload", Summary: "Reload"}); got != want {
		t.Errorf("manifest row = %+v, want %+v", got, want)
	}
}

func TestHandleNested_MethodMount_KeepsMethodOnMountRowOnly(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	err := registry.HandleNested(
		http.NewServeMux(),
		"GET /dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "/-/versionz"}},
	)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	routes := registry.Routes()

	if got, want := routes[1], (Route{Method: "GET", Pattern: "GET /dashboard/"}); got != want {
		t.Errorf("mount row = %+v, want %+v", got, want)
	}

	if got, want := routes[0].Pattern, "/dashboard/-/versionz"; got != want {
		t.Errorf("manifest pattern = %q, want %q (the mount's method is not repeated)", got, want)
	}
}

func TestHandleNested_HostMount_JoinsThePathSegment(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	err := registry.HandleNested(
		http.NewServeMux(),
		"example.com/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "/-/versionz"}},
	)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	routes := registry.Routes()

	if got, want := routes[0].Pattern, "/dashboard/-/versionz"; got != want {
		t.Errorf("manifest pattern = %q, want %q", got, want)
	}

	if got, want := routes[1].Pattern, "example.com/dashboard/"; got != want {
		t.Errorf("mount pattern = %q, want %q", got, want)
	}
}

func TestHandleNested_EmptyManifest_RecordsTheMountAlone(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(mux, "/dashboard/", newSubtreeHandler(), "Event-store UI", nil)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	routes := registry.Routes()

	if len(routes) != 1 {
		t.Fatalf("len(Routes()) = %d, want 1: %+v", len(routes), routes)
	}

	if got, want := routes[0], (Route{Method: "", Pattern: "/dashboard/", Summary: "Event-store UI"}); got != want {
		t.Errorf("mount row = %+v, want %+v", got, want)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard/anything", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestHandleNested_NilMux_ReturnsErrMuxNil(t *testing.T) {
	t.Parallel()

	err := NewRegistry().HandleNested(nil, "/dashboard/", newSubtreeHandler(), "", newDashboardManifest())

	if !errors.Is(err, errMuxNil) {
		t.Errorf("err = %v, want errMuxNil", err)
	}
}

func TestHandleNested_NilHandler_ReturnsErrHandlerNil(t *testing.T) {
	t.Parallel()

	err := NewRegistry().HandleNested(http.NewServeMux(), "/dashboard/", nil, "", newDashboardManifest())

	if !errors.Is(err, errHandlerNil) {
		t.Errorf("err = %v, want errHandlerNil", err)
	}
}

func TestHandleNested_EmptyMountPattern_ReturnsErrPatternEmpty(t *testing.T) {
	t.Parallel()

	err := NewRegistry().HandleNested(http.NewServeMux(), "", newSubtreeHandler(), "", newDashboardManifest())

	if !errors.Is(err, errPatternEmpty) {
		t.Errorf("err = %v, want errPatternEmpty", err)
	}
}

func TestHandleNested_InvalidUTF8MountPattern_ReturnsError(t *testing.T) {
	t.Parallel()

	err := NewRegistry().HandleNested(http.NewServeMux(), "/dash\xff/", newSubtreeHandler(), "", nil)

	if !errors.Is(err, errPatternInvalidUTF8) {
		t.Errorf("err = %v, want errPatternInvalidUTF8", err)
	}
}

func TestHandleNested_InvalidUTF8MountSummary_ReturnsError(t *testing.T) {
	t.Parallel()

	err := NewRegistry().HandleNested(http.NewServeMux(), "/dashboard/", newSubtreeHandler(), "bad\xffsummary", nil)

	if !errors.Is(err, errSummaryInvalidUTF8) {
		t.Errorf("err = %v, want errSummaryInvalidUTF8", err)
	}
}

func TestHandleNested_MountWithoutTrailingSlash_RejectsManifestAndMountsNothing(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(mux, "/dashboard", newSubtreeHandler(), "", newDashboardManifest())

	if !errors.Is(err, errMountNotSubtree) {
		t.Errorf("err = %v, want errMountNotSubtree", err)
	}

	if routes := registry.Routes(); len(routes) != 0 {
		t.Errorf("routes = %+v, want none recorded", routes)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d (the mount must not be registered)", rec.Code, http.StatusNotFound)
	}
}

func TestHandleNested_ChildPatternEmpty_RejectsManifestAndMountsNothing(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(mux, "/dashboard/", newSubtreeHandler(), "", []Route{{Method: http.MethodGet}})

	if !errors.Is(err, errChildPatternEmpty) {
		t.Errorf("err = %v, want errChildPatternEmpty", err)
	}

	assertNestedRegistrationRejected(t, registry, mux)
}

func TestHandleNested_ChildPatternNotRelative_RejectsManifest(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(
		mux,
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "GET /-/versionz"}},
	)

	if !errors.Is(err, errChildPatternNotRelative) {
		t.Errorf("err = %v, want errChildPatternNotRelative", err)
	}

	assertNestedRegistrationRejected(t, registry, mux)
}

func TestHandleNested_InvalidUTF8ChildPattern_RejectsManifest(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(
		mux,
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "/-/vers\xffionz"}},
	)

	if !errors.Is(err, errPatternInvalidUTF8) {
		t.Errorf("err = %v, want errPatternInvalidUTF8", err)
	}

	assertNestedRegistrationRejected(t, registry, mux)
}

func TestHandleNested_InvalidUTF8ChildMethod_RejectsManifest(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(
		mux,
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: "GE\xffT", Pattern: "/-/versionz"}},
	)

	if !errors.Is(err, errMethodInvalidUTF8) {
		t.Errorf("err = %v, want errMethodInvalidUTF8", err)
	}

	assertNestedRegistrationRejected(t, registry, mux)
}

func TestHandleNested_InvalidUTF8ChildSummary_RejectsManifest(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(
		mux,
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "/-/versionz", Summary: "bad\xffsummary"}},
	)

	if !errors.Is(err, errSummaryInvalidUTF8) {
		t.Errorf("err = %v, want errSummaryInvalidUTF8", err)
	}

	assertNestedRegistrationRejected(t, registry, mux)
}

func TestHandleNested_DuplicateChildPattern_ReturnsErrorNamingIt(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	err := registry.HandleNested(
		http.NewServeMux(),
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{
			{Method: http.MethodGet, Pattern: "/-/versionz"},
			{Method: http.MethodGet, Pattern: "/-/versionz", Summary: "again"},
		},
	)

	if !errors.Is(err, errNestedRouteDuplicate) {
		t.Fatalf("err = %v, want errNestedRouteDuplicate", err)
	}

	if !strings.Contains(err.Error(), `"GET /dashboard/-/versionz"`) {
		t.Errorf("err = %v, want the joined pattern quoted", err)
	}

	if routes := registry.Routes(); len(routes) != 0 {
		t.Errorf("routes = %+v, want none recorded", routes)
	}
}

func TestHandleNested_SamePatternDifferentMethods_AreBothRecorded(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	err := registry.HandleNested(
		http.NewServeMux(),
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{
			{Method: http.MethodGet, Pattern: "/-/reload"},
			{Method: http.MethodPost, Pattern: "/-/reload"},
		},
	)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	if got := len(registry.Routes()); got != 3 {
		t.Errorf("len(Routes()) = %d, want 3 (mount plus two methods)", got)
	}
}

func TestHandleNested_DuplicateOfRecordedRoute_ReturnsErrorNamingIt(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	if err := registry.Handle(mux, "GET /dashboard/-/versionz", http.NotFoundHandler(), ""); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	before := registry.Routes()

	err := registry.HandleNested(
		mux,
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "/-/versionz"}},
	)

	if !errors.Is(err, errNestedRouteDuplicate) {
		t.Fatalf("err = %v, want errNestedRouteDuplicate", err)
	}

	if !strings.Contains(err.Error(), `"GET /dashboard/-/versionz"`) {
		t.Errorf("err = %v, want the joined pattern quoted", err)
	}

	if got := registry.Routes(); len(got) != len(before) {
		t.Errorf("len(Routes()) = %d, want %d (rejection must not record)", len(got), len(before))
	}
}

func TestHandleNested_DoesNotMountChildPatterns(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	err := registry.HandleNested(
		mux,
		"/dashboard/",
		newSubtreeHandler(),
		"",
		newDashboardManifest(),
	)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	// A consumer that overrides one child route on the parent mux must not
	// collide with the manifest: the child patterns were never registered.
	err = registry.Handle(mux, "GET /dashboard/-/dashboard.css", http.NotFoundHandler(), "Accent override")
	if err != nil {
		t.Fatalf("overriding a child route returned error: %v", err)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard/-/dashboard.css", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d (the override must win)", rec.Code, http.StatusNotFound)
	}
}

func TestHandleNested_ConcurrentRegistrations_AreRaceFree(t *testing.T) {
	t.Parallel()

	const (
		writers   = 8
		perWriter = 5
	)

	registry := NewRegistry()
	mux := http.NewServeMux()

	var wg sync.WaitGroup

	for writer := range writers {
		wg.Go(func() {
			for i := range perWriter {
				mount := fmt.Sprintf("/w%d-%d/", writer, i)

				err := registry.HandleNested(
					mux,
					mount,
					newSubtreeHandler(),
					"",
					[]Route{{Method: http.MethodGet, Pattern: "/-/versionz"}},
				)
				if err != nil {
					t.Errorf("HandleNested(%q) returned error: %v", mount, err)

					return
				}
			}
		})
	}

	for range writers {
		wg.Go(func() {
			for range perWriter {
				routes := registry.Routes()

				// Each nested registration publishes one snapshot, so a
				// mount row is never listed without its manifest row.
				for _, route := range routes {
					if route.Pattern == "/-/versionz" {
						t.Errorf("manifest row %+v leaked without its mount prefix", route)
					}
				}
			}
		})
	}

	wg.Wait()

	if got, want := len(registry.Routes()), writers*perWriter*2; got != want {
		t.Errorf("len(Routes()) = %d, want %d", got, want)
	}
}

// assertNestedRegistrationRejected checks that a rejected nested registration
// left neither a listing row nor a mounted handler behind.
func assertNestedRegistrationRejected(t *testing.T, registry *Registry, mux *http.ServeMux) {
	t.Helper()

	if routes := registry.Routes(); len(routes) != 0 {
		t.Errorf("routes = %+v, want none recorded", routes)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard/", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d (the mount must not be registered)", rec.Code, http.StatusNotFound)
	}
}

func TestHandleNested_HostScopedRecordedRoute_IsNotAChildDuplicate(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	// A host-scoped pattern is a different endpoint from a host-less row with
	// the same path and method, so it must not shadow the child manifest.
	if err := registry.Handle(mux, "GET example.com/dashboard/-/versionz", http.NotFoundHandler(), ""); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	err := registry.HandleNested(
		mux,
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "/-/versionz"}},
	)
	if err != nil {
		t.Fatalf("HandleNested returned error: %v", err)
	}

	if got := len(registry.Routes()); got != 3 {
		t.Errorf("len(Routes()) = %d, want 3", got)
	}
}

func TestHandleNested_DuplicateMountPattern_ReturnsMuxRejectionAndRecordsNothing(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	if err := registry.Handle(mux, "GET /dashboard/", http.NotFoundHandler(), ""); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	before := registry.Routes()

	err := registry.HandleNested(
		mux,
		"GET /dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{{Method: http.MethodGet, Pattern: "/-/versionz"}},
	)

	rejected, ok := errors.AsType[*muxRejectedError](err)
	if !ok {
		t.Fatalf("err = %v, want *muxRejectedError", err)
	}

	if rejected.pattern != "GET /dashboard/" {
		t.Errorf("rejected.pattern = %q, want %q", rejected.pattern, "GET /dashboard/")
	}

	if got := registry.Routes(); len(got) != len(before) {
		t.Errorf("len(Routes()) = %d, want %d (rejection must not record)", len(got), len(before))
	}
}

func TestHandleNested_DuplicateMethodLessChild_NamesThePatternWithoutMethod(t *testing.T) {
	t.Parallel()

	err := NewRegistry().HandleNested(
		http.NewServeMux(),
		"/dashboard/",
		newSubtreeHandler(),
		"",
		[]Route{
			{Pattern: "/-/x"},
			{Pattern: "/-/x", Summary: "again"},
		},
	)

	if !errors.Is(err, errNestedRouteDuplicate) {
		t.Fatalf("err = %v, want errNestedRouteDuplicate", err)
	}

	if !strings.Contains(err.Error(), `"/dashboard/-/x"`) {
		t.Errorf("err = %v, want the pattern quoted with no method prefix", err)
	}
}

func TestHandleNested_MountWithoutPath_RejectsManifest(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	mux := http.NewServeMux()

	// "GET" alone has no path, so there is nothing to join a child to; the
	// subtree guard rejects it before ServeMux would.
	err := registry.HandleNested(mux, "GET", newSubtreeHandler(), "", []Route{{Pattern: "/-/x"}})

	if !errors.Is(err, errMountNotSubtree) {
		t.Errorf("err = %v, want errMountNotSubtree", err)
	}

	assertNestedRegistrationRejected(t, registry, mux)
}
