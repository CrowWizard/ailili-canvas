package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestNormalizePrivateSettingDefaultsUpstreamUsageOptions(t *testing.T) {
	setting := normalizePrivateSetting(model.PrivateSetting{Channels: []model.ModelChannel{{}}})
	if setting.UsageReport.DailyEnabled == nil || !*setting.UsageReport.DailyEnabled {
		t.Fatal("daily report should default to enabled")
	}
	if setting.UsageReport.ThresholdAlertsEnabled == nil || !*setting.UsageReport.ThresholdAlertsEnabled {
		t.Fatal("threshold alerts should default to enabled")
	}
	if setting.UsageReport.OverlapMinutes != 10 || setting.Channels[0].UpstreamUsage.OverlapMinutes != 10 || setting.Channels[0].UpstreamUsage.PageSize != 100 {
		t.Fatalf("unexpected defaults: %+v %+v", setting.UsageReport, setting.Channels[0].UpstreamUsage)
	}
}

func TestNormalizePrivateSettingClampsUpstreamUsageOptions(t *testing.T) {
	setting := normalizePrivateSetting(model.PrivateSetting{
		UsageReport: model.UsageReportSetting{OverlapMinutes: 2000},
		Channels:    []model.ModelChannel{{UpstreamUsage: model.UpstreamUsageSetting{OverlapMinutes: -1, PageSize: 5000}}},
	})
	if setting.UsageReport.OverlapMinutes != 10 || setting.Channels[0].UpstreamUsage.OverlapMinutes != 10 || setting.Channels[0].UpstreamUsage.PageSize != 100 {
		t.Fatalf("unexpected normalized values: %+v %+v", setting.UsageReport, setting.Channels[0].UpstreamUsage)
	}
}

