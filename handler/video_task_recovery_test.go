package handler

import (
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecoverCanvasVideoTaskRequiresAuthentication(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/videos/recover-canvas-task", strings.NewReader(`{"projectId":"p","nodeId":"n"}`))
	w := httptest.NewRecorder()
	RecoverCanvasVideoTask(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRecoverCanvasVideoTaskRejectsInvalidBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/videos/recover-canvas-task", strings.NewReader(`{`))
	r = r.WithContext(service.WithUser(r.Context(), model.AuthUser{ID: "owner"}))
	w := httptest.NewRecorder()
	RecoverCanvasVideoTask(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatal(w.Code, w.Body.String())
	}
}
