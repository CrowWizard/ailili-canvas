package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestBillingTextSettlementProviderUsageWinsOverLocalCount(t *testing.T) {
	charge := model.BillingCharge{Model: "gpt-4o", Type: model.AIModelTypeText, RequestJSON: `{"estimatedInputTokens":99}`}
	for _, counts := range []string{`"prompt_tokens":7,"completion_tokens":3`, `"prompt_tokens":0,"completion_tokens":0`} {
		payload := []byte(`{"choices":[{"finish_reason":"stop","message":{"content":"lots of visible text 中文解释"}}],"usage":{` + counts + `}}`)
		usage, err := billingResponseUsage(charge, payload, "application/json")
		if err != nil || !usage.Reported || usage.Estimated || usage.InputTokens == 99 {
			t.Fatalf("provider usage replaced: %+v %v", usage, err)
		}
	}
}

func TestBillingTextSettlementMissingUsageIsExplicitEstimate(t *testing.T) {
	charge := model.BillingCharge{Model: "gpt-4o", Type: model.AIModelTypeText, RequestJSON: `{"estimatedInputTokens":19}`}
	for _, payload := range []string{
		`{"choices":[{"finish_reason":"stop","message":{"content":"你好，hello world"}}]}`,
		`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"你好，hello world"}]}]}`,
		`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"你好，hello world"}]}}]}`,
	} {
		usage, err := billingResponseUsage(charge, []byte(payload), "application/json")
		if err != nil || usage.Reported || !usage.Estimated || usage.InputTokens != 19 || usage.OutputTokens <= 0 || usage.TotalTokens != usage.InputTokens+usage.OutputTokens || usage.CachedInputTokens != 0 {
			t.Fatalf("missing provenance: %+v %v", usage, err)
		}
		encoded, err := json.Marshal(usage)
		if err != nil {
			t.Fatal(err)
		}
		var restored model.BillingUsage
		if err := json.Unmarshal(encoded, &restored); err != nil || !restored.Estimated || restored.Reported {
			t.Fatalf("provenance snapshot lost: %+v %v", restored, err)
		}
	}
	charge.RequestJSON = `{}`
	if _, err := billingResponseUsage(charge, []byte(`{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}]}`), "application/json"); err == nil {
		t.Fatal("missing input snapshot became zero cost")
	}
}

func TestBillingTextSettlementInvalidUsageAndIncompleteOutputNeverFallback(t *testing.T) {
	charge := model.BillingCharge{Model: "gpt-4o", Type: model.AIModelTypeText, RequestJSON: `{"estimatedInputTokens":19}`}
	for _, payload := range []string{
		`{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}],"usage":null}`,
		`{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}],"billingUsage":{"estimated":true,"inputTokens":1,"outputTokens":1}}`,
		`{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}],"usage":{}}`,
		`{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}],"usage":{"prompt_tokens":1}}`,
		`{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":-1}}`,
		`{"choices":[{"finish_reason":"length","message":{"content":"partial"}}]}`,
		`{"status":"incomplete","output":[]}`,
		`{"error":{"message":"failed"}}`,
	} {
		if usage, err := billingResponseUsage(charge, []byte(payload), "application/json"); err == nil || usage.Estimated {
			t.Fatalf("invalid response estimated: %s %+v %v", payload, usage, err)
		}
	}
}

func TestBillingTextCaptureEstimateRequiresCompleteStream(t *testing.T) {
	charge := model.BillingCharge{Model: "gpt-4o", Type: model.AIModelTypeText, RequestJSON: `{"estimatedInputTokens":19}`}
	complete := textSSE(`{"choices":[{"index":0,"delta":{"content":"Hel"}}]}`, `{"choices":[{"index":0,"delta":{"content":"lo世界"},"finish_reason":"stop"}]}`, "[DONE]")
	capture := NewBillingUsageCapture(model.AIModelTypeText)
	_, _ = capture.Write([]byte(complete))
	usage, err := billingCaptureUsage(charge, capture)
	if err != nil || !usage.Estimated {
		t.Fatalf("complete stream not estimated: %+v %v", usage, err)
	}
	direct, err := billingResponseUsage(charge, []byte(`{"choices":[{"finish_reason":"stop","message":{"content":"Hello世界"}}]}`), "application/json")
	if err != nil || direct.OutputTokens != usage.OutputTokens {
		t.Fatalf("deltas counted separately: %+v %+v %v", usage, direct, err)
	}
	for _, stream := range []string{
		textSSE(`{"choices":[{"delta":{"content":"partial"}}]}`),
		textSSE(`{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}],"usage":null}`, "[DONE]"),
		textSSE(`{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1}}`, "[DONE]"),
		textSSE(`{"choices":[{"delta":{"content":"`+strings.Repeat("x", billingUsageCaptureLimit)+`"},"finish_reason":"stop"}]}`, "[DONE]"),
	} {
		capture := NewBillingUsageCapture(model.AIModelTypeText)
		_, _ = capture.Write([]byte(stream))
		if usage, err := billingCaptureUsage(charge, capture); err == nil || usage.Estimated {
			t.Fatalf("incomplete/invalid stream estimated: %+v %v", usage, err)
		}
	}
}

func TestBillingCaptureMissingUsageAcrossNativeProtocols(t *testing.T) {
	charge := model.BillingCharge{Model: "gpt-4o", Type: model.AIModelTypeText, RequestJSON: `{"estimatedInputTokens":7}`}
	for _, stream := range []string{
		textSSE(`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Hello世界"}]}]}}`),
		textSSE(`{"candidates":[{"content":{"parts":[{"text":"Hello世界"}]},"finishReason":"STOP"}]}`),
	} {
		capture := NewBillingUsageCapture(model.AIModelTypeText)
		_, _ = capture.Write([]byte(stream))
		usage, err := billingCaptureUsage(charge, capture)
		if err != nil || !usage.Estimated || usage.Reported || usage.InputTokens != 7 || usage.OutputTokens <= 0 {
			t.Fatalf("native stream missing estimate: %+v %v", usage, err)
		}
	}
}
