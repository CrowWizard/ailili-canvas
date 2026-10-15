package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type agentPromptJSONError struct{ Content string }

func (e *agentPromptJSONError) Error() string {
	return "prompt tool channel returned invalid action JSON"
}

// Prompt-only models stream their JSON envelope. Progress reaches the adapter as it arrives;
// action bytes are retained until the complete batch can be validated.
func collectAgentPromptStream(w http.ResponseWriter, body io.Reader, responses bool) ([]byte, error) {
	text := strings.Builder{}
	reasoning := strings.Builder{}
	completed := false
	usage := any(nil)
	if e := readAgentSSE(body, func(raw []byte) error {
		if string(raw) == "[DONE]" {
			completed = true
			return nil
		}
		var p map[string]any
		if json.Unmarshal(raw, &p) != nil {
			return errors.New("invalid prompt stream")
		}
		if responses {
			switch p["type"] {
			case "response.output_text.delta":
				text.WriteString(agentRawText(p["delta"]))
			case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
				reasoning.WriteString(agentRawText(p["delta"]))
			case "response.completed":
				completed = true
				r, _ := p["response"].(map[string]any)
				usage = agentResponsesUsage(r["usage"])
			case "response.failed", "response.incomplete", "error":
				return errors.New("prompt model stream failed")
			}
		} else {
			if p["error"] != nil {
				return errors.New("prompt model stream failed")
			}
			choices, _ := p["choices"].([]any)
			for _, choice := range choices {
				c, _ := choice.(map[string]any)
				delta, _ := c["delta"].(map[string]any)
				text.WriteString(agentRawText(delta["content"]))
				reasoning.WriteString(agentRawText(delta["reasoning_content"]))
				if c["finish_reason"] != nil {
					completed = true
				}
			}
			if u := p["usage"]; u != nil {
				usage = u
			}
		}
		// A heartbeat keeps the actual upstream stream alive without projecting unvalidated JSON as answer text.
		if _, e := io.WriteString(w, ": provider-progress\n\n"); e != nil {
			return e
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		return nil
	}); e != nil {
		return nil, e
	}
	if !completed {
		return nil, errors.New("prompt stream interrupted")
	}
	return json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": text.String(), "reasoning_content": reasoning.String()}}}, "usage": usage})
}
func writeAgentPromptResponse(w http.ResponseWriter, body io.Reader, mode agentProtocolConversion) error {
	if mode.stream {
		w.Header().Set("Content-Type", "text/event-stream")
		raw, e := collectAgentPromptStream(w, body, mode.responses)
		if e != nil {
			return e
		}
		mode.responses = false
		return writeAgentConvertedResponse(w, bytes.NewReader(raw), mode)
	}
	return writeAgentConvertedResponse(w, body, mode)
}
func agentCorrectionRequest(body []byte, responses bool, invalid string) ([]byte, error) {
	var input map[string]any
	if e := json.Unmarshal(body, &input); e != nil {
		return nil, e
	}
	instruction := "上一轮 action JSON 无效，整批没有执行。只纠正一次，返回合法 JSON 对象，包含 message 字符串和 actions 数组，每项含 name 与 arguments 对象。请勿重复假定已提交的操作。参数 schema：" + agentJSON(CanvasAgentToolDefinitions())
	if responses {
		items, _ := input["input"].([]any)
		input["input"] = append(items, map[string]any{"role": "assistant", "content": invalid}, map[string]any{"role": "user", "content": instruction})
	} else {
		items, _ := input["messages"].([]any)
		input["messages"] = append(items, map[string]any{"role": "assistant", "content": invalid}, map[string]any{"role": "user", "content": instruction})
	}
	return json.Marshal(input)
}
func agentRawText(v any) string { s, _ := v.(string); return s }
