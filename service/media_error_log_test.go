package service

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMediaErrorLogSummary(t *testing.T) {
	got := mediaErrorLogSummary(`{"code":45000000,"message":"invalid secret-key","audio":"YWJj","audio_data":"YWJj"}`, "application/json", "secret-key")
	for _, want := range []string{"45000000", "invalid", "[redacted]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	for _, secret := range []string{"secret-key", "YWJj"} {
		if strings.Contains(got, secret) {
			t.Fatalf("leaked %q in %s", secret, got)
		}
	}
	got = mediaErrorLogSummary("raw audio bytes", "audio/mpeg", "")
	if strings.Contains(got, "raw audio bytes") || !strings.Contains(got, "bytes=15") {
		t.Fatalf("binary summary = %s", got)
	}
	got = mediaErrorLogSummary(strings.Repeat("错", 5000), "text/plain", "")
	if !utf8.ValidString(got) || !strings.HasSuffix(got, " [truncated]") || len([]rune(got)) > 4110 {
		t.Fatalf("invalid bounded summary: length=%d", len([]rune(got)))
	}
}
