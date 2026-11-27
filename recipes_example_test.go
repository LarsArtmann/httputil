package httputil_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/larsartmann/httputil"
)

// recipeMaxBodyBytes caps request bodies in the browser recipe: 1 MiB.
const recipeMaxBodyBytes int64 = 1 << 20

// recipeTrackedKeys caps the rate limiter's key table in the browser recipe.
const recipeTrackedKeys uint = 10000

// recipeKeyTTL evicts idle rate-limit keys after this long.
const recipeKeyTTL = 15 * time.Minute

// Example_recipes_loopbackTool is the whole chain for a tool, daemon or
// internal job that only receives traffic from its own process or from
// localhost. Nothing is browser-facing, so there is no CORS, CSRF or nonce.
func Example_recipes_loopbackTool() {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	stack := httputil.NewMiddlewareStack()
	err := errors.Join(
		// Recovery first: MiddlewareStack.Validate() rejects any other position.
		stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger)),
		// RequestID inside Recovery and outside Logging, so every log line carries request_id.
		stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig())),
		stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger)),
		// Timeout bounds handler work; it writes no response itself.
		stack.Add(httputil.MiddlewareTimeout, httputil.Timeout(30*time.Second)),
		stack.Add(
			httputil.MiddlewareSecurityHeaders,
			httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()),
		),
	)
	if err != nil {
		fmt.Println("add:", err)
	}

	if err = stack.Validate(); err != nil {
		fmt.Println("validate:", err)
	}

	handler := stack.Build(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	fmt.Println("status:", rec.Code)
	fmt.Println("request_id_logged:", strings.Contains(logs.String(), "request_id="))

	// Output:
	// status: 200
	// request_id_logged: true
}

// Example_recipes_browserApp is the chain for a server-rendered or HTMX
// application: the loopback core plus everything a browser needs.
func Example_recipes_browserApp() {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	cors := httputil.DefaultCORSConfig()
	// The default allows every origin; listing origins does not switch that off.
	cors.AllowAllOrigins = false
	cors.AllowedOrigins = []string{"https://app.example.com"}

	limiter := httputil.DefaultKeyedRateLimiterConfig()
	limiter.MaxKeys = recipeTrackedKeys
	limiter.TTL = recipeKeyTTL

	csrf := httputil.CSRFConfig{
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		// A TLS-terminating proxy sets X-Forwarded-Proto; naming it lets the origin check trust that header.
		TrustedProxies: []string{"127.0.0.1"},
	}

	stack := httputil.NewMiddlewareStack()
	err := errors.Join(
		stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger)),
		stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig())),
		stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger)),
		stack.Add(httputil.MiddlewareTimeout, httputil.Timeout(30*time.Second)),
		stack.Add(
			httputil.MiddlewareSecurityHeaders,
			httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()),
		),
		// Nonce inside SecurityHeaders, so the nonce-bearing CSP replaces any static policy.
		stack.Add(httputil.MiddlewareNonce, httputil.Nonce(httputil.DefaultNonceConfig())),
		// CORS outside the limiter and CSRF, so preflights are answered without spending a token.
		stack.Add(httputil.MiddlewareCORS, httputil.CORS(cors)),
		stack.Add(httputil.MiddlewareKeyedRateLimit, httputil.KeyedRateLimiterMiddleware(limiter)),
		// Decompression outside MaxBodySize, so the cap applies to the decompressed bytes.
		stack.Add(httputil.MiddlewareDecompression, httputil.Decompression(httputil.DefaultDecompressionConfig())),
		// MaxBodySize outside CSRF, so oversized bodies are rejected before any token check reads them.
		stack.Add("max-body-size", httputil.MaxBodySize(recipeMaxBodyBytes)),
		stack.Add(httputil.MiddlewareCSRF, httputil.CSRFMiddleware(csrf)),
		stack.Add(httputil.MiddlewareCompression, httputil.Compression(httputil.DefaultCompressionConfig())),
	)
	if err != nil {
		fmt.Println("add:", err)
	}

	if err = stack.Validate(); err != nil {
		fmt.Println("validate:", err)
	}

	handler := stack.Build(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	fmt.Println("status:", rec.Code)
	fmt.Println("allow_origin:", rec.Header().Get("Access-Control-Allow-Origin"))
	fmt.Println("request_id_logged:", strings.Contains(logs.String(), "request_id="))

	// Output:
	// status: 200
	// allow_origin: https://app.example.com
	// request_id_logged: true
}

