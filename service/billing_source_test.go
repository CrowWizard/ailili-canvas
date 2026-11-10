package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func sourceTestCharge(t *testing.T, kind, source, unit string) model.BillingCharge {
	t.Helper()
	price := `{"model":"source-test","type":"` + kind + `","usageSource":"` + source + `","reserveCredits":10,`
	switch kind {
	case "image":
		price += `"image":{"unit":"` + unit + `","rules":[{"size":"auto","quality":"auto","credits":4}]}}`
	case "video":
		price += `"video":{"unit":"` + unit + `","tokenField":"output","rules":[{"size":"auto","audio":"any","credits":16}]}}`
		if unit != "token" {
			var fields map[string]any
			_ = json.Unmarshal([]byte(price), &fields)
			delete(fields["video"].(map[string]any), "tokenField")
			encoded, _ := json.Marshal(fields)
			price = string(encoded)
		}
	case "audio":
		price += `"audio":{"credits":7}}`
	}
	return model.BillingCharge{Type: model.AIModelType(kind), PricingJSON: price,
		RequestJSON: `{"count":3,"durationMillis":6000,"size":"auto","quality":"auto","audio":"any"}`}
}

func TestBillingRequestSourceUsesSnapshotAfterSuccessfulResponse(t *testing.T) {
	for _, tc := range []struct {
		kind, unit, payload, contentType string
		want                             int
	}{
		{"video", "second", `{"status":"completed","video_url":"https://example.test/v.mp4","error":"","billingUsage":{"reported":false}}`, "application/json", 96},
		{"video", "second", `{"status":"completed","duration":9,"video_url":"https://example.test/v.mp4"}`, "application/json", 96},
		{"video", "request", `{"status":"completed","video_url":"https://example.test/v.mp4"}`, "application/json", 16},
		{"image", "image", `{"data":[{"url":"https://example.test/a.png"}]}`, "application/json", 12},
		{"image", "request", `{"data":[{"url":"https://example.test/a.png"}]}`, "application/json", 4},
		{"audio", "request", "audio bytes", "audio/mpeg", 7},
	} {
		t.Run(tc.kind+tc.unit+tc.payload, func(t *testing.T) {
			charge := sourceTestCharge(t, tc.kind, "request", tc.unit)
			usage, err := billingResponseUsage(charge, []byte(tc.payload), tc.contentType)
			if err != nil {
				t.Fatal(err)
			}
			var price model.ModelCost
			var request model.BillingRequest
			if json.Unmarshal([]byte(charge.PricingJSON), &price) != nil ||
				json.Unmarshal([]byte(charge.RequestJSON), &request) != nil {
				t.Fatal("invalid fixture")
			}
			actual, err := CalculateModelBilling(price, request, usage)
			if err != nil || actual != tc.want {
				t.Fatalf("actual=%d want=%d err=%v usage=%+v", actual, tc.want, err, usage)
			}
			encoded, _ := json.Marshal(usage)
			var provenance map[string]any
			_ = json.Unmarshal(encoded, &provenance)
			if provenance["requested"] != true || usage.Reported {
				t.Fatalf("request provenance missing: %s", encoded)
			}
		})
	}
}

func TestBillingRequestSourceRejectsUnconfirmedResponses(t *testing.T) {
	charge := sourceTestCharge(t, "video", "request", "second")
	for _, payload := range []string{
		`{"status":"processing","progress":100}`,
		`{"status":"processing","video_url":"https://example.test/v.mp4"}`,
		`{"status":"failed","video_url":"https://example.test/v.mp4"}`,
		`{"status":"completed","error":"provider failed"}`,
		`{"status":"failed","data":{"status":"completed","video_url":"https://example.test/v.mp4"}}`,
		`{"error":{"message":"failed"},"data":{"error":"","status":"completed"}}`,
		`{"done":false,"status":"completed"}`,
		`{"id":"task"}`, `not json`,
	} {
		if _, err := billingResponseUsage(charge, []byte(payload), "application/json"); err == nil {
			t.Fatalf("unconfirmed response was billable: %s", payload)
		}
	}
}

