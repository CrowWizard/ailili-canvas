package service

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSeedanceTunVideoBody(t *testing.T) {
	body := `{"model":"m","content":[{"type":"text","text":"hi"},{"type":"image_url","role":"reference_image","image_url":{"url":"a"}},{"type":"video_url","role":"reference_video","video_url":{"url":"v"}}],"duration":5,"resolution":"480p","ratio":"16:9","generate_audio":false,"omni_reference_task_type":"reference","watermark":false,"return_last_frame":true}`
	got, _, err := SeedanceTunVideoBody([]byte(body), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(got, &fields); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"model": "m", "prompt": "hi", "seconds": float64(5), "resolution": "480p",
		"aspect_ratio": "16:9", "images": []any{"a"}, "videos": []any{"v"}}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("got %v want %v", fields, want)
	}
	flat := `{"model":"m","prompt":"hi","images":["a"],"videos":["v"],"seconds":5,"resolution":"480p","aspect_ratio":"16:9","generate_audio":false,"extra":"ignored"}`
	out, _, err := SeedanceTunVideoBody([]byte(flat), "application/json")
	if err != nil || json.Unmarshal(out, &fields) != nil || !reflect.DeepEqual(fields, want) {
		t.Fatalf("flat body mismatch: %s %v", out, err)
	}
	bad := `{"content":[{"type":"audio_url","role":"unknown","audio_url":{"url":"a"}}]}`
	if _, _, err := SeedanceTunVideoBody([]byte(bad), "application/json"); err == nil {
		t.Fatal("unknown role accepted")
	}
}

func TestSeedanceTunOptionalReferences(t *testing.T) {
	for _, body := range []string{
		`{"model":"m","prompt":"hi","videos":["https://example.test/reference.mp4"]}`,
		`{"model":"m","prompt":"hi","images":["https://example.test/reference.jpg"]}`,
		`{"model":"m","prompt":"hi"}`,
	} {
		out, _, err := SeedanceTunVideoBody([]byte(body), "application/json")
		var got, want map[string]any
		if err != nil || json.Unmarshal(out, &got) != nil || json.Unmarshal([]byte(body), &want) != nil {
			t.Fatalf("optional references: %s err=%v", out, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("optional fields changed: got=%v want=%v", got, want)
		}
	}
}
