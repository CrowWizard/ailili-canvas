package service

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const SessionCookieName = "infinite_canvas_session"
const anonymousStorageCookieName = "infinite_canvas_anonymous_storage"

func authRequestSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func RequestAuthToken(r *http.Request) string {
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		scheme, token, ok := strings.Cut(authorization, " ")
		token = strings.TrimSpace(token)
		if !ok || !strings.EqualFold(scheme, "Bearer") || strings.ContainsAny(token, " \t\r\n") {
			return ""
		}
		return token
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func SetAuthCookie(w http.ResponseWriter, r *http.Request, token string) error {
	claims, err := ParseToken(token)
	if err != nil {
		return errors.New("登录状态无效")
	}
	var expires time.Time
	maxAge := 0
	if claims.ExpiresAt != nil {
		expires = claims.ExpiresAt.Time
		maxAge = int(time.Until(expires).Seconds())
		if maxAge < 1 {
			return errors.New("登录状态已过期")
		}
	}
	// Legacy JWTs without exp remain valid. Their browser-session cookie is
	// recreated by authenticated /auth/me restoration, without inventing JWT expiry.
	clearAnonymousStorageCookies(w, r)
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookieName, Value: token, Path: "/api",
		Expires: expires, MaxAge: maxAge,
		HttpOnly: true, Secure: authRequestSecure(r), SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func ClearAuthCookies(w http.ResponseWriter, r *http.Request) {
	expireAuthCookie(w, r, SessionCookieName, "/api")
	clearAnonymousStorageCookies(w, r)
}

func clearAnonymousStorageCookies(w http.ResponseWriter, r *http.Request) {
	for _, path := range []string{"/api/anonymous/files", "/api", "/"} {
		expireAuthCookie(w, r, anonymousStorageCookieName, path)
	}
}

func expireAuthCookie(w http.ResponseWriter, r *http.Request, name, path string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: "", Path: path, MaxAge: -1, Expires: time.Unix(1, 0).UTC(),
		HttpOnly: true, Secure: authRequestSecure(r), SameSite: http.SameSiteLaxMode,
	})
}

// Absent Origin remains valid for non-browser clients. Browser cookie writes
// must match the external scheme and Host preserved by the same-origin proxy.
func CookieWriteOriginAllowed(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	value := r.Header.Get("Origin")
	if value == "" {
		return true
	}
	origin, err := url.Parse(value)
	if err != nil || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || origin.Path != "" || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Host == "" {
		return false
	}
	scheme := "http"
	if authRequestSecure(r) {
		scheme = "https"
	}
	expected := &url.URL{Scheme: scheme, Host: r.Host}
	return origin.Scheme == expected.Scheme && strings.EqualFold(origin.Hostname(), expected.Hostname()) && authOriginPort(origin) == authOriginPort(expected)
}

func authOriginPort(origin *url.URL) string {
	if port := origin.Port(); port != "" {
		return port
	}
	if origin.Scheme == "https" {
		return "443"
	}
	return "80"
}
