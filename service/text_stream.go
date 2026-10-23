package service

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

const textResponseLimit = 16 * 1024 * 1024

type definiteTextFailureError struct{ message string }

func (e *definiteTextFailureError) Error() string       { return e.message }
func (e *definiteTextFailureError) SafeMessage() string { return e.message }

func textProviderFailureMessage(value any, fallback string) string {
	message := ""
	switch item := value.(type) {
	case map[string]any:
		message = agentString(item["message"])
		if message == "" {
			message = agentString(item["msg"])
		}
	case string:
		message = strings.TrimSpace(item)
	}
	if message == "" {
		return fallback
	}
	runes := []rune(message)
	if len(runes) > 512 {
		message = string(runes[:512]) + "…"
	}
	return "文本供应商失败：" + message
}

// IsDefiniteTextFailure reports an authoritative provider rejection, not a
// transport interruption, truncated response, or invalid protocol payload.
func IsDefiniteTextFailure(err error) bool {
	var failure *definiteTextFailureError
	var termination *textResponseTerminationError
	return errors.As(err, &failure) || errors.As(err, &termination)
}

type textResponseTerminationError struct {
	status string
	reason string
}

func (e *textResponseTerminationError) Error() string {
	message := "Responses provider reported " + e.status + " completion"
	if e.reason != "" {
		message += " (" + e.reason + ")"
	}
	return message
}

func responsesTerminationError(response map[string]any, status string) error {
	details, _ := response["incomplete_details"].(map[string]any)
	reason := agentString(details["reason"])
	switch reason {
	case "max_output_tokens", "content_filter":
	default:
		reason = ""
	}
	return &textResponseTerminationError{status: status, reason: reason}
}

// PrepareStreamingTextRequest changes only the transport mode of an already built
// text request. Callers, not this helper, decide whether a request is text inference.
func PrepareStreamingTextRequest(request *http.Request, channel model.ModelChannel, endpoint string) error {
	if request == nil || request.URL == nil || request.Body == nil {
		return errors.New("missing text inference request")
	}
	raw, err := io.ReadAll(request.Body)
	if err != nil {
		return err
	}
	var payload map[string]json.RawMessage
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return errors.New("invalid text inference request")
	}
	protocol := textStreamProtocol(channel, endpoint)
	if protocol == "gemini" {
		if strings.HasSuffix(request.URL.Path, ":generateContent") {
			request.URL.Path = strings.TrimSuffix(request.URL.Path, ":generateContent") + ":streamGenerateContent"
			if request.URL.RawPath != "" {
				request.URL.RawPath = strings.TrimSuffix(request.URL.RawPath, "generateContent") + "streamGenerateContent"
			}
		}
		query := request.URL.Query()
		query.Set("alt", "sse")
		request.URL.RawQuery = query.Encode()
		delete(payload, "stream")
		delete(payload, "stream_options")
	} else {
		payload["stream"] = json.RawMessage("true")
		if protocol == "chat" {
			options := map[string]json.RawMessage{}
			if rawOptions := payload["stream_options"]; len(rawOptions) > 0 && string(rawOptions) != "null" {
				if json.Unmarshal(rawOptions, &options) != nil || options == nil {
					return errors.New("invalid text stream options")
				}
			}
			options["include_usage"] = json.RawMessage("true")
			payload["stream_options"], err = json.Marshal(options)
			if err != nil {
				return err
			}
		}
	}
	raw, err = json.Marshal(payload)
	if err != nil {
		return err
	}
	_ = request.Body.Close()
	request.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil }
	request.Body, _ = request.GetBody()
	request.ContentLength = int64(len(raw))
	request.TransferEncoding = nil
	if request.Header == nil {
		request.Header = make(http.Header)
	}
	request.Header.Del("Content-Length")
	request.Header.Set("Accept", "text/event-stream")
	return nil
}

