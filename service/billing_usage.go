package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/CrowWizard/canvas/model"
)

var errBillingUsageMissing = errors.New("供应商未报告完整可结算用量，需人工核对")

func billingCounter(m map[string]any, required bool, keys ...string) (int64, error) {
	for _, key := range keys {
		if v, exists := m[key]; exists {
			return billingInteger(v)
		}
	}
	if required {
		return 0, errBillingUsageMissing
	}
	return 0, nil
}

// Presence is deliberately different from a non-null, complete usage object.
// A malformed provider report must never turn into a local estimate.
func billingHasUsage(root map[string]any) bool {
	for _, key := range []string{"usage", "usageMetadata", "billingUsage"} {
		if _, exists := root[key]; exists {
			return true
		}
	}
	if response, ok := root["response"].(map[string]any); ok {
		for _, key := range []string{"usage", "usageMetadata", "billingUsage"} {
			if _, exists := response[key]; exists {
				return true
			}
		}
	}
	return false
}

func billingTextUsage(root map[string]any) (model.BillingUsage, error) {
	var u model.BillingUsage
	if response, ok := root["response"].(map[string]any); ok {
		root = response
	}
	value, exists := root["usage"]
	gemini := false
	if !exists {
		value, exists = root["usageMetadata"]
		gemini = exists
	}
	if !exists {
		return u, errBillingUsageMissing
	}
	m, ok := value.(map[string]any)
	if !ok {
		return u, errors.New("供应商 Token 用量对象无效")
	}
	var err error
	if gemini {
		u.InputTokens, err = billingCounter(m, true, "promptTokenCount")
		if err != nil {
			return u, err
		}
		u.OutputTokens, err = billingCounter(m, true, "candidatesTokenCount")
		if err != nil {
			return u, err
		}
		thoughts, e := billingCounter(m, false, "thoughtsTokenCount")
		if e != nil {
			return u, e
		}
		if thoughts > int64(^uint64(0)>>1)-u.OutputTokens {
			return u, errors.New("Token 用量溢出")
		}
		u.OutputTokens += thoughts
		u.CachedInputTokens, err = billingCounter(m, false, "cachedContentTokenCount")
		if err != nil {
			return u, err
		}
		u.TotalTokens, err = billingCounter(m, false, "totalTokenCount")
		u.TotalTokensReported = m["totalTokenCount"] != nil
	} else {
		u.InputTokens, err = billingCounter(m, true, "prompt_tokens", "input_tokens")
		if err != nil {
			return u, err
		}
		u.OutputTokens, err = billingCounter(m, true, "completion_tokens", "output_tokens")
		if err != nil {
			return u, err
		}
		var details map[string]any
		for _, key := range []string{"prompt_tokens_details", "input_tokens_details"} {
			if v, exists := m[key]; exists {
				var ok bool
				details, ok = v.(map[string]any)
				if !ok {
					return u, errors.New("缓存 Token 明细无效")
				}
				break
			}
		}
		u.CachedInputTokens, err = billingCounter(details, false, "cached_tokens")
		if err != nil {
			return u, err
		}
		for _, key := range []string{"completion_tokens_details", "output_tokens_details"} {
			if v, exists := m[key]; exists {
				outputDetails, ok := v.(map[string]any)
				if !ok {
					return u, errors.New("输出 Token 明细无效")
				}
				reasoning, e := billingCounter(outputDetails, false, "reasoning_tokens")
				if e != nil {
					return u, e
				}
				if reasoning > u.OutputTokens {
					return u, errors.New("推理 Token 超过输出 Token")
				}
				break
			}
		}
		u.TotalTokens, err = billingCounter(m, false, "total_tokens")
		u.TotalTokensReported = m["total_tokens"] != nil
	}
	if err != nil {
		return u, err
	}
	u.Reported = true
	u.OutputTokensReported = true
	return u, validateBillingUsage(u)
}
func billingOutputImageCount(value any, depth int) int {
	if depth > 16 {
		return 0
	}
	switch v := value.(type) {
	case string:
		if strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "data:image/") {
			return 1
		}
	case []any:
		n := 0
		for _, x := range v {
			n += billingOutputImageCount(x, depth+1)
		}
		return n
	case map[string]any:
		if status := strings.ToLower(billingString(v["status"])); status == "failed" || status == "error" {
			return 0
		}
		if strings.Contains(strings.ToLower(billingString(v["type"])), "partial") {
			return 0
		}
		if billingString(v["type"]) == "image_generation_call" && billingString(v["result"]) != "" {
			return 1
		}
		for _, k := range []string{"url", "b64_json", "image_url", "imageUrl", "download_url", "downloadUrl", "image_data", "base64", "bytesBase64Encoded", "imageBytes"} {
			if s, ok := v[k].(string); ok && strings.TrimSpace(s) != "" {
				return 1
			}
		}
		if x, ok := v["image_url"].(map[string]any); ok {
			if s, ok := x["url"].(string); ok && s != "" {
				return 1
			}
		}
		if inline, ok := billingFirst(v, "inlineData", "inline_data").(map[string]any); ok {
			mime := billingString(billingFirst(inline, "mimeType", "mime_type"))
			if strings.HasPrefix(strings.ToLower(mime), "image/") && billingString(inline["data"]) != "" {
				return 1
			}
		}
		// Only provider OUTPUT containers are visited. Never traverse request/reference images.
		n := 0
		for _, k := range []string{"data", "result", "response", "output", "images", "urls", "generatedImages", "predictions", "candidates", "content", "parts", "choices", "message", "image"} {
			n += billingOutputImageCount(v[k], depth+1)
		}
		return n
	}
	return 0
}
func billingVideoObject(root map[string]any) map[string]any {
	// Unwrap known provider task/result containers without following input/reference content.
	result := make(map[string]any, len(root))
	for k, v := range root {
		result[k] = v
	}
	current := root
	for range 8 {
		var child map[string]any
		for _, k := range []string{"data", "result", "response", "task", "video", "videoGenerateResponse"} {
			if m, ok := current[k].(map[string]any); ok {
				child = m
				break
			}
			if list, ok := current[k].([]any); ok && len(list) == 1 {
				child, _ = list[0].(map[string]any)
				if child != nil {
					break
				}
			}
		}
		if child == nil {
			break
		}
		for k, v := range child {
			result[k] = v
		}
		current = child
	}
	return result
}
func billingHasFinalVideoOutput(value any, depth int) bool {
	if depth > 12 {
		return false
	}
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if billingHasFinalVideoOutput(item, depth+1) {
				return true
			}
		}
	case map[string]any:
		for _, key := range []string{"video_url", "output_url", "download_url"} {
			if s, ok := v[key].(string); ok && strings.TrimSpace(s) != "" {
				return true
			}
		}
		if video, ok := v["video"].(map[string]any); ok {
			for _, key := range []string{"uri", "url"} {
				if s, ok := video[key].(string); ok && strings.TrimSpace(s) != "" {
					return true
				}
			}
		}
		for _, key := range []string{"data", "result", "response", "output", "generatedVideos", "generatedSamples", "videoGenerateResponse", "generateVideoResponse"} {
			if billingHasFinalVideoOutput(v[key], depth+1) {
				return true
			}
		}
	}
	return false
}
func billingVideoUsage(root map[string]any) (model.BillingUsage, error) {
	u := model.BillingUsage{}
	m := billingVideoObject(root)
	status := strings.ToLower(billingString(billingFirst(m, "status", "state")))
	complete := false
	switch status {
	case "completed", "succeeded", "success", "successful", "done", "finished":
		complete = true
	}
	if status == "" && billingHasFinalVideoOutput(root, 0) {
		complete = true
	}
	if done, ok := root["done"].(bool); ok {
		complete = done
	}
	if !complete {
		return u, errBillingUsageMissing
	}
	if errValue, ok := m["error"]; ok && errValue != nil {
		if e, ok := errValue.(map[string]any); !ok || billingString(e["message"]) != "" {
			return u, errors.New("供应商报告视频失败")
		}
	}
	var err error
	if duration := billingFirst(m, "duration", "seconds", "durationSeconds", "duration_seconds"); duration != nil {
		u.DurationMillis, err = billingMillis(duration)
		if err != nil {
			return u, err
		}
	}
	if millis := billingFirst(m, "durationMillis", "duration_ms"); millis != nil {
		u.DurationMillis, err = billingInteger(millis)
		if err != nil {
			return u, err
		}
	}
	if size := billingFirst(m, "size", "resolution"); size != nil {
		s, ok := size.(string)
		if !ok {
			return u, errors.New("供应商视频尺寸无效")
		}
		u.Size = billingVideoSize(s)
	}
	if audio := billingFirst(m, "generate_audio", "generateAudio", "has_audio", "audio"); audio != nil {
		u.Audio, err = billingAudio(audio)
		if err != nil {
			return u, err
		}
	}
	if v, exists := m["usage"]; exists {
		if _, ok := v.(map[string]any); !ok {
			return u, errors.New("供应商视频 Token 用量无效")
		}
	}
	if usage, ok := m["usage"].(map[string]any); ok {
		u.OutputTokensReported = billingFirst(usage, "completion_tokens", "output_tokens") != nil
		u.TotalTokensReported = usage["total_tokens"] != nil
		u.OutputTokens, err = billingCounter(usage, false, "completion_tokens", "output_tokens")
		if err != nil {
			return u, err
		}
		u.TotalTokens, err = billingCounter(usage, false, "total_tokens")
		if err != nil {
			return u, err
		}
		u.InputTokens, err = billingCounter(usage, false, "prompt_tokens", "input_tokens")
		if err != nil {
			return u, err
		}
	}
	u.Reported = true
	return u, validateBillingUsage(u)
}
func ParseBillingUsage(kind model.AIModelType, payload []byte, contentType string) (model.BillingUsage, error) {
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") || bytes.HasPrefix(bytes.TrimSpace(payload), []byte("data:")) || bytes.HasPrefix(bytes.TrimSpace(payload), []byte("event:")) {
		c := NewBillingUsageCapture(kind)
		_, _ = c.Write(payload)
		return c.Usage()
	}
	if kind == model.AIModelTypeAudio && strings.HasPrefix(strings.ToLower(contentType), "audio/") && len(payload) > 0 {
		return model.BillingUsage{Reported: true}, nil
	}
	root, err := billingJSONObject(payload)
	if err != nil {
		return model.BillingUsage{}, err
	}
	if canonical, exists := root["billingUsage"]; exists {
		encoded, e := json.Marshal(canonical)
		if e != nil {
			return model.BillingUsage{}, e
		}
		var u model.BillingUsage
		if e = json.Unmarshal(encoded, &u); e != nil {
			return u, e
		}
		if u.Estimated || u.Requested {
			return model.BillingUsage{}, errors.New("供应商不能声明本地估算或请求参数计量")
		}
		return u, validateBillingUsage(u)
	}
	switch kind {
	case model.AIModelTypeText:
		return billingTextUsage(root)
	case model.AIModelTypeImage:
		n := billingOutputImageCount(root, 0)
		if n == 0 {
			return model.BillingUsage{}, errBillingUsageMissing
		}
		return model.BillingUsage{Reported: true, Images: n, Size: billingString(billingFirst(root, "size", "resolution")), Quality: billingString(root["quality"])}, nil
	case model.AIModelTypeVideo:
		return billingVideoUsage(root)
	case model.AIModelTypeAudio:
		// JSON audio is only billable after a provider actually returns audio bytes/URL.
		if billingHasAudio(root, 0) {
			return model.BillingUsage{Reported: true}, nil
		}
	}
	return model.BillingUsage{}, errBillingUsageMissing
}
func billingHasAudio(v any, depth int) bool {
	if depth > 12 {
		return false
	}
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if billingHasAudio(item, depth+1) {
				return true
			}
		}
	case map[string]any:
		if inline, ok := billingFirst(x, "inlineData", "inline_data").(map[string]any); ok && strings.HasPrefix(strings.ToLower(billingString(billingFirst(inline, "mimeType", "mime_type"))), "audio/") && billingString(inline["data"]) != "" {
			return true
		}
		if audio, ok := x["audio"].(map[string]any); ok && (billingString(audio["data"]) != "" || billingString(audio["url"]) != "") {
			return true
		}
		for _, k := range []string{"choices", "message", "candidates", "content", "parts", "data", "response", "result"} {
			if billingHasAudio(x[k], depth+1) {
				return true
			}
		}
	}
	return false
}

