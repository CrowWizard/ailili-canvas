package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func TestCurrentUserNeverReturnsGuestIdentity(t *testing.T) {
	for _, guestContext := range []bool{false, true} {
		request := httptest.NewRequest(http.MethodGet, "http://canvas.test/api/auth/me", nil)
		if guestContext {
			request = request.WithContext(service.WithUser(request.Context(), model.AuthUser{Role: model.UserRoleGuest, Username: "guest"}))
		}
		recorder := httptest.NewRecorder()
		CurrentUser(recorder, request)
		if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), `"data":null`) {
			t.Fatalf("anonymous CurrentUser returned identity: status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	}
}

func TestCanvasAgentPrincipalRejectsRemovedGuestToken(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "http://canvas.test/api/canvas/agent/sessions", nil)
	request.Header.Set("X-Agent-Guest-Token", strings.Repeat("a", 64))
	recorder := httptest.NewRecorder()
	principal, ok := canvasAgentPrincipal(recorder, request)
	if ok || principal.UserID != "" || recorder.Code != http.StatusUnauthorized {
		t.Fatalf("guest token accepted: %+v, status=%d", principal, recorder.Code)
	}
}
