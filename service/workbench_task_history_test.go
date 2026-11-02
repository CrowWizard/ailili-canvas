package service

import (
    "testing"

    "github.com/CrowWizard/canvas/model"
)

func TestWorkbenchImageHistoryRetainsAllOutputsAndDraft(t *testing.T) {
    payload := map[string]any{"id": "log", "prompt": "draft", "references": []string{"ref"}}
    task := model.CanvasImageTask{ID: "task", Status: "completed", ImageURL: "/one",
        ImageURLs: []string{"/one", "/two"}, StorageKey: "server:one", Width: 640, Height: 480}
    patchWorkbenchImageTask(payload, task)
    images := payload["images"].([]map[string]any)
    if len(images) != 2 || payload["status"] != "成功" || payload["prompt"] != "draft" {
        t.Fatalf("lost outputs or draft: %#v", payload)
    }
    if images[0]["storageKey"] != "server:one" || images[1]["storageKey"] != nil {
        t.Fatal("first-image metadata was applied to another output")
    }
}

func TestWorkbenchVideoHistoryPreservesMeasuredMetadata(t *testing.T) {
    payload := map[string]any{"video": map[string]any{"width": 1920, "height": 1080, "bytes": 9000}}
    patchWorkbenchVideoTask(payload, model.VideoTask{ID: "task", Status: "completed", VideoURL: "/video"})
    video := payload["video"].(map[string]any)
    if video["width"] != 1920 || video["height"] != 1080 || video["bytes"] != 9000 {
        t.Fatalf("measured metadata overwritten: %#v", video)
    }
}

func TestWorkbenchFailureAndDuration(t *testing.T) {
    payload := map[string]any{}
    patchWorkbenchImageTask(payload, model.CanvasImageTask{Status: "failed", Error: "failed", ErrorDetail: "detail"})
    if payload["status"] != "失败" || payload["failCount"] != 1 {
        t.Fatalf("missing failure: %#v", payload)
    }
    if got := workbenchTaskDuration("2026-01-01T00:00:00Z", "2026-01-01T00:00:03Z"); got != 3000 {
        t.Fatalf("duration = %d", got)
    }
}

func TestWorkbenchImageHistoryDoesNotRegressFinishedPayload(t *testing.T) {
    payload := map[string]any{"status": "成功", "images": []string{"output"}}
    patchWorkbenchImageTask(payload, model.CanvasImageTask{Status: "processing"})
    if payload["status"] != "成功" {
        t.Fatal("late processing snapshot regressed completed history")
    }
}
