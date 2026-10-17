package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/golang-jwt/jwt/v5"
)

func TestMediaTicketsHaveSeparatePurposeObjectAndSession(t *testing.T) {
	previous := config.Cfg
	config.Cfg.JWTSecret = "media-unit-secret"
	config.Cfg.PublicBaseURL = "https://canvas.example.test"
	config.Cfg.MediaBrowserTTLSeconds = 1800
	config.Cfg.MediaUpstreamTTLSeconds = 7200
	t.Cleanup(func() { config.Cfg = previous })
	current := time.Date(2026, 10, 17, 1, 2, 3, 0, time.UTC)
	ctx := WithUserSession(context.Background(), model.AuthUser{ID: "user-a"}, "account-secret-never-in-url")
	for _, purpose := range []string{MediaPurposeBrowser, MediaPurposeUpstream} {
		t.Run(purpose, func(t *testing.T) {
			access, err := issueStorageObjectAccess(ctx, "object-a", purpose, current)
			if err != nil { t.Fatal(err) }
			parsed, err := url.Parse(access.URL)
			if err != nil { t.Fatal(err) }
			if strings.Contains(access.URL, "account-secret-never-in-url") { t.Fatal("account token leaked") }
			text := parsed.Query().Get("ticket")
			claims, err := parseMediaAccessTicket(text, "object-a", purpose, current)
			if err != nil || claims.Subject != "user-a" { t.Fatalf("claims=%+v err=%v", claims, err) }
			if purpose == MediaPurposeBrowser && claims.SessionHash != sha256Hex([]byte("account-secret-never-in-url")) { t.Fatal("browser ticket not session bound") }
			if purpose == MediaPurposeUpstream && (parsed.Host != "canvas.example.test" || claims.SessionHash != "") { t.Fatal("upstream ticket is not independently fetchable") }
			if _, err := parseMediaAccessTicket(text, "object-b", purpose, current); !errors.Is(err, ErrMediaForbidden) { t.Fatalf("cross-object ticket: %v", err) }
			other := MediaPurposeBrowser
			if purpose == other { other = MediaPurposeUpstream }
			if _, err := parseMediaAccessTicket(text, "object-a", other, current); !errors.Is(err, ErrMediaForbidden) { t.Fatalf("cross-purpose ticket: %v", err) }
			if _, err := parseMediaAccessTicket(text, "object-a", purpose, claims.ExpiresAt.Time); !errors.Is(err, ErrMediaTicketExpired) { t.Fatalf("expiry boundary: %v", err) }
			parts := strings.Split(text, ".")
			parts[2] = "forged"
			if _, err := parseMediaAccessTicket(strings.Join(parts, "."), "object-a", purpose, current.Add(24*time.Hour)); !errors.Is(err, ErrMediaForbidden) { t.Fatalf("forged expired ticket: %v", err) }
		})
	}
	if _, err := issueStorageObjectAccess(WithUser(context.Background(), model.AuthUser{ID: "user-a"}), "object-a", MediaPurposeBrowser, current); !errors.Is(err, ErrMediaForbidden) { t.Fatalf("unbound browser ticket issued: %v", err) }
	claims := mediaAccessClaims{ObjectID: "object-a", Purpose: MediaPurposeUpstream, RegisteredClaims: jwt.RegisteredClaims{Issuer: mediaTicketIssuer, Subject: "user-a"}}
	text, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
	if err != nil { t.Fatal(err) }
	if _, err := parseMediaAccessTicket(text, "object-a", MediaPurposeUpstream, current); !errors.Is(err, ErrMediaForbidden) { t.Fatalf("ticket without expiry accepted: %v", err) }
}

