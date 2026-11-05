package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"mime/multipart"
	"strings"
)

// SummarizeAIMediaRequest preserves form fields and file metadata, never file bytes.
func SummarizeAIMediaRequest(body []byte, contentType string) string {
	if strings.HasPrefix(contentType, "multipart/form-data") {
		_, params, err := mime.ParseMediaType(contentType)
		if err != nil {
			return "[invalid multipart/form-data]"
		}
		form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(32 << 20)
		if err != nil {
			return "[invalid multipart/form-data]"
		}
		defer form.RemoveAll()
		files := []map[string]any{}
		for field, headers := range form.File {
			for _, header := range headers {
				files = append(files, map[string]any{"field": field, "filename": header.Filename, "size": header.Size, "contentType": header.Header.Get("Content-Type")})
			}
		}
		var summary any = map[string]any{"fields": form.Value, "files": files}
		// Convert typed form values to the same JSON structure used by normal requests.
		raw, _ := json.Marshal(summary)
		_ = json.Unmarshal(raw, &summary)
		redactAIMediaLogStrings(&summary)
		encoded, _ := json.Marshal(summary)
		return RedactMediaAccessSecrets(string(encoded))
	}
	if strings.HasPrefix(contentType, "audio/") || strings.HasPrefix(contentType, "image/") || strings.HasPrefix(contentType, "video/") {
		return fmt.Sprintf("[binary media contentType=%s bytes=%d]", contentType, len(body))
	}
	var payload any
	if json.Unmarshal(body, &payload) == nil {
		redactAIMediaLogStrings(&payload)
		encoded, _ := json.MarshalIndent(payload, "", "  ")
		return RedactMediaAccessSecrets(string(encoded))
	}
	return RedactMediaAccessSecrets(redactLargePlainLogText(string(body)))
}

func redactAIMediaLogStrings(value *any) {
	switch typed := (*value).(type) {
	case map[string]any:
		for key, item := range typed {
			if text, ok := item.(string); ok && (key == "audio_data" || key == "image_data" || key == "audio") {
				typed[key] = fmt.Sprintf("[redacted media len=%d]", len(text))
				continue
			}
			if text, ok := item.(string); ok && (strings.HasPrefix(text, "data:image/") || strings.HasPrefix(text, "data:video/") || strings.HasPrefix(text, "data:audio/") || len(text) > 2048 && MediaLooksLikeBase64(text)) {
				typed[key] = fmt.Sprintf("[redacted media/string len=%d]", len(text))
				continue
			}
			redactAIMediaLogStrings(&item)
			typed[key] = item
		}
	case []any:
		for index, item := range typed {
			redactAIMediaLogStrings(&item)
			typed[index] = item
		}
	}
}

// Keep provider diagnostics useful without logging credentials or audio bytes.
func mediaErrorLogSummary(value, contentType, key string) string {
	value = SummarizeAIMediaRequest([]byte(redactMediaError(value, key)), contentType)
	runes := []rune(value)
	if len(runes) > 4096 {
		return string(runes[:4096]) + " [truncated]"
	}
	return value
}
