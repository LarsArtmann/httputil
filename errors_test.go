package httputil

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	errorfamily "github.com/larsartmann/go-error-family"
)

func TestWrite_ReturnsNilError_OnSuccess(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)

	_, err := recorder.Write([]byte("hello"))
	if err != nil {
		t.Errorf("Write() error = %v, want nil", err)
	}
}

func TestWrite_ClassifiedAsTransient_OnFailure(t *testing.T) {
	t.Parallel()

	inner := &failingWriter{}
	recorder := NewResponseRecorder(inner)

	_, err := recorder.Write([]byte("hello"))
	if err == nil {
		t.Fatal("Write() error = nil, want non-nil")
	}

	assertClassified(t, err, errorfamily.Transient, true)
}

func TestWrite_HasErrorCode(t *testing.T) {
	t.Parallel()

	inner := &failingWriter{}
	recorder := NewResponseRecorder(inner)

	_, err := recorder.Write([]byte("hello"))

	classified, ok := errors.AsType[errorfamily.Coded](err)
	if !ok {
		t.Fatal("error does not implement Coded")
	}

	if classified.ErrorCode() != ErrCodeWriteFailed {
		t.Errorf("ErrorCode() = %q, want %q", classified.ErrorCode(), ErrCodeWriteFailed)
	}
}

func TestWrite_HasStatusContext(t *testing.T) {
	t.Parallel()

	inner := &failingWriter{}
	recorder := NewResponseRecorder(inner)

	_, err := recorder.Write([]byte("hello"))

	assertErrorContext(t, err, "status", "200")
}

func TestWrite_WrapsUnderlyingError(t *testing.T) {
	t.Parallel()

	inner := &failingWriter{}
	recorder := NewResponseRecorder(inner)

	_, err := recorder.Write([]byte("hello"))

	if !errors.Is(err, errWriteFailed) {
		t.Error("errors.Is(err, errWriteFailed) = false, want true")
	}
}

func TestWrite_VerboseFormat(t *testing.T) {
	t.Parallel()

	inner := &failingWriter{}
	recorder := NewResponseRecorder(inner)

	_, err := recorder.Write([]byte("hello"))

	verbose := fmt.Sprintf("%+v", err)
	if verbose == "" {
		t.Error("verbose format is empty")
	}

	if !strings.Contains(verbose, "write failed") {
		t.Errorf("verbose format %q does not describe the failure", verbose)
	}
}

func TestHijack_ReturnsError_WhenUnsupported(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)

	_, _, err := recorder.Hijack()
	if err == nil {
		t.Error("Hijack() error = nil, but httptest.Recorder doesn't support Hijack")
	}
}

func TestHijack_ClassifiedAsInfrastructure_WhenUnsupported(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)

	_, _, err := recorder.Hijack()
	if err == nil {
		t.Fatal("Hijack() error = nil, want non-nil")
	}

	assertClassified(t, err, errorfamily.Infrastructure, false)
}

func TestHijack_HasErrorCode_WhenUnsupported(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)

	_, _, err := recorder.Hijack()

	classified, ok := errors.AsType[errorfamily.Coded](err)
	if !ok {
		t.Fatal("error does not implement Coded")
	}

	if classified.ErrorCode() != ErrCodeHijackUnsupported {
		t.Errorf("ErrorCode() = %q, want %q", classified.ErrorCode(), ErrCodeHijackUnsupported)
	}
}

func TestHijack_ErrNotSupported_InErrorChain(t *testing.T) {
	t.Parallel()

	inner := httptest.NewRecorder()
	recorder := NewResponseRecorder(inner)

	_, _, err := recorder.Hijack()

	assertErrNotSupported(t, err)
}

// TestHijack_Failure_ClassifiedAsTransient covers the path where the
// underlying writer implements Hijacker but its Hijack() returns an error.
func TestHijack_Failure_ClassifiedAsTransient(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(newFailingHijacker())

	conn, rw, err := recorder.Hijack()
	if conn != nil || rw != nil {
		t.Error("expected nil conn and rw on hijack failure")
	}

	if err == nil {
		t.Fatal("Hijack() error = nil, want non-nil")
	}

	if !errors.Is(err, errHijackFailed) {
		t.Errorf("errors.Is(err, errHijackFailed) = false, want true")
	}

	assertClassified(t, err, errorfamily.Transient, true)

	coded, ok := errors.AsType[errorfamily.Coded](err)
	if !ok {
		t.Fatal("error does not implement Coded")
	}

	if coded.ErrorCode() != ErrCodeHijackFailed {
		t.Errorf("ErrorCode() = %q, want %q", coded.ErrorCode(), ErrCodeHijackFailed)
	}
}

// TestFlushError_Failure_ClassifiedAsTransient covers the path where the
// wrapped writer's FlushError returns an error.
func TestFlushError_Failure_ClassifiedAsTransient(t *testing.T) {
	t.Parallel()

	err := NewResponseRecorder(newFailingFlusher()).FlushError()
	if err == nil {
		t.Fatal("FlushError() error = nil, want non-nil")
	}

	if !errors.Is(err, errFlushFailed) {
		t.Errorf("errors.Is(err, errFlushFailed) = false, want true")
	}

	assertClassified(t, err, errorfamily.Transient, true)

	coded, ok := errors.AsType[errorfamily.Coded](err)
	if !ok {
		t.Fatal("error does not implement Coded")
	}

	if coded.ErrorCode() != ErrCodeFlushFailed {
		t.Errorf("ErrorCode() = %q, want %q", coded.ErrorCode(), ErrCodeFlushFailed)
	}
}

