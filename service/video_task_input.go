package service

import (
	"bytes"
	"encoding/json"
	"mime"
	"mime/multipart"
)

func collectVideoTaskInputIDs(body []byte, contentType string) []string {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" {
		return collectServerStorageObjectIDs(body)
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	form, err := reader.ReadForm(80 << 20)
	if err != nil {
		return nil
	}
	defer form.RemoveAll()
	raw, _ := json.Marshal(form.Value)
	return collectServerStorageObjectIDs(raw)
}