// ReadStreamingTextResponse restores the provider's native complete JSON response
// at a non-streaming SDK/HTTP boundary. It never retries a started response.
func ReadStreamingTextResponse(response *http.Response, channel model.ModelChannel, endpoint string) ([]byte, error) {
	if response == nil || response.Body == nil {
		return nil, errors.New("missing text inference response")
	}
	return readStreamingTextBody(response.Body, textStreamProtocol(channel, endpoint), nil)
}

func textStreamProtocol(channel model.ModelChannel, endpoint string) string {
	if IsGeminiChannel(channel) || strings.Contains(endpoint, ":generateContent") || strings.Contains(endpoint, ":streamGenerateContent") {
		return "gemini"
	}
	if strings.Contains(endpoint, "/responses") || (endpoint == "" && (channel.Protocol == "responses" || channel.TextAPIMode == "responses")) {
		return "responses"
	}
	return "chat"
}

func readStreamingTextBody(body io.Reader, protocol string, progress func() error) ([]byte, error) {
	limited := &io.LimitedReader{R: body, N: textResponseLimit + 1}
	reader := bufio.NewReader(limited)
	// Some compatible providers ignore stream=true and return real JSON. Sniff
	// the body rather than trusting their often incorrect Content-Type header.
	for {
		first, err := reader.Peek(1)
		if err != nil {
			return nil, err
		}
		if !bytes.ContainsAny(first, " \t\r\n") {
			break
		}
		_, _ = reader.ReadByte()
	}
	first, _ := reader.Peek(1)
	if first[0] == '{' || first[0] == '[' {
		raw, err := io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
		if limited.N <= 0 {
			return nil, errors.New("provider response exceeds limit")
		}
		var payload map[string]any
		if json.Unmarshal(raw, &payload) != nil || payload == nil {
			return nil, errors.New("invalid text inference response")
		}
		if err := validateTextResponse(payload, protocol); err != nil {
			return nil, err
		}
		return raw, nil
	}
	state := newTextStreamState(protocol)
	err := readAgentSSE(reader, func(raw []byte) error {
		if err := state.accept(raw); err != nil {
			return err
		}
		if progress != nil {
			return progress()
		}
		return nil
	})
	if limited.N <= 0 {
		return nil, errors.New("provider response exceeds limit")
	}
	if err != nil {
		return nil, err
	}
	payload, err := state.finish()
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(payload)
	if len(raw) > textResponseLimit {
		return nil, errors.New("provider response exceeds limit")
	}
	return raw, err
}

func validateTextResponse(payload map[string]any, protocol string) error {
	if payload["error"] != nil {
		return &definiteTextFailureError{message: textProviderFailureMessage(payload["error"], "文本供应商返回了失败响应")}
	}
	switch protocol {
	case "responses":
		if payload["status"] != "completed" {
			switch payload["status"] {
			case "incomplete", "failed", "cancelled":
				return responsesTerminationError(payload, agentString(payload["status"]))
			}
			return errors.New("Responses inference did not complete")
		}
		if _, ok := payload["output"].([]any); !ok {
			return errors.New("Responses inference missing output")
		}
		for _, raw := range payload["output"].([]any) {
			item, ok := raw.(map[string]any)
			if !ok {
				return errors.New("invalid Responses output item")
			}
			if item["type"] == "function_call" && (agentString(item["call_id"]) == "" || agentString(item["name"]) == "" || !json.Valid([]byte(agentRawText(item["arguments"])))) {
				return errors.New("Responses inference returned incomplete function call")
			}
		}
	case "gemini":
		feedback, _ := payload["promptFeedback"].(map[string]any)
		if reason := agentString(feedback["blockReason"]); reason != "" && reason != "BLOCK_REASON_UNSPECIFIED" {
			return &definiteTextFailureError{message: "Gemini inference blocked"}
		}
		candidates, _ := payload["candidates"].([]any)
		if len(candidates) == 0 {
			return errors.New("Gemini inference missing candidates")
		}
		for _, raw := range candidates {
			candidate, _ := raw.(map[string]any)
			if err := validateGeminiFinish(agentString(candidate["finishReason"])); err != nil {
				return err
			}
			content, _ := candidate["content"].(map[string]any)
			if _, ok := content["parts"].([]any); !ok {
				return errors.New("Gemini inference missing content")
			}
		}
	default:
		choices, _ := payload["choices"].([]any)
		if len(choices) == 0 {
			return errors.New("text inference missing choices")
		}
		for _, raw := range choices {
			choice, _ := raw.(map[string]any)
			if agentString(choice["finish_reason"]) == "" {
				return errors.New("text inference missing finish reason")
			}
			if choice["finish_reason"] == "content_filter" {
				return &definiteTextFailureError{message: "text inference blocked by content filter"}
			}
			message, ok := choice["message"].(map[string]any)
			if !ok {
				return errors.New("text inference missing message")
			}
			if fn, ok := message["function_call"].(map[string]any); ok && (agentString(fn["name"]) == "" || !json.Valid([]byte(agentRawText(fn["arguments"])))) {
				return errors.New("text inference returned incomplete function call")
			}
			calls, _ := message["tool_calls"].([]any)
			for _, rawCall := range calls {
				call, _ := rawCall.(map[string]any)
				fn, _ := call["function"].(map[string]any)
				if agentString(call["id"]) == "" || agentString(fn["name"]) == "" || !json.Valid([]byte(agentRawText(fn["arguments"]))) {
					return errors.New("text inference returned incomplete tool call")
				}
			}
		}
	}
	return nil
}

