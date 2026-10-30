package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestPutS3ObjectRetriesTransientResponses(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := attempts.Add(1)
		if attempt < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	}))
	defer server.Close()
	provider := model.StorageProvider{Type: model.StorageProviderTypeS3, Endpoint: server.URL, Bucket: "media", AccessKeyID: "access", SecretAccessKey: "secret", Region: "us-east-1", UsePathStyle: true}
	if err := putS3Object(context.Background(), provider, "users/u/video.mp4", "video/mp4", []byte("video")); err != nil {
		t.Fatal(err)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts=%d, want 3", got)
	}
}

func TestPutS3ObjectStopsWhenContextIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	provider := model.StorageProvider{Type: model.StorageProviderTypeS3, Endpoint: "http://127.0.0.1:1", Bucket: "media", AccessKeyID: "access", SecretAccessKey: "secret", Region: "us-east-1", UsePathStyle: true}
	if err := putS3Object(ctx, provider, "users/u/video.mp4", "video/mp4", []byte("video")); err == nil {
		t.Fatal("canceled upload returned nil")
	}
}
