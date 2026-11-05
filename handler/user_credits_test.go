package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func TestUserCreditsOnlyReturnsBalances(t *testing.T) {
	for _, role := range []model.UserRole{model.UserRoleUser, model.UserRoleAdmin} {
		t.Run(string(role), func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/credits?userId=other", nil)
			request = request.WithContext(service.WithUser(request.Context(), model.AuthUser{
				ID: "current-user", Role: role, Username: "private-name", Credits: 100,
				FrozenCredits: 30, AvailableCredits: 999,
			}))
			recorder := httptest.NewRecorder()
			UserCredits(recorder, request)
			var payload struct {
				Code int            `json:"code"`
				Data map[string]int `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			want := map[string]int{"credits": 100, "frozenCredits": 30, "availableCredits": 70}
			if recorder.Code != http.StatusOK || payload.Code != 0 || !reflect.DeepEqual(payload.Data, want) {
				t.Fatalf("unexpected credits response: status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			if len(recorder.Result().Cookies()) != 0 || recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("credits read must not refresh cookies or allow caching")
			}
		})
	}
}

func TestUserCreditsRejectsAnonymousAndGuest(t *testing.T) {
	for _, user := range []model.AuthUser{{}, {ID: "guest", Role: model.UserRoleGuest}, {Role: model.UserRoleUser}} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/credits", nil)
		if user.Role != "" {
			request = request.WithContext(service.WithUser(request.Context(), user))
		}
		recorder := httptest.NewRecorder()
		UserCredits(recorder, request)
		if recorder.Code != http.StatusUnauthorized || len(recorder.Result().Cookies()) != 0 {
			t.Fatalf("invalid identity accepted: status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	}
}
