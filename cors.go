package httputil

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
)

const defaultMaxAge = 86400 // seconds in 24 hours

// CORSConfig holds the configuration for CORS headers.
type CORSConfig struct {
	AllowedOrigins     []string
	AllowedMethods     []string
	AllowedHeaders     []string
	ExposedHeaders     []string
	AllowCredentials   bool
	MaxAge             int
	AllowAllOrigins    bool
	OptionsPassthrough bool
	// DenyUnmatched controls the behavior when a request origin does not
	// match any entry in AllowedOrigins and AllowAllOrigins is false. When
	// false (default), the middleware falls back to Access-Control-Allow-Origin: *,
	// allowing all origins. When true, no Access-Control-Allow-Origin header is
	// set, causing the browser to deny the cross-origin request.
	DenyUnmatched bool
	// AllowPrivateNetwork opts this origin into Chrome's Private Network
	// Access / Local Network Access (LNA) check: when true, the middleware's
	// preflight response carries Access-Control-Allow-Private-Network: true,
	// which Chrome requires before a page from a less-private address space
	// (public internet, private LAN) may fetch subresources that resolve to a
	// more-private one (LAN, localhost). The header is set only on the
	// middleware-generated preflight response, never on actual requests and
	// never with OptionsPassthrough (there the handler owns the preflight), and
	// it is sent unconditionally rather than echoed from the request so the
	// behavior cannot silently break if Chrome changes its request-side
	// signal. It is also independent of origin matching: a denied-origin
	// preflight (DenyUnmatched, no ACAO) still carries the header — the
	// browser already fails that response at the missing ACAO, so no
	// capability is granted. Default false: enabling it grants cross-origin pages permission
	// to reach this origin from a less-private network, which is an explicit
	// security decision.
	AllowPrivateNetwork bool
}

// DefaultCORSConfig returns a permissive development-friendly CORS config
// that allows all origins.
func DefaultCORSConfig() CORSConfig {
	return CORSConfig{
		AllowedOrigins:  []string{"*"},
		AllowAllOrigins: true,
		AllowedMethods: []string{
			http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodDelete,
			http.MethodPatch,
			http.MethodOptions,
		},
		AllowedHeaders:      []string{headerContentType, "Authorization", defaultRequestIDHeader},
		ExposedHeaders:      []string{},
		AllowCredentials:    false,
		MaxAge:              defaultMaxAge,
		OptionsPassthrough:  false,
		DenyUnmatched:       true,
		AllowPrivateNetwork: false,
	}
}

// Error codes for CORSConfig validation. All classified as Rejection:
// an invalid config is unacceptable input, retrying without changing it
// cannot succeed.
const (
	codeCorsCredentialsWithAllOrigins     = Code("cors.credentials_with_all_origins")
	codeCorsCredentialsWithWildcardOrigin = Code("cors.credentials_with_wildcard_origin")
	codeCorsMaxAgeNegative                = Code("cors.max_age_negative")
	codeCorsMethodsEmpty                  = Code("cors.methods_empty")
)

var (
	errCredentialsWithAllOrigins = codeCorsCredentialsWithAllOrigins.Rejection(
		"CORSConfig: AllowCredentials=true with AllowAllOrigins=true is not permitted by the CORS spec",
	)
	errCredentialsWithWildcardOrigin = codeCorsCredentialsWithWildcardOrigin.Rejection(
		`CORSConfig: AllowCredentials=true with a "*" entry in AllowedOrigins is not permitted by the CORS spec`,
	)
	errNegativeMaxAge = codeCorsMaxAgeNegative.Rejection("CORSConfig: MaxAge must not be negative")
	errMethodsEmpty   = codeCorsMethodsEmpty.Rejection(
		"CORSConfig: AllowedMethods must not be empty; preflight responses would advertise no methods",
	)
)

