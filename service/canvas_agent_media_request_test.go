package service

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
)

func TestAgentMediaReferenceStorageID(t *testing.T) {
	previous := config.Cfg.PublicBaseURL
	config.Cfg.PublicBaseURL = "https://canvas.example"
	t.Cleanup(func() { config.Cfg.PublicBaseURL = previous })
	for _, test := range []struct {
		value string
		want  string
	}{
		{value: "/api/files/object-1/content", want: "object-1"},
		{value: "https://canvas.example/api/files/object-2/content", want: "object-2"},
	} {
		if got := agentMediaReferenceStorageID(test.value); got != test.want {
			t.Fatalf("storage reference %q: got %q, want %q", test.value, got, test.want)
		}
	}
}

func TestAgentMediaReferenceConstructionUsesProtocolSpecificReaders(t *testing.T) {
	previous := config.Cfg.PublicBaseURL
	config.Cfg.PublicBaseURL = "https://canvas.example"
	t.Cleanup(func() { config.Cfg.PublicBaseURL = previous })
	previousReader := agentMediaReferenceObjectReader
	agentMediaReferenceObjectReader = func(_ context.Context, id string) ([]byte, string, error) {
		if id != "object" {
			t.Fatalf("unexpected storage object: %q", id)
		}
		return []byte("internal-image"), "image/png", nil
	}
	t.Cleanup(func() { agentMediaReferenceObjectReader = previousReader })

	gemini := agentMediaJob{config: map[string]any{"model": "gemini-2.5-flash-image", "size": "1:1"}, channel: model.ModelChannel{Protocol: "gemini"}}
	_, payload, _, _, err := gemini.imageRequest(context.Background(), "prompt", "prompt", "", []agentMediaReference{{kind: "image", value: "/api/files/object/content"}})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(payload)
	if !strings.Contains(string(encoded), "aW50ZXJuYWwtaW1hZ2U=") || !strings.Contains(string(encoded), "image/png") {
		t.Fatalf("Gemini inline data did not use the internal reader: %s", encoded)
	}

	multipartJob := agentMediaJob{config: map[string]any{"model": "video-model", "size": "1280x720"}}
	_, body, contentType, err := multipartJob.videoRequest(context.Background(), "prompt", nil, []agentMediaReference{{kind: "image", value: "/api/files/object/content"}})
	if err != nil || !strings.Contains(contentType, "multipart/form-data") || !bytes.Contains(body, []byte("internal-image")) {
		t.Fatalf("multipart reference did not use the internal reader: %s %v", contentType, err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("remote-image"))
	}))
	t.Cleanup(server.Close)
	if _, _, err := agentMediaReferenceData(context.Background(), server.URL+"/image.jpg"); err == nil {
		t.Fatal("production client allowed a loopback reference")
	}
	previousClient := safeProxyHTTPClient
	safeProxyHTTPClient = server.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previousClient })
	data, mimeType, err := agentMediaReferenceData(context.Background(), server.URL+"/image.jpg")
	if err != nil || string(data) != "remote-image" || mimeType != "image/jpeg" {
		t.Fatalf("ordinary URL reader mismatch: %q %q %v", data, mimeType, err)
	}
}
