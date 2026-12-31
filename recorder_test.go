package httputil

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	errorfamily "github.com/larsartmann/go-error-family"
)

func TestResponseRecorder_DefaultStatus(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(httptest.NewRecorder())
	if recorder.Status() != 0 {
		t.Errorf("Status() = %d before WriteHeader, want 0", recorder.Status())
	}
}

func TestResponseRecorder_WriteHeader(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)
	recorder.WriteHeader(http.StatusNotFound)

	if recorder.Status() != http.StatusNotFound {
		t.Errorf("Status() = %d, want %d", recorder.Status(), http.StatusNotFound)
	}

	if inner.Code != http.StatusNotFound {
		t.Errorf("inner.Code = %d, want %d", inner.Code, http.StatusNotFound)
	}
}

func TestResponseRecorder_WriteSetsStatusOK(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)

	_, err := recorder.Write([]byte("hello"))
	if err != nil {
		t.Errorf("Write() error = %v", err)
	}

	if recorder.Status() != http.StatusOK {
		t.Errorf("Status() = %d after Write, want %d", recorder.Status(), http.StatusOK)
	}
}

func TestResponseRecorder_WriteHeaderOnlyOnce(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)
	recorder.WriteHeader(http.StatusCreated)
	recorder.WriteHeader(http.StatusInternalServerError)

	if recorder.Status() != http.StatusCreated {
		t.Errorf(
			"Status() = %d, want %d (first WriteHeader wins)",
			recorder.Status(),
			http.StatusCreated,
		)
	}
}

func TestChain(t *testing.T) {
	t.Parallel()

	var order []string

	middleware := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)

				next.ServeHTTP(w, r)
			})
		}
	}

	handler := newAppendingHandler(&order, "handler")

	Chain(
		handler,
		middleware("a"),
		middleware("b"),
		middleware("c"),
	).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	want := []string{"a", "b", "c", "handler"}
	assertSliceEqual(t, order, want)
}

func TestChain_ZeroMiddleware(t *testing.T) {
	t.Parallel()

	called := false
	handler := newCountingHandler(&called)

	Chain(
		handler,
	).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	if !called {
		t.Error("handler should be called with zero middleware")
	}
}

func TestChain_SingleMiddleware(t *testing.T) {
	t.Parallel()

	var order []string

	wrapper := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw")

			next.ServeHTTP(w, r)
		})
	}

	handler := newAppendingHandler(&order, "handler")

	Chain(
		handler,
		wrapper,
	).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	want := []string{"mw", "handler"}
	assertSliceEqual(t, order, want)
}

func TestResponseRecorder_WriteAfterWriteHeader(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)

	recorder.WriteHeader(http.StatusBadRequest)

	_, err := recorder.Write([]byte("error"))
	if err != nil {
		t.Errorf("Write() error = %v, want nil", err)
	}

	if recorder.Status() != http.StatusBadRequest {
		t.Errorf(
			"Status() = %d, want %d (WriteHeader wins)",
			recorder.Status(),
			http.StatusBadRequest,
		)
	}
}

func BenchmarkResponseRecorder(b *testing.B) {
	body := []byte("hello world benchmark test data")

	b.ReportAllocs()

	for b.Loop() {
		inner := httptest.NewRecorder()
		recorder := NewResponseRecorder(inner)
		_, _ = recorder.Write(body)
	}
}

func TestResponseRecorder_WroteHeader(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(httptest.NewRecorder())

	if recorder.WroteHeader() {
		t.Error("WroteHeader() = true before WriteHeader, want false")
	}

	recorder.WriteHeader(http.StatusOK)

	if !recorder.WroteHeader() {
		t.Error("WroteHeader() = false after WriteHeader, want true")
	}
}

func TestResponseRecorder_Flush_WithoutFlusherIsNoOp(t *testing.T) {
	t.Parallel()

	// httptest.NewRecorder implements http.Flusher, so the no-op branch needs
	// a writer that implements none of the optional interfaces.
	recorder := NewResponseRecorder(newHeaderOnlyWriter())
	recorder.Flush()

	if recorder.WroteHeader() {
		t.Error("Flush() on a writer without http.Flusher wrote a header, want a no-op")
	}
}

