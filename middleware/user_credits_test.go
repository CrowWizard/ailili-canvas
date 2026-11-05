package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUserCreditsRequiresIndependentAuthentication(t *testing.T) {
	if publicAuthRoute(http.MethodGet, "/api/v1/credits") {
		t.Fatal("credits endpoint must not be public")
	}
	router := gin.New()
	router.Use(APIAuth)
	called := false
	router.GET("/api/v1/credits", func(c *gin.Context) { called = true })
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/credits", nil))
	if recorder.Code != http.StatusUnauthorized || called || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("anonymous request crossed authentication boundary: status=%d called=%v", recorder.Code, called)
	}
}
