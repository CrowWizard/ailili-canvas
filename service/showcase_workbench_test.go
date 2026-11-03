package service

import (
    "encoding/json"
    "testing"

    "github.com/CrowWizard/canvas/model"
)

func TestShowcaseWorkbenchPayload(t *testing.T) {
    for _, kind := range []string{"image", "video"} {
        work := model.ShowcaseWork{ID: "work", Type: kind, Title: "作品"}
        object := model.StorageObject{ID: "copied-file", Width: 320, Height: 180, Bytes: 100}
        raw, err := showcaseWorkbenchPayload(work, "clone", object, "2026-11-03T00:00:00Z")
        if err != nil { t.Fatal(err) }
        var payload map[string]any
        if err := json.Unmarshal(raw, &payload); err != nil { t.Fatal(err) }
        if payload["id"] != "clone" || payload["status"] != "成功" { t.Fatalf("invalid history: %s", raw) }
        var media map[string]any
        if kind == "image" { media = payload["images"].([]any)[0].(map[string]any) } else {
            media = payload["video"].(map[string]any)
        }
        if media["storageKey"] != "server:copied-file" { t.Fatalf("wrong copied media: %s", raw) }
        if payload["task"] != nil { t.Fatal("clone must not resume or submit generation") }
    }
}