func validateGeminiFinish(reason string) error {
	switch reason {
	case "STOP", "MAX_TOKENS":
		return nil
	case "", "FINISH_REASON_UNSPECIFIED":
		return errors.New("Gemini stream ended before completion")
	case "SAFETY", "RECITATION", "LANGUAGE", "OTHER", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "MALFORMED_FUNCTION_CALL", "IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT", "IMAGE_OTHER", "NO_IMAGE", "IMAGE_RECITATION", "UNEXPECTED_TOOL_CALL", "TOO_MANY_TOOL_CALLS", "MISSING_THOUGHT_SIGNATURE":
		return &definiteTextFailureError{message: "Gemini inference blocked or failed"}
	default:
		return errors.New("Gemini inference returned unknown finish reason")
	}
}

type textStreamState struct {
	protocol string
	payload  map[string]any
	items    map[int]map[string]any
	tools    map[int]map[int]map[string]any
	done     bool
}

func newTextStreamState(protocol string) *textStreamState {
	return &textStreamState{protocol: protocol, payload: map[string]any{}, items: map[int]map[string]any{}, tools: map[int]map[int]map[string]any{}}
}

func (s *textStreamState) accept(raw []byte) error {
	if string(raw) == "[DONE]" {
		if s.protocol == "chat" {
			s.done = true
		}
		return nil
	}
	var event map[string]any
	if json.Unmarshal(raw, &event) != nil || event == nil {
		return errors.New("invalid text stream event")
	}
	if event["error"] != nil {
		return &definiteTextFailureError{message: textProviderFailureMessage(event["error"], "文本供应商流返回了失败事件")}
	}
	if s.done {
		return errors.New("text stream data arrived after completion")
	}
	switch s.protocol {
	case "responses":
		return s.acceptResponses(event)
	case "gemini":
		return s.acceptGemini(event)
	default:
		return s.acceptChat(event)
	}
}

func streamIndex(value any) (int, error) {
	if value == nil {
		return 0, nil
	}
	n, ok := value.(float64)
	if !ok || n < 0 || n > float64(textResponseLimit) || n != float64(int(n)) {
		return 0, errors.New("invalid text stream index")
	}
	return int(n), nil
}

