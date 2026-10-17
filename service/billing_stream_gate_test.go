package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

// Model SDKs can stop on the first terminal frame without waiting for EOF. A
// later billing error cannot undo that already-observed successful completion.
func billingGateConsumerOutcome(body string) string {
	outcome := "pending"
	stopped := errors.New("consumer has completed")
	_ = readAgentSSE(strings.NewReader(body), func(data []byte) error {
		var event struct {
			Error   json.RawMessage `json:"error"`
			Type    string          `json:"type"`
			Choices []struct {
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Candidates []struct {
				FinishReason string `json:"finishReason"`
			} `json:"candidates"`
		}
		if string(data) == "[DONE]" {
			outcome = "success"
			return stopped
		}
		if json.Unmarshal(data, &event) != nil {
			return nil
		}
		if len(event.Error) > 0 && string(event.Error) != "null" {
			outcome = "failure"
			return stopped
		}
		if event.Type == "response.completed" {
			outcome = "success"
			return stopped
		}
		for _, choice := range event.Choices {
			if choice.FinishReason != "" {
				outcome = "success"
				return stopped
			}
		}
		for _, candidate := range event.Candidates {
			if candidate.FinishReason != "" {
				outcome = "success"
				return stopped
			}
		}
		return nil
	})
	return outcome
}

func TestBillingStreamGatePreventsEarlySuccessWhenUsageMissing(t *testing.T) {
	for _, test := range []struct {
		name, protocol, progress, completion string
	}{
		{"chat", "openai", textSSE(`{"choices":[{"delta":{"content":"live-progress"},"finish_reason":null}]}`), textSSE(`{"choices":[{"delta":{},"finish_reason":"stop"}]}`, "[DONE]")},
		{"responses", "responses", textSSE(`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"live-progress"}`), textSSE(`{"type":"response.completed","response":{"status":"completed"}}`)},
		{"gemini", "gemini", textSSE(`{"candidates":[{"content":{"parts":[{"text":"live-progress"}]}}]}`), textSSE(`{"candidates":[{"finishReason":"STOP"}]}`)},
	} {
		t.Run(test.name, func(t *testing.T) {
			const failure = "data: {\"error\":{\"message\":\"inference settlement failed\"}}\n\n"
			stream := test.progress + test.completion
			if got := billingGateConsumerOutcome(stream + failure); got != "success" {
				t.Fatalf("fixture must reproduce an SDK ignoring late accounting failure, got %s", got)
			}
			recorder := httptest.NewRecorder()
			writer := &agentInferenceResponseWriter{ResponseWriter: recorder}
			writer.Header().Set("Content-Type", "text/event-stream")
			gate := NewBillingStreamGate(writer)
			response := &http.Response{Body: io.NopCloser(io.TeeReader(&textFragmentReader{data: []byte(stream)}, agentFlushingWriter{gate}))}
			raw, err := ReadStreamingTextResponse(response, model.ModelChannel{Protocol: test.protocol}, "")
			if err != nil {
				t.Fatalf("provider completion must be authoritative before checking usage: %v", err)
			}
			if got := recorder.Body.String(); got != test.progress || billingGateConsumerOutcome(got) != "pending" {
				t.Fatalf("terminal reached SDK before settlement: %s", got)
			}
			if _, err := ParseBillingUsage(model.AIModelTypeText, raw, "application/json"); err == nil {
				t.Fatal("fixture unexpectedly contains settleable usage")
			}
			gate.Discard()
			writer.fail(http.StatusPaymentRequired, "inference settlement failed")
			if got := billingGateConsumerOutcome(recorder.Body.String()); got != "failure" {
				t.Fatalf("SDK observed %s rather than billing failure: %s", got, recorder.Body.String())
			}
		})
	}
}

func TestBillingStreamGateReleasesUsageAndCompletionOnlyAfterCommit(t *testing.T) {
	progress := ": heartbeat\r\n\r\n" + strings.ReplaceAll(textSSE(`{"choices":[{"delta":{"content":"live"},"finish_reason":null}]}`), "\n", "\r\n")
	completion := textSSE(`{"choices":[{"delta":{},"finish_reason":"stop"}]}`, `{"choices":[],"usage":{"prompt_tokens":17,"completion_tokens":9,"total_tokens":26}}`, "[DONE]")
	stream := progress + completion
	recorder := httptest.NewRecorder()
	gate := NewBillingStreamGate(recorder)
	response := &http.Response{Body: io.NopCloser(io.TeeReader(&textFragmentReader{data: []byte(stream)}, agentFlushingWriter{gate}))}
	raw, err := ReadStreamingTextResponse(response, model.ModelChannel{Protocol: "openai"}, "")
	if err != nil {
		t.Fatal(err)
	}
	usage, err := ParseBillingUsage(model.AIModelTypeText, raw, "application/json")
	if err != nil || usage.InputTokens != 17 || usage.OutputTokens != 9 {
		t.Fatalf("terminal gating hid usage from the upstream decoder: %+v, %v", usage, err)
	}
	if recorder.Body.String() != progress || billingGateConsumerOutcome(recorder.Body.String()) != "pending" {
		t.Fatalf("progress changed or completion escaped before commit: %s", recorder.Body.String())
	}
	if err := gate.Commit(); err != nil {
		t.Fatal(err)
	}
	if recorder.Body.String() != stream || billingGateConsumerOutcome(recorder.Body.String()) != "success" {
		t.Fatalf("commit failed to release exact final usage and completion: %s", recorder.Body.String())
	}
	if err := gate.Commit(); err != nil || recorder.Body.String() != stream {
		t.Fatalf("repeated commit replayed stream completion: %v", err)
	}
}

func TestBillingStreamGateProtectsConvertedResponsesCompletion(t *testing.T) {
	stream := textSSE(`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"live-progress"}`, `{"type":"response.completed","response":{"status":"completed"}}`)
	recorder := httptest.NewRecorder()
	writer := &agentInferenceResponseWriter{ResponseWriter: recorder}
	gate := NewBillingStreamGate(writer)
	capture := NewBillingUsageCapture(model.AIModelTypeText)
	if err := writeAgentConvertedResponse(gate, io.TeeReader(strings.NewReader(stream), capture), agentProtocolConversion{responses: true, stream: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(recorder.Body.String(), "live-progress") || billingGateConsumerOutcome(recorder.Body.String()) != "pending" {
		t.Fatalf("converted Responses completed before billing: %s", recorder.Body.String())
	}
	if _, err := capture.Usage(); err == nil {
		t.Fatal("missing usage must fail billing")
	}
	gate.Discard()
	writer.fail(http.StatusPaymentRequired, "inference settlement failed")
	if got := billingGateConsumerOutcome(recorder.Body.String()); got != "failure" {
		t.Fatalf("converted SDK observed %s rather than settlement failure: %s", got, recorder.Body.String())
	}
}

func TestBillingStreamGateLeavesProviderFailureVisibleToDecoder(t *testing.T) {
	stream := textSSE(`{"choices":[{"delta":{"content":"partial"},"finish_reason":"stop"}]}`, `{"error":{"message":"provider failed after finish"}}`)
	gate := NewBillingStreamGate(httptest.NewRecorder())
	response := &http.Response{Body: io.NopCloser(io.TeeReader(strings.NewReader(stream), gate))}
	_, err := ReadStreamingTextResponse(response, model.ModelChannel{Protocol: "openai"}, "")
	if !IsDefiniteTextFailure(err) {
		t.Fatalf("completion gate hid authoritative provider failure: %v", err)
	}
}

func TestBillingStreamGateBoundsPendingTerminalBytes(t *testing.T) {
	recorder := httptest.NewRecorder()
	gate := NewBillingStreamGate(recorder)
	_, _ = io.WriteString(gate, textSSE(`{"choices":[{"finish_reason":"stop"}]}`))
	if _, err := gate.Write(bytes.Repeat([]byte("x"), textResponseLimit)); err == nil {
		t.Fatal("unbounded terminal buffering accepted")
	}
	if len(gate.frame) > textResponseLimit || cap(gate.frame) > textResponseLimit || recorder.Body.Len() != 0 {
		t.Fatal("pending completion exceeded its memory bound or escaped")
	}
	gate.Discard()
	if _, err := io.WriteString(gate, "data: {\"error\":{\"message\":\"billing failed\"}}\n\n"); err != nil || billingGateConsumerOutcome(recorder.Body.String()) != "failure" {
		t.Fatalf("discard did not permit the failure response: %v", err)
	}
}

func TestBillingStreamGateRecognizesNativeJSONAndNamedResponsesTerminal(t *testing.T) {
	for _, body := range []string{
		`{"choices":[{"message":{"content":"complete"},"finish_reason":"stop"}]}`,
		"event: response.completed\ndata: {\"response\":{\"status\":\"completed\"}}\n\n",
		"event: response.failed\ndata: {\"response\":{\"status\":\"failed\"}}\n\n",
		textSSE(`{"type":"response.done","response":{"status":"completed"}}`),
	} {
		recorder := httptest.NewRecorder()
		gate := NewBillingStreamGate(recorder)
		if _, err := io.WriteString(gate, body); err != nil {
			t.Fatal(err)
		}
		if recorder.Body.Len() != 0 {
			t.Fatalf("native terminal escaped before settlement: %s", recorder.Body.String())
		}
		if err := gate.Commit(); err != nil || recorder.Body.String() != body {
			t.Fatalf("commit lost native response bytes: %v", err)
		}
	}
}
