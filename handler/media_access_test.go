package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CrowWizard/canvas/service"
)

func TestFailErrorMapsWrappedMediaAccessErrors(t *testing.T) {
	for _, test := range []struct { name string; err error; status int; dataCode string }{
		{"login", service.ErrMediaAuthentication, http.StatusUnauthorized, ""},
		{"invalid", service.ErrMediaForbidden, http.StatusForbidden, ""},
		{"expired", service.ErrMediaTicketExpired, http.StatusGone, "MEDIA_TICKET_EXPIRED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			FailError(recorder, fmt.Errorf("media request: %w", test.err))
			var payload struct { Code int `json:"code"`; Data map[string]string `json:"data"` }
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil { t.Fatal(err) }
			if recorder.Code != test.status || payload.Code != 1 || payload.Data["code"] != test.dataCode { t.Fatalf("wrong media envelope: %d %s", recorder.Code, recorder.Body.String()) }
		})
	}
}
