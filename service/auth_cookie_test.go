package service

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/golang-jwt/jwt/v5"
)

func TestAuthCookieMatchesTokenLifetime(t *testing.T) {
	previous := config.Cfg
	config.Cfg.JWTSecret = "cookie-test-secret"
	config.Cfg.JWTExpireHours = 24 * 365
	t.Cleanup(func() { config.Cfg = previous })
	token, err := newToken(model.User{ID: "user-test", Role: model.UserRoleUser})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseToken(token)
	if err != nil {
		t.Fatal(err)
	}
	for _, secure := range []string{"http", "tls", "proxy"} {
		t.Run(secure, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "http://canvas.test/api/auth/login", nil)
			if secure == "tls" {
				request.TLS = &tls.ConnectionState{}
			}
			if secure == "proxy" {
				request.Header.Set("X-Forwarded-Proto", "https")
			}
			recorder := httptest.NewRecorder()
			if err := SetAuthCookie(recorder, request, token); err != nil {
				t.Fatal(err)
			}
			var session *http.Cookie
			for _, cookie := range recorder.Result().Cookies() {
				if cookie.Name == SessionCookieName {
					session = cookie
				}
			}
			if session == nil || session.Value != token || session.Path != "/api" || !session.HttpOnly || session.SameSite != http.SameSiteLaxMode || session.Secure != (secure != "http") {
				t.Fatalf("incorrect session cookie: %+v", session)
			}
			if !session.Expires.Equal(claims.ExpiresAt.Time) || session.MaxAge <= 0 || session.MaxAge > 24*365*3600 {
				t.Fatalf("cookie lifetime differs from token: %+v", session)
			}
		})
	}
}

func TestCookieWriteOriginBoundary(t *testing.T) {
	cases := []struct {
		name, method, target, origin, forwardedProto string
		want bool
	}{
		{name: "same origin", method: "POST", target: "http://canvas.test/api/v1/files", origin: "http://canvas.test", want: true},
		{name: "proxy TLS", method: "PATCH", target: "http://canvas.test/api/canvas/agent/sessions/a", origin: "https://canvas.test", forwardedProto: "https", want: true},
		{name: "default port", method: "DELETE", target: "http://canvas.test:80/api/v1/files/a", origin: "http://CANVAS.test", want: true},
		{name: "nonbrowser", method: "POST", target: "http://canvas.test/api/v1/files", want: true},
		{name: "media GET", method: "GET", target: "http://canvas.test/api/files/a/content", origin: "https://other.test", want: true},
		{name: "cross origin", method: "POST", target: "http://canvas.test/api/v1/files", origin: "https://other.test", want: false},
		{name: "wrong scheme", method: "POST", target: "http://canvas.test/api/v1/files", origin: "https://canvas.test", want: false},
		{name: "wrong port", method: "POST", target: "http://canvas.test/api/v1/files", origin: "http://canvas.test:8080", want: false},
		{name: "opaque origin", method: "POST", target: "http://canvas.test/api/v1/files", origin: "null", want: false},
		{name: "invalid origin path", method: "POST", target: "http://canvas.test/api/v1/files", origin: "http://canvas.test/path", want: false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.target, nil)
			request.Header.Set("Origin", test.origin)
			request.Header.Set("X-Forwarded-Proto", test.forwardedProto)
			if got := CookieWriteOriginAllowed(request); got != test.want {
				t.Fatalf("origin allowed = %t, want %t", got, test.want)
			}
		})
	}
}

func TestParseTokenPreservesLegacyPermanentSessions(t *testing.T) {
	previous := config.Cfg.JWTSecret
	config.Cfg.JWTSecret = "legacy-test-secret"
	t.Cleanup(func() { config.Cfg.JWTSecret = previous })
	claims := TokenClaims{UserID: "legacy-user", Role: model.UserRoleUser}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken(token); err != nil {
		t.Fatalf("valid legacy permanent session rejected: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "http://canvas.test/api/auth/me", nil)
	recorder := httptest.NewRecorder()
	if err := SetAuthCookie(recorder, request, token); err != nil {
		t.Fatalf("legacy permanent token could not establish browser session: %v", err)
	}
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == SessionCookieName && (cookie.MaxAge != 0 || !cookie.Expires.IsZero()) {
			t.Fatalf("invented expiry for legacy permanent JWT: %+v", cookie)
		}
	}
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken(expired); err == nil {
		t.Fatal("expired session accepted")
	}
}