func (s *textStreamState) acceptChat(event map[string]any) error {
	for key, value := range event {
		if key != "choices" && (value != nil || key == "usage" || key == "usageMetadata" || key == "billingUsage") {
			s.payload[key] = value
		}
	}
	choices, _ := event["choices"].([]any)
	for _, raw := range choices {
		choice, ok := raw.(map[string]any)
		if !ok {
			return errors.New("invalid text stream choice")
		}
		index, err := streamIndex(choice["index"])
		if err != nil {
			return err
		}
		out := s.items[index]
		if out == nil {
			out = map[string]any{"index": index, "message": map[string]any{"role": "assistant", "content": nil}}
			s.items[index] = out
		}
		message := out["message"].(map[string]any)
		delta, _ := choice["delta"].(map[string]any)
		if out["finish_reason"] != nil && len(delta) > 0 {
			return errors.New("text stream choice continued after finish")
		}
		for key, value := range delta {
			switch key {
			case "content", "reasoning_content", "reasoning", "refusal":
				if value != nil {
					fragment, ok := value.(string)
					if !ok {
						return errors.New("invalid text stream content")
					}
					appendStreamText(message, key, fragment)
				}
			case "function_call":
				fn, _ := value.(map[string]any)
				dst, _ := message[key].(map[string]any)
				if dst == nil {
					dst = map[string]any{}
					message[key] = dst
				}
				appendStreamFunction(dst, fn)
			case "tool_calls":
				calls, _ := value.([]any)
				if s.tools[index] == nil {
					s.tools[index] = map[int]map[string]any{}
				}
				for _, rawCall := range calls {
					call, ok := rawCall.(map[string]any)
					if !ok {
						return errors.New("invalid streamed tool call")
					}
					ti, err := streamIndex(call["index"])
					if err != nil {
						return err
					}
					dst := s.tools[index][ti]
					if dst == nil {
						dst = map[string]any{}
						s.tools[index][ti] = dst
					}
					for k, v := range call {
						if k == "index" {
							continue
						}
						if k == "function" {
							fn, _ := v.(map[string]any)
							f, _ := dst[k].(map[string]any)
							if f == nil {
								f = map[string]any{}
								dst[k] = f
							}
							appendStreamFunction(f, fn)
						} else if k == "id" {
							appendStreamText(dst, k, agentRawText(v))
						} else {
							dst[k] = v
						}
					}
				}
			case "annotations":
				old, _ := message[key].([]any)
				more, _ := value.([]any)
				message[key] = append(old, more...)
			default:
				message[key] = value
			}
		}
		for key, value := range choice {
			if key != "delta" && key != "index" && value != nil {
				out[key] = value
			}
		}
	}
	return nil
}

func appendStreamFunction(dst, fragment map[string]any) {
	for key, value := range fragment {
		if key == "arguments" || key == "name" {
			appendStreamText(dst, key, agentRawText(value))
		} else {
			dst[key] = value
		}
	}
}

// Builders stay internal until the complete response has passed its terminal event.
func appendStreamText(dst map[string]any, key, fragment string) {
	builder, ok := dst[key].(*strings.Builder)
	if !ok {
		builder = &strings.Builder{}
		builder.WriteString(agentRawText(dst[key]))
		dst[key] = builder
	}
	builder.WriteString(fragment)
}

func materializeStreamText(value any) any {
	switch value := value.(type) {
	case *strings.Builder:
		return value.String()
	case map[string]any:
		for key, item := range value {
			value[key] = materializeStreamText(item)
		}
	case []any:
		for index, item := range value {
			value[index] = materializeStreamText(item)
		}
	}
	return value
}

