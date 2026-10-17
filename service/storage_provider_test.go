package service

import (
	"testing"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
)

func TestValidateEnabledStorageProviderTypes(t *testing.T) {
	if err := validateEnabledStorageProviderTypes([]model.StorageProvider{
		{Type: model.StorageProviderTypeS3, Enabled: true, PublicBaseURL: "https://media-a.example.com/bucket"},
		{Type: model.StorageProviderTypeS3, Enabled: true, PublicBaseURL: "https://media-b.example.com/bucket"},
	}); err != nil {
		t.Fatalf("same provider type should be allowed: %v", err)
	}
	if err := validateEnabledStorageProviderTypes([]model.StorageProvider{
		{Type: model.StorageProviderTypeWebDAV, Enabled: true},
		{Type: model.StorageProviderTypeWebDAV, Enabled: true},
	}); err != nil {
		t.Fatalf("same WebDAV type should be allowed: %v", err)
	}
	if err := validateEnabledStorageProviderTypes([]model.StorageProvider{
		{Type: model.StorageProviderTypeS3, Enabled: true},
		{Type: model.StorageProviderTypeWebDAV, Enabled: true},
	}); err == nil {
		t.Fatal("mixed enabled provider types should be rejected")
	}
	if err := validateEnabledStorageProviderTypes([]model.StorageProvider{{Type: "unknown"}}); err == nil {
		t.Fatal("unknown provider type should be rejected")
	}
}

func TestValidateUserStorageProviderTypes(t *testing.T) {
	enabled := true
	disabled := false
	if err := validateUserStorageProviderTypes(UserStorageProviders{
		S3:     &StorageObjectProviderInput{Enabled: &enabled},
		WebDAV: &StorageObjectProviderInput{Enabled: &disabled},
	}); err != nil {
		t.Fatalf("only one enabled user provider should be allowed: %v", err)
	}
	if err := validateUserStorageProviderTypes(UserStorageProviders{
		S3:     &StorageObjectProviderInput{Enabled: &enabled},
		WebDAV: &StorageObjectProviderInput{Enabled: &enabled},
	}); err == nil {
		t.Fatal("two enabled user provider types should be rejected")
	}
}

func TestStorageProviderConfigured(t *testing.T) {
	if !storageProviderConfigured(model.StorageProvider{
		Type: model.StorageProviderTypeS3, Endpoint: "https://s3.example.com", Bucket: "media", AccessKeyID: "key", SecretAccessKey: "secret", PublicBaseURL: "https://cdn.example.com/media",
	}) {
		t.Fatal("complete S3 provider should be configured")
	}

	webDAV := normalizeStorageProvider(model.StorageProvider{
		Type: model.StorageProviderTypeWebDAV, Endpoint: "https://dav.example.com", Username: "user", Password: "password",
	})
	if webDAV.PathPrefix != "canvas" {
		t.Fatalf("WebDAV default path prefix = %q, want canvas", webDAV.PathPrefix)
	}
	if !storageProviderConfigured(webDAV) {
		t.Fatal("complete WebDAV provider should be configured")
	}
	if storageProviderConfigured(model.StorageProvider{
		Type: model.StorageProviderTypeWebDAV, Endpoint: "https://dav.example.com",
	}) {
		t.Fatal("WebDAV provider without credentials should be incomplete")
	}
}

func TestCleanStoragePath(t *testing.T) {
	if got, err := cleanStoragePath("/infinite-canvas/user/file.png/"); err != nil || got != "infinite-canvas/user/file.png" {
		t.Fatalf("cleanStoragePath() = %q, %v", got, err)
	}
	for _, value := range []string{"", ".", "..", "a//b", "a/../b"} {
		if _, err := cleanStoragePath(value); err == nil {
			t.Fatalf("cleanStoragePath(%q) should fail", value)
		}
	}
}

func TestNewWebDAVClientValidatesEndpoint(t *testing.T) {
	for _, endpoint := range []string{"", "ftp://dav.example.com", "https://user:pass@dav.example.com", "https://dav.example.com/#fragment"} {
		if _, err := newWebDAVClient(model.StorageProvider{Endpoint: endpoint}); err == nil {
			t.Fatalf("newWebDAVClient(%q) should fail", endpoint)
		}
	}
	if _, err := newWebDAVClient(model.StorageProvider{Endpoint: "https://dav.example.com/webdav"}); err != nil {
		t.Fatalf("valid WebDAV endpoint should be accepted: %v", err)
	}
}

func TestNormalizedPublicStorageUsesServerConfiguration(t *testing.T) {
	saved := config.Cfg
	t.Cleanup(func() { config.Cfg = saved })
	for _, test := range []struct {
		name       string
		configured bool
		storedMode string
		wantMode   string
	}{
		{name: "configured server overrides local database setting", configured: true, storedMode: "local_indexeddb", wantMode: "server_sqlite_s3"},
		{name: "incomplete server overrides cloud database setting", storedMode: "server_sqlite_s3", wantMode: "local"},
	} {
		t.Run(test.name, func(t *testing.T) {
			config.Cfg = config.Config{
				StorageProvider: "s3", StorageEndpoint: "http://silo:9000", StorageBucket: "infinite-canvas",
				StorageAccessKey: "access", StoragePublicURL: "https://canvas.example.com/infinite-canvas",
				VideoReferenceInputMode: "data_url",
			}
			if test.configured {
				config.Cfg.StorageSecretKey = "secret"
			}
			storage, err := PublicStorageConfig()
			if err != nil {
				t.Fatal(err)
			}
			if storage.Mode != test.wantMode || storage.AllowUserGlobalProvider != test.configured || storage.VideoReferenceInputMode != "data_url" {
				t.Fatalf("unexpected effective storage: %#v", storage)
			}
			settings := normalizeSettings(model.Settings{Public: model.PublicSetting{Storage: model.PublicStorageSetting{Mode: test.storedMode}}})
			if settings.Public.Storage != storage {
				t.Fatalf("settings storage = %#v, endpoint storage = %#v", settings.Public.Storage, storage)
			}
		})
	}
}
