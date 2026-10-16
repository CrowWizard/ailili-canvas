package service

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestAgentSummaryKeepsSchemaAndDoesNotEnterToolFallback(t *testing.T) {
	const summary = `{"goals":["continue"],"facts":["completed read"],"pending":[],"last_output_digest":"done","note":"summary"}`
	schema := json.RawMessage(canvasAgentCompressionSchema)
	for _, protocol := range []string{"openai", "responses"} {
		t.Run(protocol, func(t *testing.T) {
			channel := model.ModelChannel{Protocol: protocol}
			input := map[string]any{"model": "summary-model", "messages": []any{map[string]any{"role": "user", "content": "Summarize historical execution, not execute tools."}}, "max_tokens": 2048, "response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "trajectory_summary", "strict": true, "schema": schema}}}
			body, endpoint, mode, err := prepareAgentProtocolRequest(input, channel, map[string]any{"toolCalling": false})
			if err != nil {
				t.Fatal(err)
			}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request map[string]any
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				var format map[string]any
				if protocol == "responses" {
					text, _ := request["text"].(map[string]any)
					format, _ = text["format"].(map[string]any)
				} else {
					responseFormat, _ := request["response_format"].(map[string]any)
					format, _ = responseFormat["json_schema"].(map[string]any)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if mode.promptTools || format["name"] != "trajectory_summary" || format["strict"] != true || format["schema"] == nil {
					_, _ = io.WriteString(w, textSSE(`{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}}`))
					return
				}
				if protocol == "responses" {
					event, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": summary}}}}}})
					_, _ = io.WriteString(w, textSSE(string(event)))
				} else {
					event, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": summary}, "finish_reason": "stop"}}})
					_, _ = io.WriteString(w, textSSE(string(event), "[DONE]"))
				}
			}))
			defer upstream.Close()
			request, err := http.NewRequest(http.MethodPost, upstream.URL+endpoint, bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if err := PrepareStreamingTextRequest(request, channel, endpoint); err != nil {
				t.Fatal(err)
			}
			response, err := upstream.Client().Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			raw, err := ReadStreamingTextResponse(response, channel, endpoint)
			if err != nil {
				t.Fatalf("structured summary failed through proxy conversion: %v", err)
			}
			writer := httptest.NewRecorder()
			if err := writeAgentConvertedResponse(writer, bytes.NewReader(raw), mode); err != nil {
				t.Fatal(err)
			}
			var completion struct {
				Choices []struct {
					Message struct {
						Content string `json:"content"`
					} `json:"message"`
				} `json:"choices"`
			}
			if err := json.Unmarshal(writer.Body.Bytes(), &completion); err != nil {
				t.Fatal(err)
			}
			if len(completion.Choices) != 1 || completion.Choices[0].Message.Content != summary {
				t.Fatalf("summary was rewritten as tool output: %s", writer.Body.String())
			}
			if _, err := decodeCanvasAgentCompressionSummary(completion.Choices[0].Message.Content); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestResponsesFailureReasonsAreBoundedAndRemainFailures(t *testing.T) {
	for _, reason := range []string{"max_output_tokens", "content_filter", "secret-token https://private.example/provider"} {
		event, _ := json.Marshal(map[string]any{"type": "response.incomplete", "response": map[string]any{"status": "incomplete", "incomplete_details": map[string]any{"reason": reason}, "error": map[string]any{"message": "provider secret raw text"}}})
		_, err := readStreamingTextBody(strings.NewReader(textSSE(string(event))), "responses", nil)
		if err == nil {
			t.Fatal("incomplete response was accepted")
		}
		if reason == "max_output_tokens" || reason == "content_filter" {
			if !strings.Contains(err.Error(), reason) {
				t.Fatalf("missing terminal reason: %v", err)
			}
		}
		if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "https://") {
			t.Fatalf("unsafe provider details escaped: %v", err)
		}
	}
}
