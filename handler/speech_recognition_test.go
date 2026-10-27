package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func TestSpeechRecognitionRejectsAnonymousAndGuest(t *testing.T) {
	for _, user := range []model.AuthUser{{}, {ID: "guest", Role: model.UserRoleGuest}} {
		r := httptest.NewRequest(http.MethodGet, "http://canvas.test/api/voice", nil)
		r = r.WithContext(service.WithUser(r.Context(), user))
		w := httptest.NewRecorder()
		VoiceInput(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d", w.Code)
		}
	}
}

func TestSpeechRecognitionOrigin(t *testing.T) {
	for _, tc := range []struct {
		origin  string
		allowed bool
	}{{"https://evil.test", false}, {"http://canvas.test", true}, {"http://canvas.test.evil", false}, {"null", false}, {"http://canvas.test/path", false}} {
		r := httptest.NewRequest(http.MethodGet, "http://canvas.test/api/voice", nil)
		r.Header.Set("Origin", tc.origin)
		if got := voiceInputOriginAllowed(r); got != tc.allowed {
			t.Errorf("origin %q allowed=%v", tc.origin, got)
		}
	}
}