func TestResponseRecorder_Hijack_Unsupported(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(httptest.NewRecorder())

	conn, rw, err := recorder.Hijack()
	if conn != nil || rw != nil {
		t.Error("expected nil conn and rw for non-hijacker")
	}

	if err == nil {
		t.Fatal("expected error for non-hijacker")
	}
}

func TestResponseRecorder_UnwrapReturnsWrappedWriter(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()

	if got := NewResponseRecorder(inner).Unwrap(); got != inner {
		t.Errorf("Unwrap() = %v, want the wrapped writer %v", got, inner)
	}
}

func TestResponseRecorder_ResponseControllerSetReadDeadlineReachesWrappedWriter(t *testing.T) {
	t.Parallel()

	inner := newDeadlineRecorder()
	deadline := time.Now().Add(time.Minute)

	err := http.NewResponseController(NewResponseRecorder(inner)).SetReadDeadline(deadline)
	if err != nil {
		t.Fatalf("SetReadDeadline() error = %v, want nil", err)
	}

	if !inner.readDeadline.Equal(deadline) {
		t.Errorf("wrapped writer read deadline = %v, want %v", inner.readDeadline, deadline)
	}
}

func TestResponseRecorder_ResponseControllerSetWriteDeadlineReachesWrappedWriter(t *testing.T) {
	t.Parallel()

	inner := newDeadlineRecorder()
	deadline := time.Now().Add(time.Minute)

	err := http.NewResponseController(NewResponseRecorder(inner)).SetWriteDeadline(deadline)
	if err != nil {
		t.Fatalf("SetWriteDeadline() error = %v, want nil", err)
	}

	if !inner.writeDeadline.Equal(deadline) {
		t.Errorf("wrapped writer write deadline = %v, want %v", inner.writeDeadline, deadline)
	}
}

func TestResponseRecorder_ResponseControllerEnableFullDuplexReachesWrappedWriter(t *testing.T) {
	t.Parallel()

	inner := newDeadlineRecorder()

	err := http.NewResponseController(NewResponseRecorder(inner)).EnableFullDuplex()
	if err != nil {
		t.Fatalf("EnableFullDuplex() error = %v, want nil", err)
	}

	if !inner.fullDuplex {
		t.Error("EnableFullDuplex() did not reach the wrapped writer")
	}
}

// TestResponseRecorder_ResponseControllerWalksNestedRecorders covers a chain
// of recorders (a logging middleware inside a metrics middleware): the
// controller must follow every Unwrap link, not only the first.
func TestResponseRecorder_ResponseControllerWalksNestedRecorders(t *testing.T) {
	t.Parallel()

	inner := newDeadlineRecorder()
	deadline := time.Now().Add(time.Minute)
	outer := NewResponseRecorder(NewResponseRecorder(inner))

	err := http.NewResponseController(outer).SetWriteDeadline(deadline)
	if err != nil {
		t.Fatalf("SetWriteDeadline() through two recorders error = %v, want nil", err)
	}

	if !inner.writeDeadline.Equal(deadline) {
		t.Errorf("wrapped writer write deadline = %v, want %v", inner.writeDeadline, deadline)
	}
}

// TestResponseRecorder_ResponseControllerHijackReachesWrappedHijacker pins
// what Unwrap did NOT change: the recorder implements Hijacker itself, so the
// controller uses it directly and never needs the wrapped writer's Unwrap.
func TestResponseRecorder_ResponseControllerHijackReachesWrappedHijacker(t *testing.T) {
	t.Parallel()

	inner := newHijackRecorder()

	conn, _, err := http.NewResponseController(NewResponseRecorder(inner)).Hijack()
	if err != nil {
		t.Fatalf("Hijack() error = %v, want nil", err)
	}

	if conn != nil {
		t.Error("Hijack() conn = non-nil, want the wrapped hijacker's nil conn")
	}

	if !inner.hijacked {
		t.Error("Hijack() did not reach the wrapped hijacker")
	}
}