func TestBillingResultSourceDoesNotUseRequestedDuration(t *testing.T) {
	charge := sourceTestCharge(t, "video", "result", "second")
	var price model.ModelCost
	var request model.BillingRequest
	_ = json.Unmarshal([]byte(charge.PricingJSON), &price)
	_ = json.Unmarshal([]byte(charge.RequestJSON), &request)
	if _, err := CalculateModelBilling(price, request, model.BillingUsage{Reported: true}); err == nil {
		t.Fatal("result source fell back to requested duration")
	}
	actual, err := CalculateModelBilling(price, request, model.BillingUsage{Reported: true, DurationMillis: 2000})
	if err != nil || actual != 32 {
		t.Fatalf("actual=%d err=%v", actual, err)
	}
}

func TestBillingRequestSourceCannotBeUsedForTokens(t *testing.T) {
	charge := sourceTestCharge(t, "video", "request", "token")
	var price model.ModelCost
	if err := json.Unmarshal([]byte(charge.PricingJSON), &price); err != nil {
		t.Fatal(err)
	}
	if ValidateModelCost(price) == nil {
		t.Fatal("request source accepted for Token billing")
	}
}

func TestBillingSourceRejectsSupplierRequestedProvenance(t *testing.T) {
	for _, source := range []string{"request", "result"} {
		charge := sourceTestCharge(t, "image", source, "image")
		payload := []byte(`{"billingUsage":{"requested":true,"reported":false,"images":3}}`)
		if _, err := billingResponseUsage(charge, payload, "application/json"); err == nil {
			t.Fatalf("supplier requested provenance was accepted for %s", source)
		}
	}
}

func TestBillingRequestSourceIgnoresMissingCountersButRequiresOutput(t *testing.T) {
	charge := sourceTestCharge(t, "image", "request", "image")
	for _, payload := range []string{
		`{"data":[{"url":"https://example.test/a.png"}],"billingUsage":{"reported":false}}`,
		`{"data":[{"url":"https://example.test/a.png"}],"usage":{"images":"invalid"}}`,
	} {
		if usage, err := billingResponseUsage(charge, []byte(payload), "application/json"); err != nil || !usage.Requested || usage.Images != 3 {
			t.Fatalf("successful image should use three requested images: %+v %v", usage, err)
		}
	}
	for _, payload := range []string{
		`{"billingUsage":{"reported":true,"images":3}}`,
		`{"status":"processing","data":[{"url":"https://example.test/a.png"}]}`,
		`{"error":{"message":"failed"},"data":[{"url":"https://example.test/a.png"}]}`,
	} {
		if _, err := billingResponseUsage(charge, []byte(payload), "application/json"); err == nil {
			t.Fatalf("unconfirmed image was billable: %s", payload)
		}
	}
}

func TestBillingRequestSourceCaptureCompletion(t *testing.T) {
	charge := sourceTestCharge(t, "image", "request", "image")
	output := `{"data":[{"url":"https://example.test/a.png"}],"billingUsage":{"reported":false}}`
	for _, tc := range []struct {
		name, payload string
		success       bool
	}{
		{"native", output, true},
		{"complete", "data: " + output + "\n\ndata: [DONE]\n\n", true},
		{"partial", "data: " + output + "\n\n", false},
		{"truncated", "data: " + output + "\n\ndata: [DONE]", false},
		{"failed", "data: " + output + "\n\ndata: {\"error\":\"failed\"}\n\ndata: [DONE]\n\n", false},
		{"invalid_then_output", "data: not json\n\ndata: " + output + "\n\ndata: [DONE]\n\n", false},
		{"oversized_then_output", "data: " + strings.Repeat("x", billingUsageCaptureLimit+1) + "\n\ndata: " + output + "\n\ndata: [DONE]\n\n", false},
		{"pending_after_output", "data: " + output + "\n\ndata: {\"status\":\"processing\"}\n\ndata: [DONE]\n\n", false},
		{"gemini", "data: {\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"inlineData\":{\"mimeType\":\"image/png\",\"data\":\"fixture\"}}]}}]}\n\n", true},
		{"gemini_truncated", "data: {\"candidates\":[{\"finishReason\":\"MAX_TOKENS\",\"content\":{\"parts\":[{\"inlineData\":{\"mimeType\":\"image/png\",\"data\":\"fixture\"}}]}}]}\n\ndata: [DONE]\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			capture := NewBillingUsageCapture(charge.Type)
			_, _ = capture.Write([]byte(tc.payload))
			usage, err := billingCaptureUsage(charge, capture)
			if tc.success && (err != nil || !usage.Requested || usage.Images != 3) {
				t.Fatalf("successful capture did not use snapshot: %+v %v", usage, err)
			}
			if !tc.success && err == nil {
				t.Fatal("unconfirmed capture was billable")
			}
		})
	}
}