func (s *textStreamState) acceptResponses(event map[string]any) error {
	kind := agentString(event["type"])
	switch kind {
	case "error", "response.failed", "response.incomplete", "response.cancelled":
		response, _ := event["response"].(map[string]any)
		status := strings.TrimPrefix(kind, "response.")
		return responsesTerminationError(response, status)
	case "response.created", "response.in_progress", "response.completed":
		response, ok := event["response"].(map[string]any)
		if !ok {
			return errors.New("Responses event missing response")
		}
		if response["error"] != nil || response["status"] == "failed" || response["status"] == "incomplete" || response["status"] == "cancelled" {
			status := agentString(response["status"])
			if status != "failed" && status != "incomplete" && status != "cancelled" {
				status = "failed"
			}
			return responsesTerminationError(response, status)
		}
		for key, value := range response {
			if key != "output" {
				s.payload[key] = value
			}
		}
		if kind == "response.completed" {
			if response["status"] != "completed" {
				return errors.New("Responses inference did not complete")
			}
			if rawOutput, exists := response["output"]; exists {
				output, ok := rawOutput.([]any)
				if !ok || (len(output) == 0 && len(s.items) > 0) {
					return errors.New("Responses completion has invalid output")
				}
				s.payload["output"] = output
			}
			s.done = true
		}
	case "response.output_item.added", "response.output_item.done":
		index, err := streamIndex(event["output_index"])
		if err != nil {
			return err
		}
		item, ok := event["item"].(map[string]any)
		if !ok {
			return errors.New("Responses event missing output item")
		}
		s.items[index] = item
	case "response.content_part.added", "response.content_part.done", "response.output_text.delta", "response.output_text.done", "response.refusal.delta", "response.refusal.done", "response.output_text.annotation.added":
		index, err := streamIndex(event["output_index"])
		if err != nil {
			return err
		}
		item := s.items[index]
		if item == nil {
			item = map[string]any{"type": "message", "role": "assistant"}
			s.items[index] = item
		}
		if id, ok := event["item_id"]; ok {
			item["id"] = id
		}
		ci, err := streamIndex(event["content_index"])
		if err != nil {
			return err
		}
		parts, _ := item["content"].([]any)
		// Bound sparse indexes before allocation, independently of event size.
		if ci > len(parts) {
			return errors.New("Responses content index has a gap")
		}
		if ci == len(parts) {
			parts = append(parts, map[string]any{})
		}
		part, _ := parts[ci].(map[string]any)
		if part == nil {
			return errors.New("invalid Responses content part")
		}
		switch kind {
		case "response.content_part.added", "response.content_part.done":
			p, ok := event["part"].(map[string]any)
			if !ok {
				return errors.New("Responses event missing content part")
			}
			parts[ci] = p
		case "response.output_text.delta":
			part["type"] = "output_text"
			appendStreamText(part, "text", agentRawText(event["delta"]))
		case "response.output_text.done":
			part["type"] = "output_text"
			part["text"] = event["text"]
		case "response.refusal.delta":
			part["type"] = "refusal"
			appendStreamText(part, "refusal", agentRawText(event["delta"]))
		case "response.refusal.done":
			part["type"] = "refusal"
			part["refusal"] = event["refusal"]
		case "response.output_text.annotation.added":
			annotations, _ := part["annotations"].([]any)
			part["annotations"] = append(annotations, event["annotation"])
		}
		item["content"] = parts
	case "response.reasoning_summary_part.added", "response.reasoning_summary_part.done", "response.reasoning_summary_text.delta", "response.reasoning_summary_text.done", "response.reasoning_text.delta", "response.reasoning_text.done":
		index, err := streamIndex(event["output_index"])
		if err != nil {
			return err
		}
		item := s.items[index]
		if item == nil {
			item = map[string]any{"type": "reasoning"}
			s.items[index] = item
		}
		if id, ok := event["item_id"]; ok {
			item["id"] = id
		}
		key, indexKey, partType := "summary", "summary_index", "summary_text"
		if strings.HasPrefix(kind, "response.reasoning_text.") {
			key, indexKey, partType = "content", "content_index", "reasoning_text"
		}
		partIndex, err := streamIndex(event[indexKey])
		if err != nil {
			return err
		}
		parts, _ := item[key].([]any)
		if partIndex > len(parts) {
			return errors.New("Responses reasoning index has a gap")
		}
		if partIndex == len(parts) {
			parts = append(parts, map[string]any{"type": partType})
		}
		part, _ := parts[partIndex].(map[string]any)
		if part == nil {
			return errors.New("invalid Responses reasoning part")
		}
		if strings.HasSuffix(kind, ".delta") {
			appendStreamText(part, "text", agentRawText(event["delta"]))
		} else if strings.Contains(kind, "_part.") {
			p, ok := event["part"].(map[string]any)
			if !ok {
				return errors.New("Responses reasoning event missing part")
			}
			parts[partIndex] = p
		} else {
			part["text"] = event["text"]
		}
		item[key] = parts
	case "response.function_call_arguments.delta", "response.function_call_arguments.done":
		index, err := streamIndex(event["output_index"])
		if err != nil {
			return err
		}
		item := s.items[index]
		if item == nil || item["type"] != "function_call" {
			return errors.New("Responses function arguments missing declaration")
		}
		if kind == "response.function_call_arguments.delta" {
			appendStreamText(item, "arguments", agentRawText(event["delta"]))
		} else {
			item["arguments"] = event["arguments"]
		}
	}
	return nil
}

