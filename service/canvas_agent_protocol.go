package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/CrowWizard/canvas/model"
	jsonrepair "github.com/RealAlexandreAI/json-repair"
	"github.com/google/uuid"
)

type agentProtocolConversion struct {
	responses   bool
	promptTools bool
	stream      bool
}

func prepareAgentProtocolRequest(input map[string]any, ch model.ModelChannel, cfg map[string]any) ([]byte, string, agentProtocolConversion, error) {
	mode := agentProtocolConversion{responses: ch.Protocol == "responses" || ch.TextAPIMode == "responses"}
	mode.stream, _ = input["stream"].(bool)
	if tools, _ := input["tools"].([]any); len(tools) > 0 {
		for _, key := range []string{"toolCalling", "agentToolCalling", "nativeToolCalling"} {
			if value, ok := cfg[key].(bool); ok && !value {
				mode.promptTools = true
			}
		}
	}
	if mode.promptTools {
		delete(input, "tools")
		delete(input, "tool_choice")
		delete(input, "parallel_tool_calls")
		input["stream"] = mode.stream
		delete(input, "stream_options")
		messages, _ := input["messages"].([]any)
		for _, raw := range messages {
			m, _ := raw.(map[string]any)
			if m["role"] == "tool" {
				m["role"] = "user"
				m["content"] = "真实工具结果：" + agentString(m["content"])
				delete(m, "tool_call_id")
			}
			if calls, ok := m["tool_calls"].([]any); ok && len(calls) > 0 {
				m["content"] = agentString(m["content"]) + "\n此前已请求的操作：" + agentJSON(calls)
			}
			delete(m, "tool_calls")
		}
		guidance := "本渠道不支持原生 tool calling。每轮只输出一个 JSON 对象：{\"message\":\"给用户的简短说明\",\"actions\":[{\"name\":\"真实工具名\",\"arguments\":{}}]}。需要操作时 actions 非空，完成时 actions 为空。每批最多 12 个动作，必须等待真实结果后再决定下一轮。动作参数 schema：" + agentJSON(CanvasAgentToolDefinitions())
		input["messages"] = append([]any{map[string]any{"role": "system", "content": guidance}}, messages...)
	}
	endpoint := "/chat/completions"
	if mode.responses {
		out := map[string]any{"model": input["model"], "stream": mode.stream}
		items := []any{}
		messages, _ := input["messages"].([]any)
		for _, raw := range messages {
			m, _ := raw.(map[string]any)
			role := agentString(m["role"])
			if role == "tool" {
				items = append(items, map[string]any{"type": "function_call_output", "call_id": m["tool_call_id"], "output": m["content"]})
				continue
			}
			if calls, ok := m["tool_calls"].([]any); ok {
				for _, rawCall := range calls {
					call, _ := rawCall.(map[string]any)
					fn, _ := call["function"].(map[string]any)
					items = append(items, map[string]any{"type": "function_call", "call_id": call["id"], "name": fn["name"], "arguments": fn["arguments"]})
				}
			}
			content := m["content"]
			if parts, ok := content.([]any); ok {
				converted := []any{}
				for _, part := range parts {
					p, _ := part.(map[string]any)
					switch p["type"] {
					case "text":
						t := "input_text"
						if role == "assistant" {
							t = "output_text"
						}
						converted = append(converted, map[string]any{"type": t, "text": p["text"]})
					case "image_url":
						img, _ := p["image_url"].(map[string]any)
						converted = append(converted, map[string]any{"type": "input_image", "image_url": img["url"]})
					}
				}
				content = converted
			}
			if content != nil && content != "" {
				items = append(items, map[string]any{"role": role, "content": content})
			}
		}
		out["input"] = items
		if ts, ok := input["tools"].([]any); ok {
			converted := []any{}
			for _, raw := range ts {
				t, _ := raw.(map[string]any)
				f, _ := t["function"].(map[string]any)
				if f == nil {
					continue
				}
				converted = append(converted, map[string]any{"type": "function", "name": f["name"], "description": f["description"], "parameters": f["parameters"]})
			}
			out["tools"] = converted
		}
		for _, key := range []string{"temperature", "top_p", "parallel_tool_calls"} {
			if v, ok := input[key]; ok {
				out[key] = v
			}
		}
		if v, ok := input["max_completion_tokens"]; ok {
			out["max_output_tokens"] = v
		} else if v, ok := input["max_tokens"]; ok {
			out["max_output_tokens"] = v
		}
		if v, ok := input["reasoning_effort"]; ok {
			out["reasoning"] = map[string]any{"effort": v}
		}
		if format, ok := input["response_format"].(map[string]any); ok {
			converted := format
			if format["type"] == "json_schema" {
				schema, ok := format["json_schema"].(map[string]any)
				if !ok {
					return nil, "", mode, errors.New("invalid structured response format")
				}
				converted = make(map[string]any, len(schema)+1)
				for key, value := range schema {
					converted[key] = value
				}
				converted["type"] = "json_schema"
			}
			out["text"] = map[string]any{"format": converted}
		}
		input = out
		endpoint = "/responses"
	}
	body, e := json.Marshal(input)
	return body, endpoint, mode, e
}
func writeAgentConvertedResponse(w http.ResponseWriter, body io.Reader, mode agentProtocolConversion) error {
	if mode.responses && mode.stream && !mode.promptTools {
		return writeAgentResponsesStream(w, body)
	}
	raw, e := io.ReadAll(io.LimitReader(body, 16*1024*1024+1))
	if e != nil || len(raw) > 16*1024*1024 {
		return errors.New("provider response exceeds limit")
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		return errors.New("invalid provider protocol response")
	}
	if payload["error"] != nil {
		return errors.New("provider reported inference failure")
	}
	message := map[string]any{"role": "assistant", "content": ""}
	usage := payload["usage"]
	if mode.responses {
		usage = agentResponsesUsage(usage)
		text := strings.Builder{}
		calls := []any{}
		outputs, _ := payload["output"].([]any)
		for _, item := range outputs {
			o, _ := item.(map[string]any)
			switch o["type"] {
			case "function_call":
				callID := agentString(o["call_id"])
				if callID == "" {
					return errors.New("Responses function call missing ID")
				}
				calls = append(calls, map[string]any{"id": callID, "type": "function", "function": map[string]any{"name": o["name"], "arguments": o["arguments"]}})
			case "message":
				parts, _ := o["content"].([]any)
				for _, part := range parts {
					p, _ := part.(map[string]any)
					if p["type"] == "output_text" {
						text.WriteString(agentString(p["text"]))
					}
				}
			}
		}
		message["content"] = text.String()
		if len(calls) > 0 {
			message["tool_calls"] = calls
			message["content"] = nil
		}
	} else {
		choices, _ := payload["choices"].([]any)
		if len(choices) == 0 {
			return errors.New("provider returned no choices")
		}
		choice, _ := choices[0].(map[string]any)
		m, _ := choice["message"].(map[string]any)
		if m == nil {
			return errors.New("provider returned no message")
		}
		message = m
	}
	if mode.promptTools {
		content := agentString(message["content"])
		content = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(content, "```json"), "```"), "```"))
		if !json.Valid([]byte(content)) {
			fixed, e := jsonrepair.RepairJSON(content)
			if e != nil {
				return &agentPromptJSONError{Content: content}
			}
			content = fixed
		}
		var envelope struct {
			Message string        `json:"message"`
			Actions []AgentAction `json:"actions"`
		}
		if json.Unmarshal([]byte(content), &envelope) != nil {
			return &agentPromptJSONError{Content: content}
		}
		var check map[string]json.RawMessage
		_ = json.Unmarshal([]byte(content), &check)
		if _, ok := check["actions"]; !ok {
			return &agentPromptJSONError{Content: content}
		}
		if len(envelope.Actions) > 0 {
			message["tool_calls"] = []any{map[string]any{"id": "canvas_" + uuid.NewString(), "type": "function", "function": map[string]any{"name": canvasAgentBatchTool, "arguments": agentJSON(canvasActionsInput{Actions: envelope.Actions})}}}
		}
		message["content"] = envelope.Message
	}
	calls, _ := message["tool_calls"].([]any)
	finish := "stop"
	if len(calls) > 0 {
		finish = "tool_calls"
	}
	id := "chatcmpl_" + uuid.NewString()
	if !mode.stream {
		w.Header().Set("Content-Type", "application/json")
		return json.NewEncoder(w).Encode(map[string]any{"id": id, "object": "chat.completion", "choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": finish}}, "usage": usage})
	}
	w.Header().Set("Content-Type", "text/event-stream")
	delta := map[string]any{"role": "assistant"}
	if content := agentString(message["content"]); content != "" {
		delta["content"] = content
	}
	if len(calls) > 0 {
		chunks := []any{}
		for index, rawCall := range calls {
			call, _ := rawCall.(map[string]any)
			call["index"] = index
			chunks = append(chunks, call)
		}
		delta["tool_calls"] = chunks
	}
	chunk := map[string]any{"id": id, "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": nil}}}
	b, _ := json.Marshal(chunk)
	if _, e = fmt.Fprintf(w, "data: %s\n\n", b); e != nil {
		return e
	}
	end := map[string]any{"id": id, "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}}, "usage": usage}
	b, _ = json.Marshal(end)
	_, e = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	return e
}
