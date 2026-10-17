package service

import (
    "bytes"
    "context"
    "encoding/json"
    "io"
    "mime/multipart"
    "testing"
)

func TestMediaReferenceRewritePreservesPromptAndLargeInteger(t *testing.T) {
    reference := "/api/files/reference/content?ticket=old"
    body := []byte(`{"model":"text-model","seed":9007199254740993,"prompt":"/api/files/reference/content?ticket=old","messages":[{"content":[{"type":"text","text":"/api/files/reference/content?ticket=old"},{"type":"image_url","image_url":{"url":"/api/files/reference/content?ticket=old"}}]}]}`)
    updated, _, err := rewriteMediaReferenceRequest(context.Background(), body, "application/json", func(_ context.Context, _ string) (string, error) { return "/media/files/reference/content?ticket=fresh", nil })
    if err != nil { t.Fatal(err) }
    var result struct {
        Seed json.Number `json:"seed"`
        Prompt string `json:"prompt"`
        Messages []struct {Content []struct {Text string `json:"text"`; ImageURL struct {URL string `json:"url"`} `json:"image_url"`} `json:"content"`} `json:"messages"`
    }
    decoder := json.NewDecoder(bytes.NewReader(updated)); decoder.UseNumber()
    if err := decoder.Decode(&result); err != nil { t.Fatal(err) }
    if result.Seed.String() != "9007199254740993" { t.Fatalf("seed lost precision: %s", result.Seed) }
    if result.Prompt != reference || result.Messages[0].Content[0].Text != reference { t.Fatalf("literal prompt text was modified: %s", updated) }
    if result.Messages[0].Content[1].ImageURL.URL != "/media/files/reference/content?ticket=fresh" { t.Fatalf("multimodal image reference was not refreshed: %s", updated) }
}

func TestMediaReferenceMultipartPreservesFileAndRepeatedOrder(t *testing.T) {
    var source bytes.Buffer
    writer := multipart.NewWriter(&source)
    if err := writer.SetBoundary("media-reference-test"); err != nil { t.Fatal(err) }
    if err := writer.WriteField("prompt", "/api/files/reference/content"); err != nil { t.Fatal(err) }
    for _, value := range []string{"/api/files/first/content", "/api/files/last/content"} {
        if err := writer.WriteField("input_reference[]", value); err != nil { t.Fatal(err) }
    }
    file, err := writer.CreateFormFile("image", "reference.bin"); if err != nil { t.Fatal(err) }
    payload := append([]byte{0, 255, 1, 2}, []byte("/api/files/reference/content")...)
    if _, err := file.Write(payload); err != nil { t.Fatal(err) }
    if err := writer.Close(); err != nil { t.Fatal(err) }
    updated, contentType, err := rewriteMediaReferenceRequest(context.Background(), source.Bytes(), writer.FormDataContentType(), func(_ context.Context, value string) (string, error) { return value + "?ticket=fresh", nil })
    if err != nil { t.Fatal(err) }
    reader := multipart.NewReader(bytes.NewReader(updated), writer.Boundary())
    var references []string
    for {
        part, err := reader.NextPart(); if err == io.EOF { break }; if err != nil { t.Fatal(err) }
        data, err := io.ReadAll(part); if err != nil { t.Fatal(err) }
        switch part.FormName() {
        case "prompt":
            if string(data) != "/api/files/reference/content" { t.Fatalf("prompt changed: %q", data) }
        case "input_reference[]": references = append(references, string(data))
        case "image":
            if !bytes.Equal(data, payload) || part.FileName() != "reference.bin" { t.Fatalf("uploaded file corrupted: %q", data) }
        }
    }
    if len(references) != 2 || references[0] != "/api/files/first/content?ticket=fresh" || references[1] != "/api/files/last/content?ticket=fresh" { t.Fatalf("reference ordering changed: %v (%s)", references, contentType) }
}
