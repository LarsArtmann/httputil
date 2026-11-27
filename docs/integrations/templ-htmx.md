# templ and HTMX with httputil: nonces, CSRF tokens and where they go

templ renders HTML on the server; HTMX sends fragments back from the
browser. Both need two things from the middleware chain: the CSP nonce for
every inline `<script>` and `<style>`, and the CSRF token on every
state-changing request. This page shows the smallest setup that provides
both.

What is executed here:

- The templ syntax was compiled with templ v0.3.1123 on 2026-11-27; the
  generated code is quoted below.
- The CSRF request path was executed against this library: a page GET
  yields the token in a response header and a cookie, and a POST with that
  token in the header or the form returns 204; without it, 403.
- The helper functions are covered by the repository's own tests, named
  where they apply.

## The chain

Use the [browser recipe](../../README.md#server-rendered-or-htmx-application).
The two placement rules that matter for templ and HTMX:

- `Nonce` runs inside `SecurityHeaders`, so the nonce-bearing CSP replaces
  any static policy.
- `CSRFMiddleware` runs outside the handler. Add
  `CSRFResponseHeaderMiddleware` directly around your page handler so the
  token reaches the browser as a header on every HTML response.

```go
page := http.HandlerFunc(renderPage) // templ component, see below
pages := httputil.CSRFResponseHeaderMiddleware(page)

mux.Handle("GET /", pages)
mux.HandleFunc("POST /items", createItem)

stack := httputil.NewMiddlewareStack()
stack.Add(httputil.MiddlewareRecovery, httputil.Recovery(logger))
stack.Add(httputil.MiddlewareRequestID, httputil.RequestID(httputil.DefaultRequestIDConfig()))
stack.Add(httputil.MiddlewareLogging, httputil.Logging(logger))
stack.Add(httputil.MiddlewareSecurityHeaders, httputil.SecurityHeaders(httputil.DefaultSecurityHeadersConfig()))
stack.Add(httputil.MiddlewareNonce, httputil.Nonce(httputil.DefaultNonceConfig()))
stack.Add(httputil.MiddlewareCSRF, httputil.CSRFMiddleware(httputil.CSRFConfig{
	Secure:   true,
	SameSite: http.SameSiteLaxMode,
}))
handler := stack.Build(mux)
```

## The nonce is a plain string

`Nonce` stores a base64 string in the request context. `NonceAttr(r)` wraps
it as `nonce="..."` for hand-built HTML, but templ escapes attribute values
itself, so pass the raw string and let templ write the attribute:

```templ
package views

import "github.com/larsartmann/httputil"

templ layout(nonce string) {
	<html>
		<head>
			<style nonce={ nonce }>
				body { margin: 0 }
			</style>
			<script nonce={ nonce }>
				document.documentElement.classList.add("js")
			</script>
		</head>
		<body>
			@content
		</body>
	</html>
}
```

Compiled with templ v0.3.1123, the attribute becomes
`templruntime.NewAttributeExpression(nonce)`, so the value is HTML-escaped
by templ. Read the nonce in the handler:

```go
func renderPage(w http.ResponseWriter, r *http.Request) {
	nonce := httputil.NonceFromRequest(r)
	component := layout(nonce)
	_ = component.Render(r.Context(), w)
}
```

Every response with a per-request nonce must not be cached:

```go
w.Header().Set("Cache-Control", "no-store")
```

A cached page would replay a nonce that the next request's CSP does not
allow, and its inline scripts would be blocked.

## The CSRF token

`CSRFMiddleware` (nosurf) stores the token in a cookie and in the request
context. Three helpers turn it into what the browser needs:

| Helper                         | Returns                                                              | Use it in                                        | Test                                          |
| ------------------------------ | -------------------------------------------------------------------- | ------------------------------------------------ | --------------------------------------------- |
| `CSRFTokenHXHeaders(r)`        | `hx-headers` attribute value carrying the token under `X-CSRF-Token` | The `<body>` of every full-page response         | `TestCSRFTokenHXHeaders_WithToken`            |
| `CSRFTokenHTMLMeta(r)`         | A `<meta name="csrf-token">` tag                                     | The `<head>`, for scripts that read the meta tag | `TestCSRFTokenHTMLMeta_WithToken`             |
| `CSRFTokenFormField(r)`        | A hidden `<input>` with the token                                    | Plain HTML forms without JavaScript              | `TestCSRFTokenFormField_WithToken`            |
| `CSRFResponseHeaderMiddleware` | Sets `X-Csrf-Token` on the response                                  | Any response HTMX reads headers from             | `TestCSRFResponseHeaderMiddleware_SetsHeader` |

HTMX sends headers listed in `hx-headers` with every request it makes, so
one attribute on the `<body>` covers all fragments. HTTP header names are
case-insensitive; the attribute names the header `X-CSRF-Token` and Go
canonicalizes it to `X-Csrf-Token`.

The helpers return markup, not values: `CSRFTokenHXHeaders` returns a
complete `hx-headers='...'` attribute, the other two return a tag. templ
escapes and sanitizes whatever it writes, so they cannot go into a templ
attribute. Two forms compile with templ v0.3.1123:

**Pass the token, let templ write the attribute** (preferred; templ escapes
the value):

```templ
templ layout(r *http.Request) {
	<html>
		<head>
			@templ.Raw(httputil.CSRFTokenHTMLMeta(r))
		</head>
		<body hx-headers={ "{\"X-CSRF-Token\":\"" + httputil.CSRFTokenFromRequest(r) + "\"}" }>
			@content
		</body>
	</html>
}
```

**Render the attribute helper through `templ.Raw`:**

```templ
@templ.Raw("<body " + httputil.CSRFTokenHXHeaders(r) + ">")
	@content
@templ.Raw("</body>")
```

Do not write `{ templ.Raw(httputil.CSRFTokenHXHeaders(r)) }` inside a
templ tag: templ treats that as an attribute name and escapes it.

A token helper returns an empty string when the request carries no token,
so a page rendered outside the CSRF middleware renders without the
attribute instead of failing.

Rotate the token on login and logout by expiring the cookie:

```go
httputil.InvalidateCSRFCookie(w, httputil.CSRFConfig{Secure: true, SameSite: http.SameSiteLaxMode})
```

## What a request looks like

- `GET /` with `CSRFResponseHeaderMiddleware` in place: 200, the response
  carries `X-Csrf-Token`, and `Set-Cookie` carries `csrf_token` with
  `Secure; SameSite=Lax` when the config above is used.
- `POST /items` with the cookie and the token in the `X-CSRF-Token` header: 204.
- `POST /items` with the cookie and the token in the `csrf_token` form field: 204.
- `POST /items` with the cookie but no token, or a wrong one: 403.

GET, HEAD, OPTIONS, TRACE and QUERY requests are never challenged.

## Checklist

- [ ] `Nonce` is inside `SecurityHeaders`.
- [ ] The nonce is passed to templ as a raw string, never through `NonceAttr`.
- [ ] Every nonce-bearing response sets `Cache-Control: no-store`.
- [ ] `CSRFConfig` sets `Secure: true` and `SameSite` for HTTPS.
- [ ] `CSRFResponseHeaderMiddleware` wraps the page handler, or the body carries `CSRFTokenHXHeaders`.
- [ ] Behind a TLS-terminating proxy, `TrustedProxies` names it; see the [reverse-proxy guide](reverse-proxy.md).