// BillingUsageCapture retains bounded framing scratch and the latest usage.
// Until a usage field appears, text-only responses also retain a bounded decoded
// accumulator for local fallback; no complete SSE wire or unbounded media is kept.
type BillingUsageCapture struct {
	kind           model.AIModelType
	line           []byte
	event          []byte
	native         []byte
	mode           byte
	droppingLine   bool
	droppingEvent  bool
	nativeOverflow bool
	usage          model.BillingUsage
	err            error
	hasUsage       bool
	text           *textStreamState
	textBytes      int
	textErr        error
	sourceOutput   bool
	sourceDone     bool
	sourceInvalid  bool
}

const billingUsageCaptureLimit = 256 << 10

func NewBillingUsageCapture(kind model.AIModelType) *BillingUsageCapture {
	return &BillingUsageCapture{kind: kind}
}
func (c *BillingUsageCapture) consumeEvent() {
	if c.droppingEvent {
		c.sourceInvalid = true
		c.err = errors.New("供应商流式记录过大，缺少可核实最终用量")
		c.textErr = c.err
		c.text = nil
	} else if event := bytes.TrimSpace(c.event); len(event) > 0 {
		if bytes.Equal(event, []byte("[DONE]")) {
			c.captureCompletion(event, nil)
			c.captureText(event, nil)
		} else {
			u, err := ParseBillingUsage(c.kind, event, "application/json")
			root, _ := billingJSONObject(event)
			c.captureCompletion(event, root)
			hasUsage := billingHasUsage(root)
			if hasUsage {
				c.hasUsage = true
				c.text = nil
			}
			c.captureText(event, root)
			if root["error"] != nil || billingString(root["type"]) == "response.failed" || billingString(root["type"]) == "error" {
				err = errors.New("供应商流式返回失败，需核对实际用量")
			}
			if err == nil {
				if c.kind == model.AIModelTypeImage {
					u.Images += c.usage.Images
				}
				c.usage = u
				c.err = nil
			} else if hasUsage || !errors.Is(err, errBillingUsageMissing) {
				c.err = fmt.Errorf("供应商用量记录无效: %w", err)
			}
		}
	}
	c.event = c.event[:0]
	c.droppingEvent = false
}

