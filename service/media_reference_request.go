package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"strings"
)

// NormalizeMediaReferenceRequest keeps credentials out of persisted task input.
func NormalizeMediaReferenceRequest(ctx context.Context, body []byte, contentType string) ([]byte, string, error) {
	return rewriteMediaReferenceRequest(ctx, body, contentType, NormalizeStorageMediaURL)
}

// PrepareUpstreamMediaRequest issues access at dispatch, not while a task waits.
func PrepareUpstreamMediaRequest(ctx context.Context, body []byte, contentType string) ([]byte, string, error) {
	return rewriteMediaReferenceRequest(ctx, body, contentType, ResolveUpstreamMediaURL)
}

func mediaReferenceField(key string) bool {
	key = strings.ToLower(key)
	if index := strings.IndexByte(key, '['); index >= 0 {
		key = key[:index]
	}
	if strings.HasSuffix(key, "_url") || strings.HasSuffix(key, "_urls") {
		return true
	}
	switch key {
	case "url", "urls", "uri", "fileuri", "file_uri", "dataurl", "image", "images", "image_url", "input_image", "input_reference", "input_video", "input_audio", "video", "videos", "audio", "audios", "media", "reference", "references", "reference_image", "reference_images", "reference_video", "reference_videos", "reference_audio", "reference_audios", "first_frame", "last_frame", "mask":
		return true
	}
	return false
}

func rewriteMediaReferenceRequest(ctx context.Context, body []byte, contentType string, transform func(context.Context, string) (string, error)) ([]byte, string, error) {
	if len(body) == 0 {
		return body, contentType, nil
	}
	if strings.TrimSpace(contentType) == "" {
		contentType = "application/json"
	}
	mediaType, parameters, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, "", errors.New("媒体请求类型无效")
	}
	resolved := make(map[string]string)
	rewriteURL := func(value string) (string, error) {
		if !strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
			return value, nil
		}
		if result, found := resolved[value]; found {
			return result, nil
		}
		result, err := transform(ctx, value)
		if err == nil {
			resolved[value] = result
		}
		return result, err
	}
	var rewriteValue func(*any, bool) (bool, error)
	rewriteValue = func(value *any, media bool) (bool, error) {
		changed := false
		switch current := (*value).(type) {
		case string:
			if !media {
				return false, nil
			}
			result, err := rewriteURL(current)
			if err != nil {
				return false, err
			}
			if result != current {
				*value = result
				return true, nil
			}
		case map[string]any:
			for key, item := range current {
				switch strings.ToLower(key) {
				case "prompt", "text", "instructions", "systemprompt", "negative_prompt", "model", "filename", "storagekey", "api_key", "apikey":
					continue
				}
				updated, err := rewriteValue(&item, media || mediaReferenceField(key))
				if err != nil {
					return false, err
				}
				if updated {
					current[key] = item
					changed = true
				}
			}
		case []any:
			for index, item := range current {
				updated, err := rewriteValue(&item, media)
				if err != nil {
					return false, err
				}
				if updated {
					current[index] = item
					changed = true
				}
			}
		}
		return changed, nil
	}
	rewriteJSON := func(raw []byte, media bool) ([]byte, bool, error) {
		var value any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return nil, false, errors.New("媒体引用内容格式无效")
		}
		if decoder.Decode(new(any)) != io.EOF {
			return nil, false, errors.New("媒体引用内容格式无效")
		}
		changed, err := rewriteValue(&value, media)
		if err != nil || !changed {
			return raw, false, err
		}
		encoded, err := json.Marshal(value)
		return encoded, true, err
	}
	if mediaType == "application/json" || strings.HasSuffix(mediaType, "+json") {
		updated, _, err := rewriteJSON(body, false)
		return updated, contentType, err
	}
	if mediaType != "multipart/form-data" {
		return body, contentType, nil
	}
	boundary := parameters["boundary"]
	if boundary == "" {
		return nil, "", errors.New("媒体表单缺少分隔符")
	}
	// Scan fields first so unmodified requests and file parts aren't recopied.
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	var changes map[int][]byte
	for index := 0; ; index++ {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", errors.New("媒体表单内容无效")
		}
		if part.FileName() != "" || !mediaReferenceField(part.FormName()) {
			continue
		}
		raw, err := io.ReadAll(part)
		if err != nil {
			return nil, "", err
		}
		value := string(raw)
		var result []byte
		changed := false
		if json.Valid(raw) && (bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) || bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{"))) {
			result, changed, err = rewriteJSON(raw, true)
		} else {
			var updated string
			updated, err = rewriteURL(value)
			changed = updated != value
			if changed {
				result = []byte(updated)
			}
		}
		if err != nil {
			return nil, "", err
		}
		if changed {
			if changes == nil {
				changes = make(map[int][]byte)
			}
			changes[index] = result
		}
	}
	if len(changes) == 0 {
		return body, contentType, nil
	}
	var output bytes.Buffer
	output.Grow(len(body))
	writer := multipart.NewWriter(&output)
	if err := writer.SetBoundary(boundary); err != nil {
		return nil, "", err
	}
	reader = multipart.NewReader(bytes.NewReader(body), boundary)
	for index := 0; ; index++ {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", err
		}
		target, err := writer.CreatePart(part.Header)
		if err != nil {
			return nil, "", err
		}
		if updated, found := changes[index]; found {
			_, err = target.Write(updated)
		} else {
			_, err = io.Copy(target, part)
		}
		if err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return output.Bytes(), contentType, nil
}
