package httputil

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	errorfamily "github.com/larsartmann/go-error-family"
)

// newNoOpHandler returns an http.HandlerFunc that does nothing.
func newNoOpHandler() http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
}

// newCountingHandler returns an http.HandlerFunc that sets called to true.
func newCountingHandler(called *bool) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*called = true
	})
}

// newTestRequest creates an httptest.Request with context and Origin header set.
func newTestRequest(method, path, origin string) *http.Request {
	req := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}

	return req
}

// newRecorder creates a new httptest.ResponseRecorder.
func newRecorder() *httptest.ResponseRecorder {
	return httptest.NewRecorder()
}

// newTestLogger returns a slog.Logger that writes to a discard buffer.
func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
}

// newAppendingHandler returns an http.HandlerFunc that appends val to s.
func newAppendingHandler(s *[]string, val string) http.HandlerFunc {
	return http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		*s = append(*s, val)
	})
}

// assertHeader checks that a response recorder has the expected header value.
func assertHeader(t *testing.T, rec *httptest.ResponseRecorder, key, want string) {
	t.Helper()

	if got := rec.Header().Get(key); got != want {
		t.Errorf("%s = %q, want %q", key, got, want)
	}
}

// newWriteStatusHandler returns an http.HandlerFunc that writes StatusOK and body.
func newWriteStatusHandler(body string) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	})
}

// newTypedBodyHandler returns an http.HandlerFunc that sets Content-Type and
// writes body with StatusOK. Used to construct content-typed handlers for
// compression tests that need a specific Content-Type to drive the
// incompressible-type filter.
func newTypedBodyHandler(contentType, body string) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	})
}

// newStatusOnlyHandler returns an http.HandlerFunc that writes only the given
// status code, without a body. Useful when a test asserts on rate-limit /
// status-only middleware behavior and the body is irrelevant.
func newStatusOnlyHandler(status int) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	})
}

// newWriteLargeBodyHandler returns an http.HandlerFunc that writes StatusOK
// and a body of size defaultCompressionMinSize+1, which is just above the
// compression threshold used in middleware tests.
func newWriteLargeBodyHandler() http.HandlerFunc {
	return newWriteStatusHandler(
		strings.Repeat("a", defaultCompressionMinSize+1),
	)
}

// newWriteBodyHandler returns an http.HandlerFunc that writes OK status and body.
func newWriteBodyHandler(body []byte) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
}

// newFlushHandler returns an http.HandlerFunc that writes "partial", flushes
// if the ResponseWriter implements http.Flusher, then writes " more".
func newFlushHandler() http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))

		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}

		_, _ = w.Write([]byte(" more"))
	})
}

// hijackRecorder is an httptest.ResponseRecorder that also implements http.Hijacker.
type hijackRecorder struct {
	*httptest.ResponseRecorder

	hijacked bool
}

func newHijackRecorder() *hijackRecorder {
	return &hijackRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (r *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	r.hijacked = true

	return nil, nil, nil
}

// errHijackFailed is the sentinel returned by failingHijacker.Hijack.
var errHijackFailed = errors.New("hijack failed")

// failingHijacker is an http.ResponseWriter that implements http.Hijacker
// whose Hijack always fails. Used to exercise the ErrCodeHijackFailed path.
type failingHijacker struct {
	*httptest.ResponseRecorder
}

func newFailingHijacker() failingHijacker {
	return failingHijacker{ResponseRecorder: httptest.NewRecorder()}
}

func (failingHijacker) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, errHijackFailed
}

// pushRecorder is an httptest.ResponseRecorder that also implements
// http.Pusher, recording the pushed target and options.
type pushRecorder struct {
	*httptest.ResponseRecorder

	pushedTarget string
	pushedOpts   *http.PushOptions
}