// Example_recipes_jsonApi is the chain for a JSON API that browsers call
// cross-origin: no HTML, so no nonce and no cookie-based CSRF. Clients are
// keyed by the IP behind the trusted proxy.
func Example_recipes_jsonApi() {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	cors := httputil.DefaultCORSConfig()
	// The default allows every origin; listing origins does not switch that off.
	cors.AllowAllOrigins = false
	cors.AllowedOrigins = []string{"https://app.example.com"}

	security := httputil.DefaultSecurityHeadersConfig()
	security.StrictTransportSecurity = httputil.RecommendedHSTS

	// Forwarded headers are honored only when they come from these proxies.
	clientKey, keyErr := httputil.KeyExtractorFromTrustedClientIP([]string{"10.0.0.0/8"})
	if keyErr != nil {
		fmt.Println("key:", keyErr)
	}

	limiter := httputil.DefaultKeyedRateLimiterConfig()
	limiter.KeyExtractor = clientKey

	stack := httputil.NewMiddlewareStack()
	err := errors.Join(
		stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger)),
		stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig())),
		stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger)),
		stack.Add(httputil.MiddlewareTimeout, httputil.Timeout(30*time.Second)),
		stack.Add(httputil.MiddlewareSecurityHeaders, httputil.SecurityHeaders(security)),
		stack.Add(httputil.MiddlewareCORS, httputil.CORS(cors)),
		stack.Add(httputil.MiddlewareKeyedRateLimit, httputil.KeyedRateLimiterMiddleware(limiter)),
		stack.Add(httputil.MiddlewareDecompression, httputil.Decompression(httputil.DefaultDecompressionConfig())),
		stack.Add("max-body-size", httputil.MaxBodySize(recipeMaxBodyBytes)),
		stack.Add(httputil.MiddlewareCompression, httputil.Compression(httputil.DefaultCompressionConfig())),
	)
	if err != nil {
		fmt.Println("add:", err)
	}

	if err = stack.Validate(); err != nil {
		fmt.Println("validate:", err)
	}

	handler := stack.Build(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	fmt.Println("status:", rec.Code)
	fmt.Println("hsts:", rec.Header().Get("Strict-Transport-Security"))
	fmt.Println("request_id_logged:", strings.Contains(logs.String(), "request_id="))

	// Output:
	// status: 200
	// hsts: max-age=31536000; includeSubDomains
	// request_id_logged: true
}

// Example_recipes_streaming is the chain for server-sent events and other
// long-lived responses. No Timeout, because a deadline would end the stream,
// and text/event-stream is kept out of Compression.
func Example_recipes_streaming() {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	// DefaultServerConfig sets WriteTimeout to 30s; zero lets a stream run.
	server := httputil.DefaultServerConfig()
	server.WriteTimeout = 0

	cors := httputil.DefaultCORSConfig()
	// The default allows every origin; listing origins does not switch that off.
	cors.AllowAllOrigins = false
	cors.AllowedOrigins = []string{"https://app.example.com"}

	compression := httputil.DefaultCompressionConfig()
	compression.IncompressibleTypes = append(httputil.DefaultIncompressibleTypes(), "text/event-stream")

	stack := httputil.NewMiddlewareStack()
	err := errors.Join(
		stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger)),
		stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig())),
		stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger)),
		stack.Add(
			httputil.MiddlewareSecurityHeaders,
			httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()),
		),
		stack.Add(httputil.MiddlewareCORS, httputil.CORS(cors)),
		stack.Add(httputil.MiddlewareCompression, httputil.Compression(compression)),
	)
	if err != nil {
		fmt.Println("add:", err)
	}

	if err = stack.Validate(); err != nil {
		fmt.Println("validate:", err)
	}

	handler := stack.Build(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range []string{"first", "second"} {
			fmt.Fprintf(w, "data: %s\n\n", event)
			w.(http.Flusher).Flush()
		}
	}))

	req := httptest.NewRequest(http.MethodGet, "/events", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	fmt.Println("write_timeout:", server.WriteTimeout)
	fmt.Println("content_type:", rec.Header().Get("Content-Type"))
	fmt.Println("body:", strings.ReplaceAll(strings.TrimSpace(rec.Body.String()), "\n", " | "))
	fmt.Println("request_id_logged:", strings.Contains(logs.String(), "request_id="))

	// Output:
	// write_timeout: 0s
	// content_type: text/event-stream
	// body: data: first |  | data: second
	// request_id_logged: true
}