func (c *BillingUsageCapture) captureText(event []byte, root map[string]any) {
	if c.kind != model.AIModelTypeText || c.hasUsage || c.textErr != nil {
		return
	}
	c.textBytes += len(event)
	if c.textBytes > billingUsageCaptureLimit {
		c.textErr = errors.New("供应商文本输出超过本地用量估算上限")
		c.text = nil
		return
	}
	if c.text == nil {
		protocol := "chat"
		if strings.HasPrefix(billingString(root["type"]), "response.") {
			protocol = "responses"
		} else if _, ok := root["candidates"]; ok {
			protocol = "gemini"
		}
		c.text = newTextStreamState(protocol)
	}
	if err := c.text.accept(event); err != nil {
		c.textErr = err
		c.text = nil
	}
}

// textResponse is used only after Usage has established that no usage field was
// present. finish reuses the normal decoder's terminal and completeness checks.
func (c *BillingUsageCapture) textResponse() ([]byte, error) {
	if c.kind != model.AIModelTypeText || c.hasUsage {
		return nil, errBillingUsageMissing
	}
	if c.mode == 'j' {
		if c.nativeOverflow {
			return nil, errors.New("供应商文本输出超过本地用量估算上限")
		}
		return c.native, nil
	}
	if c.textErr != nil {
		return nil, c.textErr
	}
	if c.text == nil {
		return nil, errBillingUsageMissing
	}
	root, err := c.text.finish()
	if err != nil {
		return nil, err
	}
	return json.Marshal(root)
}
func (c *BillingUsageCapture) consumeLine() {
	line := bytes.TrimSuffix(c.line, []byte("\r"))
	if c.droppingLine {
		c.droppingEvent = true
	} else if len(line) == 0 {
		c.consumeEvent()
	} else if bytes.HasPrefix(line, []byte("data:")) {
		data := bytes.TrimPrefix(line, []byte("data:"))
		data = bytes.TrimPrefix(data, []byte(" "))
		if len(c.event)+len(data)+1 > billingUsageCaptureLimit {
			c.droppingEvent = true
			c.event = c.event[:0]
		} else if !c.droppingEvent {
			if len(c.event) > 0 {
				c.event = append(c.event, '\n')
			}
			c.event = append(c.event, data...)
		}
	}
	c.line = c.line[:0]
	c.droppingLine = false
}
func (c *BillingUsageCapture) Write(p []byte) (int, error) {
	for _, b := range p {
		if c.mode == 0 {
			if b == ' ' || b == '\r' || b == '\n' || b == '\t' {
				continue
			}
			if b == '{' {
				c.mode = 'j'
			} else {
				c.mode = 's'
			}
		}
		if c.mode == 'j' {
			if len(c.native) < billingUsageCaptureLimit {
				c.native = append(c.native, b)
			} else {
				c.nativeOverflow = true
			}
			continue
		}
		if b == '\n' {
			c.consumeLine()
		} else if !c.droppingLine {
			if len(c.line) < billingUsageCaptureLimit {
				c.line = append(c.line, b)
			} else {
				c.line = c.line[:0]
				c.droppingLine = true
			}
		}
	}
	return len(p), nil
}
func (c *BillingUsageCapture) Usage() (model.BillingUsage, error) {
	if c.mode == 'j' {
		if c.nativeOverflow {
			return model.BillingUsage{}, errors.New("供应商原生用量记录过大，需人工核对")
		}
		root, _ := billingJSONObject(c.native)
		c.hasUsage = billingHasUsage(root)
		return ParseBillingUsage(c.kind, c.native, "application/json")
	}
	if len(c.line) > 0 || c.droppingLine {
		c.consumeLine()
	}
	if len(c.event) > 0 || c.droppingEvent {
		c.consumeEvent()
	}
	if c.err != nil {
		return model.BillingUsage{}, c.err
	}
	if !c.usage.Reported {
		return c.usage, errBillingUsageMissing
	}
	return c.usage, validateBillingUsage(c.usage)
}
