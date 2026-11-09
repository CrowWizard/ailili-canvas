package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
)

// ReplaceUpstreamModel changes only the wire model, leaving the caller's billing
// and authorization input untouched. Multipart file headers and bytes are retained.
func ReplaceUpstreamModel(body []byte, contentType, upstream string) ([]byte, string, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, "", err
	}
	if mediaType == "application/json" {
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, "", err
		}
		if payload == nil {
			return nil, "", errors.New("模型请求必须为 JSON 对象")
		}
		payload["model"], _ = json.Marshal(upstream)
		encoded, err := json.Marshal(payload)
		return encoded, contentType, err
	}
	if mediaType != "multipart/form-data" {
		return nil, "", errors.New("不支持的模型请求类型")
	}
	if params["boundary"] == "" {
		return nil, "", errors.New("multipart 请求缺少 boundary")
	}
	var output bytes.Buffer
	writer := multipart.NewWriter(&output)
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	found := false
	for {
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
		if part.FormName() == "model" && part.FileName() == "" {
			found = true
			_, err = io.WriteString(target, upstream)
		} else {
			_, err = io.Copy(target, part)
		}
		if err != nil {
			return nil, "", err
		}
		if err := part.Close(); err != nil {
			return nil, "", err
		}
	}
	if !found {
		if err := writer.WriteField("model", upstream); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return output.Bytes(), writer.FormDataContentType(), nil
}
