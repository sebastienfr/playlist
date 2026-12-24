// Package httpx holds HTTP helpers shared by every route.
package httpx

import (
	"net/http"
	"strings"
)

const (
	HeaderContentType  = "Content-Type"
	HeaderCacheControl = "Cache-Control"

	NoStore         = "no-store"
	ContentTypeJSON = "application/json"
	ContentTypeHTML = "text/html; charset=utf-8"

	hstsValue = "max-age=63072000"
	robotsTag = "noindex, nofollow"
)

// contentSecurityPolicy opens only what the Spotify player and covers need.
// Inline style attributes are how React sizes and colours a few elements.
var contentSecurityPolicy = strings.Join([]string{
	"default-src 'self'",
	"script-src 'self' https://sdk.scdn.co",
	"style-src 'self' 'unsafe-inline'",
	"img-src 'self' data: blob: https://i.scdn.co https://*.spotifycdn.com",
	"media-src 'self' blob:",
	"frame-src https://sdk.scdn.co",
	"connect-src 'self'",
	"object-src 'none'",
	"base-uri 'none'",
	"form-action 'self'",
	"frame-ancestors 'none'",
}, "; ")

// SecurityHeaders hardens every response; responses are not cacheable unless
// the wrapped handler says otherwise.
func SecurityHeaders(https bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Robots-Tag", robotsTag)
		h.Set(HeaderCacheControl, NoStore)
		if https {
			h.Set("Strict-Transport-Security", hstsValue)
		}
		next.ServeHTTP(w, r)
	})
}