func newPushRecorder() *pushRecorder {
	return &pushRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (r *pushRecorder) Push(target string, opts *http.PushOptions) error {
	r.pushedTarget = target
	r.pushedOpts = opts

	return nil
}

// errPushFailed is the sentinel returned by failingPusher.Push.
var errPushFailed = errors.New("push failed")

// failingPusher is an http.ResponseWriter that implements http.Pusher whose
// Push always fails. Used to exercise the ErrCodePushFailed path.
type failingPusher struct {
	*httptest.ResponseRecorder
}

func newFailingPusher() failingPusher {
	return failingPusher{ResponseRecorder: httptest.NewRecorder()}
}

func (failingPusher) Push(_ string, _ *http.PushOptions) error {
	return errPushFailed
}

// headerOnlyWriter is an http.ResponseWriter that implements no optional
// interface at all — not even http.Flusher, which httptest.ResponseRecorder
// does implement. Used to exercise the unsupported-capability paths.
type headerOnlyWriter struct {
	header http.Header
	status int
}

func newHeaderOnlyWriter() *headerOnlyWriter {
	return &headerOnlyWriter{header: make(http.Header)}
}

func (w *headerOnlyWriter) Header() http.Header { return w.header }

func (w *headerOnlyWriter) WriteHeader(status int) {
	w.status = status
}

func (w *headerOnlyWriter) Write(body []byte) (int, error) {
	return len(body), nil
}

// deadlineRecorder is an http.ResponseWriter that implements the
// http.ResponseController deadline and full-duplex methods and records what
// reached it. httptest.ResponseRecorder implements none of them, so a wrapper
// without Unwrap answers http.ErrNotSupported on top of it.
type deadlineRecorder struct {
	*httptest.ResponseRecorder

	readDeadline  time.Time
	writeDeadline time.Time
	fullDuplex    bool
}

func newDeadlineRecorder() *deadlineRecorder {
	return &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (r *deadlineRecorder) SetReadDeadline(deadline time.Time) error {
	r.readDeadline = deadline

	return nil
}

func (r *deadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	r.writeDeadline = deadline

	return nil
}

func (r *deadlineRecorder) EnableFullDuplex() error {
	r.fullDuplex = true

	return nil
}

// errFlushFailed is the sentinel returned by failingFlusher.FlushError.
var errFlushFailed = errors.New("flush failed")

// failingFlusher is an http.ResponseWriter whose FlushError always fails.
// Used to prove a flush failure behind a wrapper reaches the caller.
type failingFlusher struct {
	*httptest.ResponseRecorder
}

func newFailingFlusher() failingFlusher {
	return failingFlusher{ResponseRecorder: httptest.NewRecorder()}
}

func (failingFlusher) FlushError() error {
	return errFlushFailed
}

// flushErrorRecorder implements FlushError and Flush separately and records
// which of the two ran, so a test can prove which one a caller reached.
type flushErrorRecorder struct {
	*httptest.ResponseRecorder

	viaError bool
	viaPlain bool
}

func newFlushErrorRecorder() *flushErrorRecorder {
	return &flushErrorRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (r *flushErrorRecorder) FlushError() error {
	r.viaError = true

	return nil
}

func (r *flushErrorRecorder) Flush() {
	r.viaPlain = true
}

// assertStatus checks that a response recorder has the expected status code.
func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()

	if rec.Code != want {
		t.Errorf("status = %d, want %d", rec.Code, want)
	}
}

// assertBody checks that a response recorder body matches the expected string.
func assertBody(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()

	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

// assertNegotiatedEncoding runs the negotiator on header, fails the test on
// negotiation failure, and verifies the result matches wantEncoding. The
// contextMsg is appended to the failure message to clarify the test intent
// (e.g. "gzip should be disabled by q=0").
func assertNegotiatedEncoding(
	t *testing.T,
	neg *negotiator,
	header, wantEncoding, contextMsg string,
) {
	t.Helper()

	encoding, _, ok := neg.negotiateEncoding(header)
	if !ok {
		t.Fatalf("negotiation failed: %s", contextMsg)
	}

	if encoding != wantEncoding {
		t.Errorf("encoding = %q, want %q (%s)", encoding, wantEncoding, contextMsg)
	}
}

// newTestNegotiator returns a negotiator built from the default writer
// factories, the standard fixture for negotiation tests. The
// AbsentEncodingFirstConfigured policy pins the pre-v1.2 absent-header
// behavior so the parsing-focused property and fuzz oracles (which treat an
// empty header as "any encoding acceptable") stay unchanged; the identity
// policy has its own focused tests in compression_negotiator_test.go.
func newTestNegotiator() *negotiator {
	return buildNegotiator(DefaultWriterFactories(), AbsentEncodingFirstConfigured)
}

// assertClassified verifies err belongs to wantFamily and that retryability
// matches wantRetryable. Used by error-classification tests across the
// recorder, hijack, and compression paths.
func assertClassified(t *testing.T, err error, wantFamily errorfamily.Family, wantRetryable bool) {
	t.Helper()

	if got := errorfamily.Classify(err); got != wantFamily {
		t.Errorf("Classify(err) = %v, want %v", got, wantFamily)
	}

	if got := errorfamily.IsRetryable(err); got != wantRetryable {
		t.Errorf("IsRetryable(err) = %v, want %v", got, wantRetryable)
	}
}

// assertValidationClassified verifies that a validation error carries the full
// errorfamily classification: sentinel matching via errors.Is, the
// Coded/Classified/Contextual interfaces, the expected code and domain, and
// the expected family.
func assertValidationClassified(
	t *testing.T,
	err, sentinel error,
	code Code,
	wantFamily errorfamily.Family,
) {
	t.Helper()

	if err == nil {
		t.Fatal("error = nil, want non-nil")
	}

	if !errors.Is(err, sentinel) {
		t.Errorf("errors.Is(err, sentinel) = false, want true (err = %v)", err)
	}

	coded, ok := errors.AsType[errorfamily.Coded](err)
	if !ok {
		t.Fatalf("error does not implement errorfamily.Coded: %v", err)
	}

	if got := coded.ErrorCode(); got != string(code) {
		t.Errorf("ErrorCode() = %q, want %q", got, string(code))
	}

	if _, ok := errors.AsType[errorfamily.Classified](err); !ok {
		t.Error("error does not implement errorfamily.Classified")
	}

	if _, ok := errors.AsType[errorfamily.Contextual](err); !ok {
		t.Error("error does not implement errorfamily.Contextual")
	}

	domain, ok := DomainOf(err)
	if !ok || domain != code.Domain() {
		t.Errorf("DomainOf(err) = %q, ok = %v; want %q, true", domain, ok, code.Domain())
	}

	assertClassified(t, err, wantFamily, wantFamily.IsRetryable())
}

// newRequestIDConfigForTest returns a RequestIDConfig with a stub ID
// generator and the supplied header names. Used by validation tests where
// the exact header field under test is the only varying input.
func newRequestIDConfigForTest(responseHeader, incomingHeader string) RequestIDConfig {
	return RequestIDConfig{
		ResponseHeader: responseHeader,
		IncomingHeader: incomingHeader,
		GenerateID:     func() string { return "id" },
	}
}

// newPanicHandler returns an http.HandlerFunc that panics with msg.
func newPanicHandler(msg string) http.HandlerFunc {
	return http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic(msg)
	})
}

// assertSliceEqual checks that two string slices are element-wise equal.
func assertSliceEqual(t *testing.T, got, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	for i, v := range want {
		if got[i] != v {
			t.Errorf("got[%d] = %q, want %q", i, got[i], v)
		}
	}
}

// newTestGetRequest returns a GET request for url via
// http.NewRequestWithContext, for test clients that take a *http.Request.
func newTestGetRequest(t *testing.T, url string) *http.Request {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("http.NewRequestWithContext: %v", err)
	}

	return req
}

// waitForTLS blocks until the TLS server at addr completes a handshake with
// cfg, failing the test on a startup error from errChan or if the deadline
// elapses. Prefer passing the resolved address from Server.ListenerAddr so a
// retried dial cannot race a different process onto a recycled port.
func waitForTLS(t *testing.T, errChan <-chan error, addr string, cfg *tls.Config) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 100 * time.Millisecond},
		Config:    cfg,
	}

	for time.Now().Before(deadline) {
		select {
		case err := <-errChan:
			t.Fatalf("server failed to start: %v", err)
		default:
		}

		conn, err := dialer.DialContext(context.Background(), "tcp", addr)
		if err == nil {
			_ = conn.Close()

			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("TLS server did not become ready within 3s")
}
