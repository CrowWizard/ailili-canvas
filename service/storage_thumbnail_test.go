package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
)

func TestThumbnailCachedBytesStillRequireValidBrowserSessionTicket(t *testing.T) {
	previous := config.Cfg
	config.Cfg.JWTSecret = "thumbnail-unit-secret"
	config.Cfg.AILogDir = filepath.Join(t.TempDir(), "logs", "ai-calls")
	config.Cfg.MediaBrowserTTLSeconds = 1800
	config.Cfg.MediaUpstreamTTLSeconds = 7200
	config.Cfg.PublicBaseURL = "https://canvas.test"
	t.Cleanup(func() { config.Cfg = previous })
	object := model.StorageObject{ID: "private-image", MimeType: "image/jpeg"}
	// Even present entries at every size must not authorize a forged request.
	for _, size := range thumbnailSizes {
		path := storageThumbnailPath(object, size)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("private-cached-bytes"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	owner := WithUserSession(context.Background(), model.AuthUser{ID: "owner"}, "session-a")
	browser, err := issueStorageObjectAccess(owner, object.ID, MediaPurposeBrowser, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(browser.URL)
	if err != nil {
		t.Fatal(err)
	}
	ticket := parsed.Query().Get("ticket")
	upstream, err := issueStorageObjectAccess(owner, object.ID, MediaPurposeUpstream, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	upstreamURL, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		ctx    context.Context
		id     string
		ticket string
		want   error
	}{
		{"forged", owner, object.ID, "forged", ErrMediaForbidden},
		{"other-object", owner, "other-object", ticket, ErrMediaForbidden},
		{"other-purpose", owner, object.ID, upstreamURL.Query().Get("ticket"), ErrMediaForbidden},
		{"no-session", context.Background(), object.ID, ticket, ErrMediaAuthentication},
		{"other-session", WithUserSession(context.Background(), model.AuthUser{ID: "owner"}, "session-b"), object.ID, ticket, ErrMediaForbidden},
		{"other-user", WithUserSession(context.Background(), model.AuthUser{ID: "other"}, "session-a"), object.ID, ticket, ErrMediaForbidden},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			for _, size := range thumbnailSizes {
				t.Run(fmt.Sprintf("%s/%s/%d", test.name, method, size), func(t *testing.T) {
					file, err := StorageObjectThumbnail(test.ctx, test.id, test.ticket, method, size)
					if file != nil {
						_ = file.Close()
						t.Fatal("unauthorized request opened a cached derivative")
					}
					if !errors.Is(err, test.want) {
						t.Fatalf("want %v, got %v", test.want, err)
					}
				})
			}
		}
	}
}
