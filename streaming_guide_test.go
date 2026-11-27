package httputil

import (
	"bufio"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// streamingProbeRelease ends a probe handler after the caller has read the
// first event, proving the event arrived before the response completed.
type streamingProbeRelease chan struct{}

// newStreamingProbeServer serves handler on a real HTTP server and closes it
// with the test.
func newStreamingProbeServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server
}

// firstStreamingEvent performs a gzip-accepting GET and returns the first
// body line, the Content-Encoding header, and how long the line took.
func firstStreamingEvent(t *testing.T, url string) (string, string, time.Duration) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	req.Header.Set("Accept-Encoding", "gzip")

	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	var body io.Reader = resp.Body
	if resp.Header.Get("Content-Encoding") == "gzip" {
		reader, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatalf("new gzip reader: %v", err)
		}

		body = reader
	}

	line, err := bufio.NewReader(body).ReadString('\n')
	if err != nil {
		t.Fatalf("read first event: %v", err)
	}

	return strings.TrimSpace(line), resp.Header.Get("Content-Encoding"), time.Since(start)
}

// newStreamingProbeHandler writes one event of the given size, flushes it,
// and writes a second event only once release closes.
func newStreamingProbeHandler(release streamingProbeRelease, size int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: "+strings.Repeat("a", size)+"\n\n")
		w.(http.Flusher).Flush()

		select {
		case <-release:
		case <-r.Context().Done():
			return
		}

		_, _ = io.WriteString(w, "data: done\n\n")
		w.(http.Flusher).Flush()
	})
}

// TestStreamingGuide_LargeEventIsCompressedAndArrivesOnFlush pins the
// streaming guide's Compression row: an event at or above MinSize is gzipped,
// and the flushed event reaches the client while the handler is still open.
func TestStreamingGuide_LargeEventIsCompressedAndArrivesOnFlush(t *testing.T) {
	t.Parallel()

	release := make(streamingProbeRelease)
	defer close(release)

	server := newStreamingProbeServer(
		t,
		Compression(DefaultCompressionConfig())(newStreamingProbeHandler(release, 2000)),
	)

	line, encoding, elapsed := firstStreamingEvent(t, server.URL)

	if encoding != "gzip" {
		t.Errorf("Content-Encoding = %q, want gzip (the event is above MinSize)", encoding)
	}

	if !strings.HasPrefix(line, "data: aaaa") || len(line) != len("data: ")+2000 {
		t.Errorf("first event = %d bytes, want %d", len(line), len("data: ")+2000)
	}

	if elapsed > time.Second {
		t.Errorf("first event arrived after %v, want it before the handler finished (release still open)", elapsed)
	}
}

// TestStreamingGuide_SmallEventPassesUncompressed pins the second half of
// the Compression row: an event below MinSize is not compressed.
func TestStreamingGuide_SmallEventPassesUncompressed(t *testing.T) {
	t.Parallel()

	release := make(streamingProbeRelease)
	defer close(release)

	server := newStreamingProbeServer(t, Compression(DefaultCompressionConfig())(newStreamingProbeHandler(release, 10)))

	line, encoding, _ := firstStreamingEvent(t, server.URL)

	if encoding != "" {
		t.Errorf("Content-Encoding = %q, want empty (the event is below MinSize)", encoding)
	}

	if !strings.HasPrefix(line, "data: aaaa") {
		t.Errorf("first event = %q, want it to start with data:", line)
	}
}

// TestStreamingGuide_ExcludedContentTypePassesUncompressed pins the guide's
// recommended fix: listing text/event-stream keeps a large event uncompressed.
func TestStreamingGuide_ExcludedContentTypePassesUncompressed(t *testing.T) {
	t.Parallel()

	release := make(streamingProbeRelease)
	defer close(release)

	cfg := DefaultCompressionConfig()
	cfg.IncompressibleTypes = append(DefaultIncompressibleTypes(), "text/event-stream")
	server := newStreamingProbeServer(t, Compression(cfg)(newStreamingProbeHandler(release, 2000)))

	line, encoding, _ := firstStreamingEvent(t, server.URL)

	if encoding != "" {
		t.Errorf("Content-Encoding = %q, want empty for an excluded content type", encoding)
	}

	if !strings.HasPrefix(line, "data: aaaa") {
		t.Errorf("first event = %q, want it to start with data:", line)
	}
}

// TestStreamingGuide_LoggingChainDeliversEvents pins that Logging in front of
// Compression does not buffer a flushed event.
func TestStreamingGuide_LoggingChainDeliversEvents(t *testing.T) {
	t.Parallel()

	release := make(streamingProbeRelease)
	defer close(release)

	logger := newTestLogger()
	handler := Chain(
		newStreamingProbeHandler(release, 10),
		Logging(logger),
		Compression(DefaultCompressionConfig()),
	)
	server := newStreamingProbeServer(t, handler)

	line, _, elapsed := firstStreamingEvent(t, server.URL)

	if !strings.HasPrefix(line, "data: aaaa") {
		t.Errorf("first event = %q, want it to start with data:", line)
	}

	if elapsed > time.Second {
		t.Errorf("first event arrived after %v through Logging, want it before the handler finished", elapsed)
	}
}

// TestStreamingGuide_DefaultWriteTimeoutIsThirtySeconds pins the trap the
// guide names: the default server config cuts any response after 30 seconds.
func TestStreamingGuide_DefaultWriteTimeoutIsThirtySeconds(t *testing.T) {
	t.Parallel()

	if got := DefaultServerConfig().WriteTimeout; got != defaultWriteTimeoutSeconds*time.Second {
		t.Errorf("DefaultServerConfig().WriteTimeout = %v, want %ds", got, defaultWriteTimeoutSeconds)
	}
}