func (s *textStreamState) acceptGemini(event map[string]any) error {
	feedback, _ := event["promptFeedback"].(map[string]any)
	if reason := agentString(feedback["blockReason"]); reason != "" && reason != "BLOCK_REASON_UNSPECIFIED" {
		return &definiteTextFailureError{message: "Gemini inference blocked"}
	}
	for key, value := range event {
		if key != "candidates" {
			s.payload[key] = value
		}
	}
	candidates, _ := event["candidates"].([]any)
	for _, raw := range candidates {
		candidate, ok := raw.(map[string]any)
		if !ok {
			return errors.New("invalid Gemini candidate")
		}
		index, err := streamIndex(candidate["index"])
		if err != nil {
			return err
		}
		out := s.items[index]
		if out == nil {
			out = map[string]any{"index": index}
			s.items[index] = out
		}
		if reason := agentString(candidate["finishReason"]); reason != "" {
			if err := validateGeminiFinish(reason); err != nil {
				return err
			}
		}
		for key, value := range candidate {
			if key != "content" {
				out[key] = value
			}
		}
		if content, ok := candidate["content"].(map[string]any); ok {
			dst, _ := out["content"].(map[string]any)
			if dst == nil {
				dst = map[string]any{}
				out["content"] = dst
			}
			for key, value := range content {
				if key != "parts" {
					dst[key] = value
				}
			}
			parts, _ := dst["parts"].([]any)
			more, _ := content["parts"].([]any)
			for _, rawPart := range more {
				part, ok := rawPart.(map[string]any)
				if !ok {
					return errors.New("invalid Gemini content part")
				}
				// Text fragments with the same thought mode belong to one part.
				// Function calls and signatures remain native, distinct parts.
				if len(parts) > 0 && part["text"] != nil {
					last, _ := parts[len(parts)-1].(map[string]any)
					if last["text"] != nil && last["thought"] == part["thought"] && last["thoughtSignature"] == nil && part["thoughtSignature"] == nil {
						appendStreamText(last, "text", agentRawText(part["text"]))
						continue
					}
				}
				parts = append(parts, part)
			}
			dst["parts"] = parts
		}
	}
	return nil
}

func sortedStreamItems(items map[int]map[string]any) []any {
	indexes := make([]int, 0, len(items))
	for index := range items {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	out := make([]any, 0, len(indexes))
	for _, index := range indexes {
		out = append(out, items[index])
	}
	return out
}

func (s *textStreamState) finish() (map[string]any, error) {
	switch s.protocol {
	case "responses":
		if !s.done {
			return nil, errors.New("Responses stream ended before completion")
		}
		if _, exists := s.payload["output"]; !exists {
			if len(s.items) == 0 {
				return nil, errors.New("Responses completion missing output")
			}
			s.payload["output"] = sortedStreamItems(s.items)
		}
	case "gemini":
		s.payload["candidates"] = sortedStreamItems(s.items)
	default:
		if !s.done {
			return nil, errors.New("text stream ended before completion")
		}
		for index, tools := range s.tools {
			calls := sortedStreamItems(tools)
			s.items[index]["message"].(map[string]any)["tool_calls"] = calls
		}
		s.payload["choices"] = sortedStreamItems(s.items)
		s.payload["object"] = "chat.completion"
	}
	materializeStreamText(s.payload)
	if err := validateTextResponse(s.payload, s.protocol); err != nil {
		return nil, err
	}
	return s.payload, nil
}
