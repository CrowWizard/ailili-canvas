package service

import (
	"net/url"
	"testing"
	"time"

	"github.com/CrowWizard/ailili-canvas/model"
)

func TestS3ObjectURLStyles(t *testing.T) {
	objectKey := "users/user-1/2026/09/08/object.png"
	pathStyle, err := s3ObjectURL(model.StorageProvider{Endpoint: "http://minio:9000/api", Bucket: "media", UsePathStyle: true}, objectKey)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pathStyle.String(), "http://minio:9000/api/media/"+objectKey; got != want {
		t.Fatalf("path-style URL = %q, want %q", got, want)
	}

	virtualHost, err := s3ObjectURL(model.StorageProvider{Endpoint: "https://s3.example.com", Bucket: "media"}, objectKey)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := virtualHost.String(), "https://media.s3.example.com/"+objectKey; got != want {
		t.Fatalf("virtual-host-style URL = %q, want %q", got, want)
	}
}

func TestPresignS3PutObjectSignsContentType(t *testing.T) {
	provider := model.StorageProvider{
		Endpoint: "https://s3.example.com", Region: "us-east-1", Bucket: "media", AccessKeyID: "access", SecretAccessKey: "secret",
	}
	uploadURL, err := presignS3PutObject(provider, "users/user-1/2026/09/08/object.png", "image/png", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(uploadURL)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if got := query.Get("X-Amz-SignedHeaders"); got != "content-type;host" {
		t.Fatalf("signed headers = %q", got)
	}
	for _, key := range []string{"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date", "X-Amz-Expires", "X-Amz-Signature"} {
		if query.Get(key) == "" {
			t.Fatalf("missing %s", key)
		}
	}
}