func TestPrivateS3RedirectPreservesCanonicalEscapedPath(t *testing.T) {
	provider := model.StorageProvider{Endpoint: "http://silo:9000", Region: "us-east-1", Bucket: "private-media", AccessKeyID: "access", SecretAccessKey: "secret", UsePathStyle: true}
	key := "user/a space+literal%/#中文.mp4"
	var signatures []string
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		signed, err := presignInternalS3Read(context.Background(), provider, key, method, time.Minute)
		if err != nil { t.Fatal(err) }
		parsed, err := url.Parse(signed)
		if err != nil { t.Fatal(err) }
		if parsed.Host != "silo:9000" || parsed.Path != "/private-media/"+key || parsed.Query().Get("X-Amz-Signature") == "" || parsed.Query().Get("X-Amz-Expires") != "60" { t.Fatalf("invalid signed S3 URL: %s", signed) }
		signatures = append(signatures, parsed.Query().Get("X-Amz-Signature"))
		redirect, err := internalStorageRedirect(signed)
		if err != nil { t.Fatal(err) }
		uri, query, ok := strings.Cut(redirect, "?")
		if !ok || query != parsed.RawQuery { t.Fatal("signed query changed") }
		// Nginx normalizes its internal URI once before regex capture.
		decoded, err := url.PathUnescape(strings.TrimPrefix(uri, "/_protected_storage/silo:9000"))
		if err != nil || decoded != parsed.EscapedPath() { t.Fatalf("canonical path lost: got %q want %q", decoded, parsed.EscapedPath()) }
	}
	if signatures[0] == signatures[1] { t.Fatal("GET and HEAD must have method-specific signatures") }
	for _, endpoint := range []string{"http://example.test:9000", "https://silo:9000", "http://silo:9000/other", "http://user:pass@silo:9000", "http://127.0.0.1:9001"} {
		provider.Endpoint = endpoint
		if _, err := presignInternalS3Read(context.Background(), provider, key, http.MethodGet, time.Minute); err == nil { t.Fatalf("arbitrary signing endpoint accepted: %s", endpoint) }
	}
}

func TestMediaNormalizationRecognizesOnlyOwnOrigins(t *testing.T) {
	previous := config.Cfg
	config.Cfg.PublicBaseURL = "https://canvas.example.test/app"
	t.Cleanup(func() { config.Cfg = previous })
	for _, value := range []string{"/api/files/id/content?ticket=expired", "/media/files/id/content?ticket=old", "https://canvas.example.test/app/api/files/id/content?ticket=forged"} {
		id, own, err := storageMediaObjectID(value)
		if err != nil || !own || id != "id" { t.Fatalf("own URL %q: id=%q own=%v err=%v", value, id, own, err) }
	}
	for _, value := range []string{"https://foreign.example/api/files/id/content?ticket=x", "//foreign.example/api/files/id/content", "data:image/png;base64,a", "blob:https://canvas.example.test/id", "https://canvas.example.test/elsewhere/api/files/id/content"} {
		got, err := NormalizeStorageMediaURL(context.Background(), value)
		if err != nil || got != value { t.Fatalf("external URL changed: %q %v", got, err) }
	}
}

func TestStorageMetadataDoesNotExposeLegacyPublicURL(t *testing.T) {
	value := StorageObjectMetadata{StorageObject: model.StorageObject{ID: "id", PublicURL: "https://old-public.test/object"}, StorageMediaAccess: StorageMediaAccess{URL: "/api/files/id/content?ticket=media", ExpiresAt: "2026-10-17T01:02:03Z"}}
	encoded, err := json.Marshal(value)
	if err != nil { t.Fatal(err) }
	var result map[string]any
	if err := json.Unmarshal(encoded, &result); err != nil { t.Fatal(err) }
	if _, ok := result["publicUrl"]; ok { t.Fatal("publicUrl alias remains") }
	if result["url"] != value.URL || result["expiresAt"] != value.ExpiresAt { t.Fatalf("wrong access DTO: %s", encoded) }
}

func TestPrivateServerStorageAndBackgroundUploadsNeedNoPublicURL(t *testing.T) {
	previous := config.Cfg
	config.Cfg = config.Config{StorageProvider: "s3", StorageEndpoint: "http://silo:9000", StorageBucket: "private", StorageAccessKey: "access", StorageSecretKey: "secret", StoragePathStyle: true}
	t.Cleanup(func() { config.Cfg = previous })
	if !storageProviderConfigured(serverStorageProvider()) { t.Fatal("private Silo incorrectly requires an anonymous public URL") }
	object := model.StorageObject{ID: "object", ObjectKey: "user/object.mp4", CreatedBy: "user", MimeType: "video/mp4", Bytes: 42}
	result, err := uploadedStorageObject(WithUser(context.Background(), model.AuthUser{ID: "user"}), object)
	if err != nil || result.URL != "/api/files/object/content" || result.StorageKey != "server:object" || result.ExpiresAt != "" { t.Fatalf("background upload must stay stable, not invent a browser session: %+v %v", result, err) }
}