// TestResponseRecorder_ResponseControllerFlushReportsWrappedFlushFailure is
// the gap Unwrap alone cannot close: the recorder implements http.Flusher, so
// the controller calls its Flush() and never walks past it. FlushError is what
// surfaces the wrapped writer's failure.
func TestResponseRecorder_ResponseControllerFlushReportsWrappedFlushFailure(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(newFailingFlusher())

	err := http.NewResponseController(recorder).Flush()
	if err == nil {
		t.Fatal("Flush() error = nil, want the wrapped writer's flush failure")
	}

	if !errors.Is(err, errFlushFailed) {
		t.Errorf("Flush() error = %v, want errors.Is(err, errFlushFailed)", err)
	}

	assertClassified(t, err, errorfamily.Transient, true)
}

// TestResponseRecorder_ResponseControllerFlushUsesFlushErrorOverFlush proves
// the controller reaches the wrapped writer through the recorder's
// FlushError: a writer offering both methods must be flushed via FlushError.
// Without the recorder's FlushError the controller would call its Flush().
func TestResponseRecorder_ResponseControllerFlushUsesFlushErrorOverFlush(t *testing.T) {
	t.Parallel()

	inner := newFlushErrorRecorder()

	err := http.NewResponseController(NewResponseRecorder(inner)).Flush()
	if err != nil {
		t.Fatalf("Flush() error = %v, want nil", err)
	}

	if !inner.viaError || inner.viaPlain {
		t.Errorf(
			"wrapped writer reached via FlushError = %v, Flush = %v; want FlushError only",
			inner.viaError,
			inner.viaPlain,
		)
	}
}

func TestResponseRecorder_FlushError_FlusherOnlyWrappedWriterReturnsNil(t *testing.T) {
	t.Parallel()

	err := NewResponseRecorder(httptest.NewRecorder()).FlushError()
	if err != nil {
		t.Errorf("FlushError() error = %v, want nil for an http.Flusher", err)
	}
}

func TestResponseRecorder_FlushError_WithoutFlusherIsUnsupported(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(newHeaderOnlyWriter())

	err := recorder.FlushError()
	if err == nil {
		t.Fatal("FlushError() error = nil, want unsupported")
	}

	assertErrNotSupported(t, err)

	assertClassified(t, err, errorfamily.Infrastructure, false)

	coded, ok := errors.AsType[errorfamily.Coded](err)
	if !ok {
		t.Fatal("error does not implement Coded")
	}

	if coded.ErrorCode() != ErrCodeFlushUnsupported {
		t.Errorf("ErrorCode() = %q, want %q", coded.ErrorCode(), ErrCodeFlushUnsupported)
	}
}

// TestResponseRecorder_ResponseControllerDeadlinesWorkOnRealServer proves the
// consumer scenario end to end: on the real net/http writer, which supports
// the deadlines, a handler behind the recorder can set them.
func TestResponseRecorder_ResponseControllerDeadlinesWorkOnRealServer(t *testing.T) {
	t.Parallel()

	deadlineErrs := make(chan error, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		recorder := NewResponseRecorder(w)
		controller := http.NewResponseController(recorder)
		deadline := time.Now().Add(time.Minute)
		deadlineErrs <- errors.Join(
			controller.SetReadDeadline(deadline),
			controller.SetWriteDeadline(deadline),
		)

		_, _ = recorder.Write([]byte("ok"))
	})

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	res, err := server.Client().Do(newTestGetRequest(t, server.URL))
	if err != nil {
		t.Fatalf("GET %s: %v", server.URL, err)
	}

	body, err := io.ReadAll(res.Body)
	res.Body.Close()

	if err != nil {
		t.Fatalf("read response body: %v", err)
	}

	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}

	select {
	case err := <-deadlineErrs:
		if err != nil {
			t.Errorf("setting deadlines through the recorder on the real writer: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not report the deadline outcome")
	}
}
