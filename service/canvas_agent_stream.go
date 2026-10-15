package service

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// Each Responses event is translated as it arrives; output indexes and call IDs keep native tool pairs intact.
func writeAgentResponsesStream(w http.ResponseWriter, body io.Reader) error {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	id := "chatcmpl_" + uuid.NewString()
	calls := map[int]int{}
	argsSeen := map[int]bool{}
	toolCount := 0
	completed := false
	emit := func(delta map[string]any, finish any, usage any) error {
		chunk := map[string]any{"id": id, "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
		if usage != nil {
			chunk["usage"] = usage
		}
		raw, e := json.Marshal(chunk)
		if e != nil {
			return e
		}
		_, e = fmt.Fprintf(w, "data: %s\n\n", raw)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		return e
	}
	e := readAgentSSE(body, func(data []byte) error {
		if string(data) == "[DONE]" {
			return nil
		}
		var ev map[string]any
		if json.Unmarshal(data, &ev) != nil {
			return errors.New("invalid Responses stream event")
		}
		kind := agentString(ev["type"])
		switch kind {
		case "response.output_text.delta":
			return emit(map[string]any{"content": ev["delta"]}, nil, nil)
		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			return emit(map[string]any{"reasoning_content": ev["delta"]}, nil, nil)
		case "response.output_item.added":
			item, _ := ev["item"].(map[string]any)
			if item["type"] == "function_call" {
				index := agentNumber(ev["output_index"])
				calls[index] = toolCount
				toolCount++
				callID := agentString(item["call_id"])
				if callID == "" {
					return errors.New("Responses function call missing ID")
				}
				return emit(map[string]any{"tool_calls": []any{map[string]any{"index": calls[index], "id": callID, "type": "function", "function": map[string]any{"name": item["name"], "arguments": ""}}}}, nil, nil)
			}
		case "response.function_call_arguments.delta":
			index := agentNumber(ev["output_index"])
			mapped, ok := calls[index]
			if !ok {
				return errors.New("Responses function args arrived without declaration")
			}
			argsSeen[index] = true
			return emit(map[string]any{"tool_calls": []any{map[string]any{"index": mapped, "function": map[string]any{"arguments": ev["delta"]}}}}, nil, nil)
		case "response.function_call_arguments.done":
			index := agentNumber(ev["output_index"])
			mapped, ok := calls[index]
			if !ok {
				return errors.New("Responses function result missing declaration")
			}
			if !argsSeen[index] {
				return emit(map[string]any{"tool_calls": []any{map[string]any{"index": mapped, "function": map[string]any{"arguments": ev["arguments"]}}}}, nil, nil)
			}
		case "response.completed":
			response, _ := ev["response"].(map[string]any)
			status := agentString(response["status"])
			if status != "" && status != "completed" {
				return errors.New("Responses completion was not successful")
			}
			completed = true
			finish := "stop"
			if toolCount > 0 {
				finish = "tool_calls"
			}
			return emit(map[string]any{}, finish, agentResponsesUsage(response["usage"]))
		case "response.failed", "response.incomplete", "error":
			return errors.New("Responses provider reported interrupted completion")
		}
		return nil
	})
	if e != nil {
		return e
	}
	if !completed {
		return errors.New("Responses stream ended before completion")
	}
	_, e = io.WriteString(w, "data: [DONE]\n\n")
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	return e
}
func agentResponsesUsage(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	out := map[string]any{"prompt_tokens": m["input_tokens"], "completion_tokens": m["output_tokens"], "total_tokens": m["total_tokens"]}
	if x, ok := m["output_tokens_details"]; ok {
		out["completion_tokens_details"] = x
	}
	if x, ok := m["input_tokens_details"]; ok {
		out["prompt_tokens_details"] = x
	}
	return out
}
func readAgentSSE(body io.Reader, handle func([]byte) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	data := strings.Builder{}
	flush := func() error {
		if data.Len() == 0 {
			return nil
		}
		raw := data.String()
		data.Reset()
		return handle([]byte(strings.TrimSuffix(raw, "\n")))
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if e := flush(); e != nil {
				return e
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			value := strings.TrimPrefix(line, "data:")
			value = strings.TrimPrefix(value, " ")
			data.WriteString(value)
			data.WriteByte('\n')
		}
	}
	if e := scanner.Err(); e != nil {
		return e
	}
	return flush()
}
