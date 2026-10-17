package service

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestMediaPreserveBillingUsageKeepsOriginalProviderCounters(t *testing.T) {
	raw := []byte(`{"status":"completed","duration":"1.125","resolution":"1280x720","generate_audio":true,"usage":{"output_tokens":17,"total_tokens":23},"prompt":"private prompt","media":"private media"}`)
	transformed := []byte(`{"id":"provider-task","status":"completed","video_url":"https://example.com/output.mp4"}`)
	payload := MediaPreserveBillingUsage(raw, transformed)
	usage, err := ParseBillingUsage(model.AIModelTypeVideo, payload, "application/json")
	if err != nil {
		t.Fatal(err)
	}
	if !usage.Reported || usage.DurationMillis != 1125 || usage.OutputTokens != 17 || usage.TotalTokens != 23 || !usage.OutputTokensReported || !usage.TotalTokensReported || usage.Audio != "on" {
		t.Fatalf("provider usage lost during adaptation: %+v", usage)
	}
	if bytes.Contains(payload, []byte("private prompt")) || bytes.Contains(payload, []byte("private media")) {
		t.Fatal("original provider payload leaked into pricing metadata")
	}
	var response map[string]json.RawMessage
	if err := json.Unmarshal(payload, &response); err != nil {
		t.Fatal(err)
	}
	if string(response["id"]) != `"provider-task"` || response["video_url"] == nil {
		t.Fatalf("provider response contract lost: %s", payload)
	}
}

func TestMediaPreserveBillingUsageCannotTurnQueuedResponseIntoCompletion(t *testing.T) {
	payload := MediaPreserveBillingUsage(
		[]byte(`{"id":"provider-task","status":"queued","duration":8,"size":"720p"}`),
		[]byte(`{"id":"provider-task","status":"completed","seconds":8,"size":"720p"}`),
	)
	if usage, err := ParseBillingUsage(model.AIModelTypeVideo, payload, "application/json"); err == nil || usage.Reported {
		t.Fatalf("adapter-generated completion made queued usage billable: %+v %v", usage, err)
	}
}

func TestMediaPreserveBillingUsageKeepsExplicitZeroTokenPresence(t *testing.T) {
	payload := MediaPreserveBillingUsage(
		[]byte(`{"status":"completed","usage":{"total_tokens":0}}`),
		[]byte(`{"id":"provider-task","status":"completed"}`),
	)
	usage, err := ParseBillingUsage(model.AIModelTypeVideo, payload, "application/json")
	if err != nil {
		t.Fatal(err)
	}
	if !usage.Reported || !usage.TotalTokensReported || usage.OutputTokensReported || usage.TotalTokens != 0 {
		t.Fatalf("zero token presence changed: %+v", usage)
	}
}
