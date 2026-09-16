package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewAPILoginAccessTokenAuthenticatesTokenRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("new-api-user") != "42" && r.URL.Path != "/api/user/login" {
			t.Errorf("new-api-user = %q, want 42", r.Header.Get("new-api-user"))
		}
		if r.URL.Path == "/api/user/login" {
			http.SetCookie(w, &http.Cookie{Name: "new_api_refresh", Value: "refresh-token"})
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"data": map[string]any{
					"access_token": "dashboard-access-token",
					"user":         map[string]any{"id": 42, "username": "alice"},
				},
			})
			return
		}
		if r.Header.Get("Authorization") != "Bearer dashboard-access-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "invalid access token"})
			return
		}
		switch r.URL.Path {
		case "/api/token/":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{
				"items": []map[string]any{{"id": 7, "name": "default", "key": "masked", "status": 1, "is_default": true}},
			}})
		case "/api/token/7/key":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"key": "token-key"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := &NewAPIClient{BaseURL: server.URL, HTTP: server.Client()}
	login, err := client.Login("alice", "password")
	if err != nil {
		t.Fatal(err)
	}
	if login.ID != "42" || login.Username != "alice" || login.Cookie != "new_api_refresh=refresh-token" || login.AccessToken != "dashboard-access-token" {
		t.Fatalf("unexpected login result: %+v", login)
	}
	tokens, err := client.Tokens(login.Cookie, login.AccessToken, login.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens) != 1 || tokens[0].ID != "7" {
		t.Fatalf("unexpected tokens: %+v", tokens)
	}
	key, err := client.TokenKey(login.Cookie, login.AccessToken, tokens[0].ID, login.ID)
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-token-key" {
		t.Fatalf("TokenKey = %q, want sk-token-key", key)
	}
}