// TestFlushError_Unsupported_ClassifiedAsInfrastructure covers a writer
// chain without any http.Flusher: the outcome keeps http.ErrNotSupported in
// its chain, the contract http.ResponseController callers test for.
func TestFlushError_Unsupported_ClassifiedAsInfrastructure(t *testing.T) {
	t.Parallel()

	err := NewResponseRecorder(newHeaderOnlyWriter()).FlushError()
	if err == nil {
		t.Fatal("FlushError() error = nil, want non-nil")
	}

	assertErrNotSupported(t, err)

	assertClassified(t, err, errorfamily.Infrastructure, false)
}

func TestPush_SatisfiesPusher_OnResponseRecorder(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(newPushRecorder())

	if _, ok := any(recorder).(http.Pusher); !ok {
		t.Error("(*ResponseRecorder) does not implement http.Pusher, want the interface preserved")
	}
}

func TestPush_DelegatesTargetAndOptions(t *testing.T) {
	t.Parallel()

	inner := newPushRecorder()
	recorder := NewResponseRecorder(inner)

	opts := &http.PushOptions{Method: http.MethodGet}
	err := recorder.Push("/app.css", opts)
	if err != nil {
		t.Fatalf("Push() error = %v, want nil", err)
	}

	if inner.pushedTarget != "/app.css" {
		t.Errorf("pushedTarget = %q, want %q", inner.pushedTarget, "/app.css")
	}

	if inner.pushedOpts != opts {
		t.Error("pushedOpts pointer not forwarded verbatim")
	}
}

func TestPush_ReturnsError_WhenUnsupported(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(httptest.NewRecorder())

	err := recorder.Push("/app.css", nil)
	if err == nil {
		t.Error("Push() error = nil, but httptest.Recorder doesn't support Push")
	}
}

func TestPush_ClassifiedAsInfrastructure_WhenUnsupported(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(httptest.NewRecorder())

	err := recorder.Push("/app.css", nil)
	if err == nil {
		t.Fatal("Push() error = nil, want non-nil")
	}

	assertClassified(t, err, errorfamily.Infrastructure, false)
}

func TestPush_HasErrorCode_WhenUnsupported(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(httptest.NewRecorder())

	err := recorder.Push("/app.css", nil)

	coded, ok := errors.AsType[errorfamily.Coded](err)
	if !ok {
		t.Fatal("error does not implement Coded")
	}

	if coded.ErrorCode() != ErrCodePushUnsupported {
		t.Errorf("ErrorCode() = %q, want %q", coded.ErrorCode(), ErrCodePushUnsupported)
	}
}

func TestPush_ErrNotSupported_InErrorChain(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(httptest.NewRecorder())

	err := recorder.Push("/app.css", nil)

	assertErrNotSupported(t, err)
}

// TestPush_Failure_ClassifiedAsTransient covers the path where the underlying
// writer implements Pusher but its Push() returns an error.
func TestPush_Failure_ClassifiedAsTransient(t *testing.T) {
	t.Parallel()

	recorder := NewResponseRecorder(newFailingPusher())

	err := recorder.Push("/app.css", nil)
	if err == nil {
		t.Fatal("Push() error = nil, want non-nil")
	}

	if !errors.Is(err, errPushFailed) {
		t.Errorf("errors.Is(err, errPushFailed) = false, want true")
	}

	assertClassified(t, err, errorfamily.Transient, true)

	coded, ok := errors.AsType[errorfamily.Coded](err)
	if !ok {
		t.Fatal("error does not implement Coded")
	}

	if coded.ErrorCode() != ErrCodePushFailed {
		t.Errorf("ErrorCode() = %q, want %q", coded.ErrorCode(), ErrCodePushFailed)
	}
}

func assertErrorContext(t *testing.T, err error, key, want string) {
	t.Helper()

	contextual, ok := errors.AsType[errorfamily.Contextual](err)
	if !ok {
		t.Fatal("error does not implement Contextual")
	}

	ctx := contextual.ErrorContext()
	if ctx[key] != want {
		t.Errorf("context[%q] = %q, want %q", key, ctx[key], want)
	}
}

func assertErrNotSupported(t *testing.T, err error) {
	t.Helper()

	if !errors.Is(err, http.ErrNotSupported) {
		t.Error("errors.Is(err, http.ErrNotSupported) = false, want true")
	}
}

var errWriteFailed = errors.New("write failed")

type failingWriter struct {
	http.ResponseWriter
}

func (f *failingWriter) Write(b []byte) (int, error) {
	return 0, errWriteFailed
}

func TestRegisterErrorClassifications_RegistersStdlibSentinels(t *testing.T) {
	t.Parallel()

	RegisterErrorClassifications()

	if family := errorfamily.Classify(http.ErrNotSupported); family != errorfamily.Infrastructure {
		t.Errorf("Classify(ErrNotSupported) = %v, want Infrastructure", family)
	}

	if family := errorfamily.Classify(
		http.ErrSkipAltProtocol,
	); family != errorfamily.Infrastructure {
		t.Errorf("Classify(ErrSkipAltProtocol) = %v, want Infrastructure", family)
	}

	if family := errorfamily.Classify(http.ErrAbortHandler); family != errorfamily.Transient {
		t.Errorf("Classify(ErrAbortHandler) = %v, want Transient", family)
	}

	if family := errorfamily.Classify(http.ErrNoCookie); family != errorfamily.Rejection {
		t.Errorf(
			"Classify(ErrNoCookie) = %v, want Rejection (deterministic absence, retry cannot succeed)",
			family,
		)
	}

	if family := errorfamily.Classify(http.ErrNoLocation); family != errorfamily.Rejection {
		t.Errorf(
			"Classify(ErrNoLocation) = %v, want Rejection (deterministic absence, retry cannot succeed)",
			family,
		)
	}
}
