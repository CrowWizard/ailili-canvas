package service

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/tiktoken-go/tokenizer"
)

const (
	// Bound each BPE merge problem, including continuous letters/base64-like text.
	// Splitting very long text can change tokens at the boundary: this is an estimate.
	billingTokenChunkBytes = 2048
	billingMessageTokens  = 3
	billingToolTokens     = 8
	// Media budgets are deliberately fixed local estimates, not provider usage.
	// No URLs are fetched, and encoded media bytes never enter the text tokenizer.
	billingImageTokens    = 765
	billingLowImageTokens = 85
	billingAudioTokens    = 1024
	billingVideoTokens    = 2048
	billingFileTokens     = 1024
)

// The MIT tokenizer embeds its vocabularies. Count only reads codec state and
// its regexp is goroutine-safe; Decode (which lazily mutates state) is never used.
var billingCl100k = sync.OnceValues(func() (tokenizer.Codec, error) { return tokenizer.Get(tokenizer.Cl100kBase) })
var billingO200k = sync.OnceValues(func() (tokenizer.Codec, error) { return tokenizer.Get(tokenizer.O200kBase) })

func billingTokenCodec(modelName string) (tokenizer.Codec, error) {
	name := strings.ToLower(strings.TrimSpace(modelName))
	name = strings.TrimPrefix(name, "ft:")
	if strings.HasPrefix(name, "gpt-3.5") || strings.HasPrefix(name, "gpt-35") || name == "gpt-4" || strings.HasPrefix(name, "gpt-4-") || strings.HasPrefix(name, "gpt-4:") {
		return billingCl100k()
	}
	// New GPT/reasoning models use o200k. Non-OpenAI models use the same
	// reproducible local approximation; this is not their native tokenizer.
	return billingO200k()
}

type billingTokenCounter struct {
	codec tokenizer.Codec
	total int64
	err   error
}

func newBillingTokenCounter(modelName string) *billingTokenCounter {
	codec, err := billingTokenCodec(modelName)
	return &billingTokenCounter{codec: codec, err: err}
}

func (c *billingTokenCounter) text(value any) {
	if value == nil || c.err != nil {
		return
	}
	text, ok := value.(string)
	if !ok || !utf8.ValidString(text) {
		c.err = errors.New("invalid text for local token estimate")
		return
	}
	for len(text) > 0 && c.err == nil {
		end := min(len(text), billingTokenChunkBytes)
		for end < len(text) && !utf8.RuneStart(text[end]) {
			end--
		}
		var count int
		count, c.err = c.codec.Count(text[:end])
		c.total += int64(count)
		text = text[end:]
	}
}

func (c *billingTokenCounter) structured(value any) {
	if value == nil || c.err != nil {
		return
	}
	if text, ok := value.(string); ok {
		c.text(text)
		return
	}
	raw, err := json.Marshal(value)
	if err != nil {
		c.err = err
		return
	}
	c.text(string(raw))
}

func billingTokenItems(value any) ([]any, bool) {
	switch items := value.(type) {
	case []any:
		return items, true
	case []map[string]any:
		out := make([]any, len(items))
		for i := range items {
			out[i] = items[i]
		}
		return out, true
	case []map[string]string:
		out := make([]any, len(items))
		for i, item := range items {
			m := make(map[string]any, len(item))
			for key, value := range item {
				m[key] = value
			}
			out[i] = m
		}
		return out, true
	}
	return nil, false
}

// EstimateBillingInputTokens estimates a complete native Chat, Responses, or
// Gemini request without a provider account. Message/tool framing and media are
// approximate. The result is for pre-consumption, never reported provider usage.
func EstimateBillingInputTokens(modelName string, body map[string]any) (int64, error) {
	c := newBillingTokenCounter(modelName)
	found := false
	for _, key := range []string{"messages", "contents", "input"} {
		value, exists := body[key]
		if !exists {
			continue
		}
		found = true
		if text, ok := value.(string); ok && key == "input" {
			c.total += billingMessageTokens
			c.text(text)
			continue
		}
		items, ok := billingTokenItems(value)
		if !ok {
			return 0, errors.New("invalid input for local token estimate")
		}
		for _, item := range items {
			c.inputItem(item)
		}
	}
	if value, exists := body["instructions"]; exists {
		found = true
		c.total += billingMessageTokens
		c.text(value)
	}
	for _, key := range []string{"systemInstruction", "system_instruction"} {
		if value, exists := body[key]; exists {
			found = true
			c.inputItem(value)
		}
	}
	if !found {
		return 0, errors.New("missing text input for local token estimate")
	}
	for _, key := range []string{"tools", "functions"} {
		if value, exists := body[key]; exists {
			items, ok := billingTokenItems(value)
			if !ok {
				return 0, errors.New("invalid tools for local token estimate")
			}
			for _, item := range items {
				c.total += billingToolTokens
				c.structured(item)
			}
		}
	}
	// Assistant reply framing, matching ordinary Chat token estimation practice.
	c.total += billingMessageTokens
	if c.err != nil {
		return 0, c.err
	}
	return c.total, nil
}