// Validate checks the CORSConfig for invalid combinations and returns an error
// describing the first issue found. A valid config can be used with CORS without
// causing browser-side CORS failures. AllowCredentials is rejected with a
// wildcard origin in either form: the AllowAllOrigins field or a "*" entry in
// AllowedOrigins (the middleware reflects every origin in both cases).
func (c CORSConfig) Validate() error {
	if c.AllowCredentials && c.AllowAllOrigins {
		return errCredentialsWithAllOrigins.
			WithContextAny("allow_credentials", c.AllowCredentials).
			WithContextAny("allow_all_origins", c.AllowAllOrigins)
	}

	if c.AllowCredentials && slices.Contains(c.AllowedOrigins, "*") {
		return errCredentialsWithWildcardOrigin.WithContext("allowed_origins", strings.Join(c.AllowedOrigins, ", "))
	}

	if len(c.AllowedMethods) == 0 {
		return errMethodsEmpty
	}

	if c.MaxAge < 0 {
		return errNegativeMaxAge.WithContextAny("max_age", c.MaxAge)
	}

	return nil
}

// CORS returns middleware that sets CORS headers based on the given config.
// Preflight OPTIONS requests receive a 204 No Content response unless
// OptionsPassthrough is set.
func CORS(cfg CORSConfig) Middleware {
	validateConfig("CORSConfig", cfg.Validate())

	allowCredentials := "false"
	if cfg.AllowCredentials {
		allowCredentials = "true"
	}

	// Pre-compute the joined header values once. cfg is captured per middleware
	// instance and never mutated, so recomputing these joins on every request
	// was pure waste (2-3 allocations per response).
	allowMethods := strings.Join(cfg.AllowedMethods, ", ")
	allowHeaders := strings.Join(cfg.AllowedHeaders, ", ")
	exposeHeaders := strings.Join(cfg.ExposedHeaders, ", ")
	hasExposeHeaders := len(cfg.ExposedHeaders) > 0

	maxAge := ""
	if cfg.MaxAge > 0 {
		maxAge = strconv.Itoa(cfg.MaxAge)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
			origin := req.Header.Get("Origin")
			writeAllowOriginAndVary(resp, origin, cfg)

			resp.Header().Set("Access-Control-Allow-Methods", allowMethods)
			resp.Header().Set("Access-Control-Allow-Headers", allowHeaders)
			resp.Header().Set("Access-Control-Allow-Credentials", allowCredentials)

			if hasExposeHeaders {
				resp.Header().Set("Access-Control-Expose-Headers", exposeHeaders)
			}

			if maxAge != "" {
				resp.Header().Set("Access-Control-Max-Age", maxAge)
			}

			if req.Method == http.MethodOptions && !cfg.OptionsPassthrough {
				if cfg.AllowPrivateNetwork {
					resp.Header().Set("Access-Control-Allow-Private-Network", "true")
				}

				resp.WriteHeader(http.StatusNoContent)

				return
			}

			next.ServeHTTP(resp, req)
		})
	}
}

// writeAllowOriginAndVary stamps Access-Control-Allow-Origin for the request's
// origin and, for a request-dependent value (allowlist or wildcard-pattern
// reflection), declares Origin-variance so shared caches cannot serve an
// origin-A-stamped response to origin B. AllowAllOrigins emits the constant
// "*" and is exempt. Vary is Added (not Set): other layers may already vary
// other headers.
func writeAllowOriginAndVary(resp http.ResponseWriter, origin string, cfg CORSConfig) {
	allowOrigin := "*"

	if origin != "" {
		allowOrigin = resolveOrigin(origin, cfg)
	}

	if allowOrigin != "" {
		resp.Header().Set("Access-Control-Allow-Origin", allowOrigin)
	}

	if origin != "" && !cfg.AllowAllOrigins {
		resp.Header().Add("Vary", "Origin")
	}
}

func resolveOrigin(origin string, cfg CORSConfig) string {
	if cfg.AllowAllOrigins {
		return "*"
	}

	for _, allowed := range cfg.AllowedOrigins {
		if allowed == "*" || allowed == origin {
			return origin
		}

		if matchWildcardOrigin(allowed, origin) {
			return origin
		}
	}

	if cfg.DenyUnmatched {
		return ""
	}

	return "*"
}

// matchWildcardOrigin checks if an origin matches a wildcard pattern like
// "*.example.com". The wildcard only matches subdomains, not the domain itself.
func matchWildcardOrigin(pattern, origin string) bool {
	if !strings.HasPrefix(pattern, "*.") {
		return false
	}

	suffix := pattern[1:] // ".example.com"

	return strings.HasSuffix(origin, suffix)
}
