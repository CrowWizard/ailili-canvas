package service

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
)

type agentPromptJSONError struct{ Content string }

func (e *agentPromptJSONError) Error() string {
	return "prompt tool channel returned invalid action JSON"
}

// Prompt-only models stream their JSON envelope. Progress reaches the adapter as it arrives;
// action bytes are retained until the complete batch can be validated.
func collectAgentPromptStream(w http.ResponseWriter, body io.Reader, responses bool) ([]byte, error) {
	protocol := "chat"
	if responses {
		protocol = "responses"
	}
	return readStreamingTextBody(body, protocol, func() error {
		// Do not expose unvalidated action JSON as assistant text.
		if _, err := io.WriteString(w, ": provider-progress\n\n"); err != nil {
			return err
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		return nil
	})
}
func writeAgentPromptResponse(w http.ResponseWriter, body io.Reader, mode agentProtocolConversion) error {
	if mode.stream {
		w.Header().Set("Content-Type", "text/event-stream")
		raw, e := collectAgentPromptStream(w, body, mode.responses)
		if e != nil {
			return e
		}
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