func (c *billingTokenCounter) inputItem(value any) {
	item, ok := value.(map[string]any)
	if !ok {
		c.err = errors.New("invalid message for local token estimate")
		return
	}
	c.total += billingMessageTokens
	c.text(item["role"])
	switch item["type"] {
	case "function_call":
		c.call(item, false)
		return
	case "function_call_output":
		c.inputResult(item["output"])
		return
	case "item_reference":
		c.text(item["id"])
		return
	}
	c.text(item["name"])
	if item["name"] != nil {
		c.total++
	}
	c.inputParts(item["content"])
	c.inputParts(item["parts"])
	for _, key := range []string{"reasoning_content", "reasoning", "tool_call_id"} {
		c.text(item[key])
	}
	if fn, ok := item["function_call"].(map[string]any); ok {
		c.call(fn, false)
	}
	if calls, ok := billingTokenItems(item["tool_calls"]); ok {
		for _, raw := range calls {
			call, _ := raw.(map[string]any)
			fn, _ := call["function"].(map[string]any)
			c.call(fn, false)
		}
	}
}

func (c *billingTokenCounter) call(fn map[string]any, output bool) {
	if output && (agentString(fn["name"]) == "" || (fn["arguments"] == nil && fn["args"] == nil)) {
		c.err = errors.New("incomplete function output for local token estimate")
		return
	}
	if !output {
		c.total += billingToolTokens
		c.text(fn["name"])
	}
	if args, exists := fn["arguments"]; exists {
		c.structured(args)
	} else {
		c.structured(fn["args"])
	}
}

func (c *billingTokenCounter) inputResult(value any) {
	if _, ok := billingTokenItems(value); ok {
		c.inputParts(value)
		return
	}
	if part, ok := value.(map[string]any); ok {
		if budget := billingMediaTokenBudget(part); budget > 0 {
			c.total += budget
			return
		}
	}
	c.structured(value)
}

func (c *billingTokenCounter) inputParts(value any) {
	if value == nil || c.err != nil {
		return
	}
	if text, ok := value.(string); ok {
		c.text(text)
		return
	}
	if items, ok := billingTokenItems(value); ok {
		for _, item := range items {
			c.inputParts(item)
		}
		return
	}
	part, ok := value.(map[string]any)
	if !ok {
		c.err = errors.New("invalid content for local token estimate")
		return
	}
	if budget := billingMediaTokenBudget(part); budget > 0 {
		c.total += budget
		return
	}
	c.text(part["text"])
	c.text(part["refusal"])
	if fn, ok := part["functionCall"].(map[string]any); ok {
		c.call(fn, false)
	}
	if result, ok := part["functionResponse"].(map[string]any); ok {
		c.total += billingToolTokens
		c.text(result["name"])
		c.inputResult(result["response"])
	}
}

func billingMediaTokenBudget(part map[string]any) int64 {
	switch part["type"] {
	case "image_url", "input_image", "image":
		detail := part["detail"]
		if image, ok := part["image_url"].(map[string]any); ok {
			detail = image["detail"]
		}
		if detail == "low" {
			return billingLowImageTokens
		}
		return billingImageTokens
	case "input_audio", "audio", "audio_url":
		return billingAudioTokens
	case "input_video", "video", "video_url":
		return billingVideoTokens
	case "input_file", "file":
		return billingFileTokens
	}
	for _, key := range []string{"inlineData", "fileData", "inline_data", "file_data"} {
		if data, ok := part[key].(map[string]any); ok {
			mime, _ := data["mimeType"].(string)
			if mime == "" {
				mime, _ = data["mime_type"].(string)
			}
			switch {
			case strings.HasPrefix(mime, "image/"):
				return billingImageTokens
			case strings.HasPrefix(mime, "audio/"):
				return billingAudioTokens
			case strings.HasPrefix(mime, "video/"):
				return billingVideoTokens
			default:
				return billingFileTokens
			}
		}
	}
	return 0
}

