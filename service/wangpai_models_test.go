package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestFetchWangpaiAdminChannelModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/models" || r.Header.Get("Authorization") != "Bearer wp_live_test" {
			http.Error(w, `{"error":{"message":"unexpected request"}}`, http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"models":[{"id":"wp_b"},{"id":" "},{"id":"wp_a"}]}`))
	}))
	defer server.Close()
	for _, baseURL := range []string{server.URL, server.URL + "/api"} {
		channel := model.ModelChannel{Protocol: ModelChannelProtocolWangpai, BaseURL: baseURL, APIKey: "wp_live_test"}
		got, err := fetchAdminChannelModels(channel)
		if err != nil {
			t.Fatalf("%s: %v", baseURL, err)
		}
		if len(got) != 2 || got[0] != "wp_a" || got[1] != "wp_b" {
			t.Fatalf("%s: models = %#v", baseURL, got)
		}
	}
}

func TestFetchWangpaiAdminChannelModelsReportsAuthFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{}`, http.StatusUnauthorized)
	}))
	defer server.Close()
	_, err := fetchAdminChannelModels(model.ModelChannel{Protocol: ModelChannelProtocolWangpai, BaseURL: server.URL, APIKey: "bad"})
	if err == nil || !strings.Contains(err.Error(), "鉴权失败") {
		t.Fatalf("err = %v", err)
	}
}
