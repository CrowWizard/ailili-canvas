package service

import (
	"encoding/json"
	"testing"
)

func TestRecoverVideoInputIgnoresClientModel(t *testing.T) {
	var input RecoverVideoInput
	if err := json.Unmarshal([]byte(`{"taskId":"task","model":"client-selected"}`), &input); err != nil {
		t.Fatal(err)
	}
	if input.TaskID != "task" || input.Model != "" {
		t.Fatalf("客户端不应指定补回模型：%+v", input)
	}
}

func TestRecoverVideoWithoutTaskStopsBeforeStorageOrUpstream(t *testing.T) {
	for _, input := range []RecoverVideoInput{{}, {URL: "https://example.invalid/video.mp4"}, {StorageKey: "server:unverified"}} {
		result, err := RecoverVideoMedia("owner", input)
		if err != ErrVideoTaskNotFound || result.StorageKey != "" {
			t.Fatalf("unexpected recovery: %+v %v", result, err)
		}
	}
}