// EstimateBillingOutputTokens accepts only reconstructed, successfully completed
// native JSON. SSE/deltas must first pass through text_stream.go so text and tool
// arguments are joined before tokenization. IDs, usage, signatures, annotations,
// encoded media and other transport metadata are not billable text here.
func EstimateBillingOutputTokens(modelName string, payload []byte) (int64, error) {
	if len(payload) > textResponseLimit {
		return 0, errors.New("provider response exceeds limit")
	}
	var response map[string]any
	if json.Unmarshal(payload, &response) != nil || response == nil {
		return 0, errors.New("invalid response for local token estimate")
	}
	protocol := ""
	for key, candidate := range map[string]string{"choices": "chat", "output": "responses", "candidates": "gemini"} {
		if _, exists := response[key]; exists {
			if protocol != "" {
				return 0, errors.New("ambiguous response for local token estimate")
			}
			protocol = candidate
		}
	}
	if protocol == "" {
		return 0, errors.New("missing response structure for local token estimate")
	}
	if err := validateTextResponse(response, protocol); err != nil {
		return 0, err
	}
	c := newBillingTokenCounter(modelName)
	switch protocol {
	case "chat":
		for _, raw := range response["choices"].([]any) {
			choice := raw.(map[string]any)
			switch choice["finish_reason"] {
			case "stop", "tool_calls", "function_call":
			default:
				return 0, errors.New("text output did not finish successfully")
			}
			message := choice["message"].(map[string]any)
			c.outputParts(message["content"])
			for _, key := range []string{"reasoning_content", "reasoning", "refusal"} {
				c.text(message[key])
			}
			if fn, ok := message["function_call"].(map[string]any); ok {
				c.call(fn, true)
			}
			calls, _ := message["tool_calls"].([]any)
			for _, rawCall := range calls {
				fn := rawCall.(map[string]any)["function"].(map[string]any)
				c.call(fn, true)
			}
		}
	case "responses":
		for _, raw := range response["output"].([]any) {
			item := raw.(map[string]any)
			if status := item["status"]; status != nil && status != "completed" {
				return 0, errors.New("Responses output item did not complete")
			}
			switch item["type"] {
			case "function_call":
				c.call(item, true)
			case "message":
				if _, ok := item["content"].([]any); !ok {
					return 0, errors.New("Responses message missing content")
				}
				c.outputParts(item["content"])
			case "reasoning":
				c.outputParts(item["content"])
				c.outputParts(item["summary"])
			default:
				if agentString(item["type"]) == "" {
					return 0, errors.New("Responses output item missing type")
				}
			}
		}
	case "gemini":
		for _, raw := range response["candidates"].([]any) {
			candidate := raw.(map[string]any)
			if candidate["finishReason"] != "STOP" {
				return 0, errors.New("Gemini output did not finish successfully")
			}
			content := candidate["content"].(map[string]any)
			c.outputParts(content["parts"])
		}
	}
	if c.err != nil {
		return 0, c.err
	}
	return c.total, nil
}

func (c *billingTokenCounter) outputParts(value any) {
	if value == nil || c.err != nil {
		return
	}
	if text, ok := value.(string); ok {
		c.text(text)
		return
	}
	if parts, ok := value.([]any); ok {
		// One logical content field, not independently rounded delta fragments.
		var text strings.Builder
		for _, raw := range parts {
			part, ok := raw.(map[string]any)
			if !ok {
				c.err = errors.New("invalid output content for local token estimate")
				return
			}
			if kind := part["type"]; kind != nil {
				switch kind {
				case "text", "output_text", "refusal", "reasoning_text", "summary_text":
				default:
					continue
				}
			}
			for _, key := range []string{"text", "refusal"} {
				if value, exists := part[key]; exists {
					fragment, ok := value.(string)
					if !ok {
						c.err = errors.New("invalid output text for local token estimate")
						return
					}
					text.WriteString(fragment)
				}
			}
			if rawCall, exists := part["functionCall"]; exists {
				fn, ok := rawCall.(map[string]any)
				if !ok {
					c.err = errors.New("invalid function output for local token estimate")
					return
				}
				c.call(fn, true)
			}
		}
		c.text(text.String())
		return
	}
	c.err = errors.New("invalid output content for local token estimate")
}
