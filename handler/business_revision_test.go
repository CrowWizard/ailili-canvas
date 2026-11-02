package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/CrowWizard/canvas/service"
)

func TestBusinessIfMatchRequiresSingleStrongIntegerETag(t *testing.T) {
	for _, value := range []string{"", "0", `W/"1"`, `"-1"`, `"+1"`, `"1.0"`, `"1", "2"`, "*", `""`, `"9223372036854775808"`} {
		if _, ok := parseBusinessIfMatch(value); ok {
			t.Errorf("accepted invalid If-Match %q", value)
		}
	}
	for value, want := range map[string]int64{`"0"`: 0, `"42"`: 42, ` "17" `: 17} {
		if got, ok := parseBusinessIfMatch(value); !ok || got != want {
			t.Errorf("If-Match %q = %d, %v; want %d", value, got, ok, want)
		}
	}
}

func TestBusinessRevisionRejectsMissingVersionBeforeCallingBusinessCode(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodDelete, http.MethodPatch} {
		r := httptest.NewRequest(method, "/api/v1/user-data/assets", nil)
		r = r.WithContext(service.WithUser(r.Context(), model.AuthUser{ID: "account-1"}))
		w := httptest.NewRecorder()
		called := false
		BusinessRevision("assets", func(http.ResponseWriter, *http.Request) { called = true })(w, r)
		if w.Code != http.StatusPreconditionRequired || called || w.Header().Get("ETag") != "" {
			t.Fatalf("%s missing If-Match: status=%d called=%v etag=%q", method, w.Code, called, w.Header().Get("ETag"))
		}
	}
}

func TestBusinessRevisionConflictKeepsBusinessEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	FailError(w, &repository.RevisionConflictError{Resource: "assets", CurrentRevision: 9, Deleted: true})
	var result struct {
		Code int `json:"code"`
		Data struct {
			Code string `json:"code"`
			Resource string `json:"resource"`
			CurrentRevision int64 `json:"currentRevision"`
			Deleted bool `json:"deleted"`
		} `json:"data"`
		Msg string `json:"msg"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusConflict || result.Code == 0 || result.Data.Code != "BUSINESS_REVISION_CONFLICT" || result.Data.Resource != "assets" || result.Data.CurrentRevision != 9 || !result.Data.Deleted || result.Msg == "" {
		t.Fatalf("unexpected conflict response: %d %s", w.Code, w.Body.String())
	}
}

func TestBusinessRevisionMissingVersionIdentifiesResource(t *testing.T) {
    r := httptest.NewRequest(http.MethodPost, "/api/v1/user-data/assets", nil)
    r = r.WithContext(service.WithUser(r.Context(), model.AuthUser{ID: "account-1"}))
    w := httptest.NewRecorder()
    BusinessRevision("assets", func(http.ResponseWriter, *http.Request) { t.Fatal("unexpected write") })(w, r)
    var result struct {
        Data struct {
            Code string `json:"code"`
            Resource string `json:"resource"`
        } `json:"data"`
    }
    if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil { t.Fatal(err) }
    if w.Code != 428 || result.Data.Code != "BUSINESS_REVISION_REQUIRED" || result.Data.Resource != "assets" {
        t.Fatalf("missing diagnostic resource: %s", w.Body.String())
    }
}
