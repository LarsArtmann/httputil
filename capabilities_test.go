package httputil

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDetectCapabilitiesRecorderHasFlusherOnly(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	caps := DetectCapabilities(rec)

	if caps.Hijacker {
		t.Error("expected Hijacker=false for httptest.ResponseRecorder")
	}

	if !caps.Flusher {
		t.Error("expected Flusher=true for httptest.ResponseRecorder")
	}

	if caps.Pusher {
		t.Error("expected Pusher=false for httptest.ResponseRecorder")
	}
}

func TestDetectCapabilitiesReportsFalseForBasicWriter(t *testing.T) {
	t.Parallel()

	w := &bareResponseWriter{}
	caps := DetectCapabilities(w)

	if caps.Hijacker {
		t.Error("expected Hijacker=false for bare writer")
	}

	if caps.Flusher {
		t.Error("expected Flusher=false for bare writer")
	}

	if caps.Pusher {
		t.Error("expected Pusher=false for bare writer")
	}
}

func TestDetectCapabilitiesThroughResponseWrapper(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	wrapped := newResponseWrapper(rec)
	caps := DetectCapabilities(&wrapped)

	if !caps.Hijacker {
		t.Error("expected Hijacker=true through responseWrapper")
	}

	if !caps.Flusher {
		t.Error("expected Flusher=true through responseWrapper")
	}

	if !caps.Pusher {
		t.Error("expected Pusher=true through responseWrapper")
	}
}

func TestDetectCapabilitiesReportsPusherForPushCapableWriter(t *testing.T) {
	t.Parallel()

	caps := DetectCapabilities(newPushRecorder())

	if !caps.Pusher {
		t.Error("expected Pusher=true for pushRecorder")
	}

	if caps.Hijacker {
		t.Error("expected Hijacker=false for pushRecorder")
	}
}

// TestResponseWrapper_PushDelegatesTargetAndOptions executes the delegation
// body itself: TestDetectCapabilitiesThroughResponseWrapper only proves the
// method exists (an interface assertion), and TestChain_Compression_PreservesPusher
// used to pass through Compression's identity short-circuit, so a Push that
// returned nil without delegating kept the whole suite green (found 2026-12-31).
func TestResponseWrapper_PushDelegatesTargetAndOptions(t *testing.T) {
	t.Parallel()

	rec := newPushRecorder()
	wrapped := newResponseWrapper(rec)
	opts := &http.PushOptions{Header: http.Header{"X-Push-Id": []string{"7"}}}

	var pusher http.Pusher = &wrapped
	err := pusher.Push("/app.css", opts)
	if err != nil {
		t.Fatalf("Push() error = %v, want nil", err)
	}

	if rec.pushedTarget != "/app.css" {
		t.Errorf("pushedTarget = %q, want %q", rec.pushedTarget, "/app.css")
	}

	if rec.pushedOpts != opts {
		t.Errorf("pushedOpts = %p, want the caller's options %p", rec.pushedOpts, opts)
	}
}

type bareResponseWriter struct{}

func (w *bareResponseWriter) Header() http.Header {
	return http.Header{}
}

func (w *bareResponseWriter) Write(_ []byte) (int, error) {
	return 0, nil
}

func (w *bareResponseWriter) WriteHeader(_ int) {}