func TestFetchAdminChannelModelsParsesOpenAIModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"z-model"},{"id":"a-model"},{"id":""}]}`))
	}))
	defer server.Close()

	models, err := fetchAdminChannelModels(model.ModelChannel{
		BaseURL: server.URL,
		APIKey:  "test-key",
	})
	if err != nil {
		t.Fatalf("fetchAdminChannelModels returned error: %v", err)
	}
	if want := []string{"a-model", "z-model"}; !reflect.DeepEqual(models, want) {
		t.Fatalf("models = %#v, want %#v", models, want)
	}
}

func TestFetchAdminChannelModelsReportsArkPlanModelsUnsupported(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/plan/v3/models" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	_, err := fetchAdminChannelModels(model.ModelChannel{
		BaseURL: server.URL + "/api/plan/v3/contents/generations/tasks",
		APIKey:  "test-key",
	})
	if err == nil {
		t.Fatal("expected unsupported /models error")
	}
	if !strings.Contains(err.Error(), "Agent Plan 未提供 OpenAI /models") {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestBuildModelChannelURLNormalizesArkPlanTaskPath(t *testing.T) {
	got := BuildModelChannelURL(model.ModelChannel{BaseURL: "https://ark.cn-beijing.volces.com/api/plan/v3/contents/generations/tasks?debug=1"}, "/models")
	want := "https://ark.cn-beijing.volces.com/api/plan/v3/models"
	if got != want {
		t.Fatalf("BuildModelChannelURL = %q, want %q", got, want)
	}
}

func TestBuildModelChannelURLVolcengineSpeechUsesNativePath(t *testing.T) {
	for _, baseURL := range []string{"https://openspeech.bytedance.com", "https://speech.example/api/v3", "https://speech.example/v1"} {
		got := BuildModelChannelURL(model.ModelChannel{Protocol: ModelChannelProtocolVolcengineSpeech, BaseURL: baseURL}, "/api/v3/tts/create")
		want := "https://openspeech.bytedance.com/api/v3/tts/create"
		if baseURL != "https://openspeech.bytedance.com" {
			want = "https://speech.example/api/v3/tts/create"
		}
		if got != want {
			t.Fatalf("BuildModelChannelURL(%q) = %q, want %q", baseURL, got, want)
		}
	}
}

func TestBuildModelChannelURLZhipuV4(t *testing.T) {
	tests := []struct {
		baseURL string
		path    string
		want    string
	}{
		{"https://open.bigmodel.cn/api/paas/v4", "/chat/completions", "https://open.bigmodel.cn/api/paas/v4/chat/completions"},
		{"https://open.bigmodel.cn/api/paas/v4/", "/models", "https://open.bigmodel.cn/api/paas/v4/models"},
		{"https://open.bigmodel.cn/api/paas/v4", "/images/generations", "https://open.bigmodel.cn/api/paas/v4/images/generations"},
		{"https://ark.cn-beijing.volces.com/api/plan/v3", "/chat/completions", "https://ark.cn-beijing.volces.com/api/plan/v3/chat/completions"},
		{"https://api.openai.com", "/chat/completions", "https://api.openai.com/v1/chat/completions"},
	}
	for _, tt := range tests {
		got := BuildModelChannelURL(model.ModelChannel{BaseURL: tt.baseURL}, tt.path)
		if got != tt.want {
			t.Fatalf("BuildModelChannelURL(%q, %q) = %q, want %q", tt.baseURL, tt.path, got, tt.want)
		}
	}
}

func TestAdminChannelTextTestStreamsOpenAI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if payload["stream"] != true {
			t.Errorf("stream = %#v, want true", payload["stream"])
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"hello\"},\"finish_reason\":null}]}\n\ndata: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	text, err := testAdminChannelModel(model.ModelChannel{BaseURL: server.URL, APIKey: "key"}, "unregistered-text-model")
	if err != nil || text != "hello" {
		t.Fatalf("testAdminChannelModel = %q, %v", text, err)
	}
}

func TestAdminChannelTextTestStreamsGemini(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models/unregistered-text-model:streamGenerateContent" || r.URL.Query().Get("alt") != "sse" {
			t.Errorf("unexpected Gemini URL: %s", r.URL)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if _, exists := payload["stream"]; exists {
			t.Error("Gemini request contains unsupported stream field")
		}
		if r.Header.Get("x-goog-api-key") != "key" {
			t.Error("Gemini auth header was lost")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"candidates\":[{\"index\":0,\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"hello\"}]},\"finishReason\":\"STOP\"}]}\n\n")
	}))
	defer server.Close()
	text, err := testAdminChannelModel(model.ModelChannel{BaseURL: server.URL, APIKey: "key", Protocol: "gemini"}, "unregistered-text-model")
	if err != nil || text != "hello" {
		t.Fatalf("testAdminChannelModel = %q, %v", text, err)
	}
}

func TestAdminChannelTextTestRejectsTruncatedStreams(t *testing.T) {
	for _, protocol := range []string{"openai", "gemini"} {
		t.Run(protocol, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				if protocol == "gemini" {
					_, _ = io.WriteString(w, "data: {\"candidates\":[{\"index\":0,\"content\":{\"parts\":[{\"text\":\"partial\"}]}}]}\n\n")
				} else {
					_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial\"},\"finish_reason\":null}]}\n\n")
				}
			}))
			defer server.Close()
			if text, err := testAdminChannelModel(model.ModelChannel{BaseURL: server.URL, Protocol: protocol}, "unregistered-text-model"); err == nil {
				t.Fatalf("truncated %s stream succeeded: %q", protocol, text)
			}
		})
	}
}

func TestAdminChannelSpeechTestDoesNotForceStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/speech" {
			t.Errorf("unexpected speech path: %s", r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if _, exists := payload["stream"]; exists {
			t.Error("speech request unexpectedly forced streaming")
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = io.WriteString(w, "RIFF-audio")
	}))
	defer server.Close()
	if text, err := testAdminChannelModel(model.ModelChannel{BaseURL: server.URL}, "glm-tts"); err != nil || text != "ok" {
		t.Fatalf("speech test = %q, %v", text, err)
	}
}

func TestPublicChannelInfosExcludeSecretsAndDetachModelLists(t *testing.T) {
	channels := []model.ModelChannel{
		{ID: "enabled", Name: "public-channel", BaseURL: "https://example.test", APIKey: "private-channel-secret", Enabled: true, Models: []string{"image-model"}},
		{ID: "disabled", BaseURL: "https://example.test", APIKey: "disabled-secret", Enabled: false, Models: []string{"hidden-model"}},
	}
	public := publicChannelInfos(channels)
	if len(public) != 1 || public[0].ID != "enabled" {
		t.Fatalf("public channels = %#v", public)
	}
	encoded, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private-channel-secret") || strings.Contains(string(encoded), "apiKey") || strings.Contains(string(encoded), "hidden-model") {
		t.Fatal("public channels exposed private configuration")
	}
	public[0].Models[0] = "caller-mutation"
	if channels[0].Models[0] != "image-model" {
		t.Fatal("public channel model list aliases private configuration")
	}
}

func TestSyncChannelUpstreamUsageBuildsRequest(t *testing.T) {
	channel := model.ModelChannel{ID: "channel-test", BaseURL: "https://example.test/v1", APIKey: "secret", UpstreamUsage: model.UpstreamUsageSetting{PageSize: 50, OverlapMinutes: 5}}
	got, err := buildUpstreamUsageRequest(channel, 100, 200, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.URL.Path != "/api/log/token" || got.URL.Query().Get("type") != "2" || got.URL.Query().Get("page_size") != "50" {
		t.Fatalf("unexpected upstream usage request: %v", got)
	}
	if got.Header.Get("Authorization") == "" {
		t.Fatal("channel authorization header missing")
	}
}

func TestUsageWebhookResponseValidation(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantErr  bool
		contains string
	}{
		{name: "http failure", status: 500, body: `{}`, wantErr: true, contains: "HTTP 500"},
		{name: "business code", status: 200, body: `{"errcode":19024,"errmsg":"denied"}`, wantErr: true, contains: "denied"},
		{name: "alternate business code", status: 200, body: `{"code":1}`, wantErr: true, contains: "拒绝"},
		{name: "success", status: 200, body: `{"errcode":0,"code":0}`, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateUsageWebhookResponse(tt.status, []byte(tt.body))
			if (err != nil) != tt.wantErr {
				t.Fatalf("error=%v wantErr=%v", err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), tt.contains) {
				t.Fatalf("error=%q missing %q", err, tt.contains)
			}
		})
	}
}

func TestBuildModelChannelURLKeepsSingleV1(t *testing.T) {
	const want = "https://api.example.com/v1/videos/task-1"
	for _, baseURL := range []string{"https://api.example.com", "https://api.example.com/v1", "https://api.example.com/V1/"} {
		got := BuildModelChannelURL(model.ModelChannel{Protocol: "newapi", BaseURL: baseURL}, "/v1/videos/task-1")
		if got != want {
			t.Fatalf("BuildModelChannelURL(%q) = %q, want %q", baseURL, got, want)
		}
	}
}
