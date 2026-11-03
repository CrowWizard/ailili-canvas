package service

import (
    "encoding/json"
    "strings"
    "testing"

    "github.com/CrowWizard/canvas/model"
)

func TestShowcasePaidPreviewHidesPromptsWithoutChangingSnapshot(t *testing.T) {
    snapshot := `{"nodes":[{"type":"text","metadata":{"content":"secret-text"}},{"type":"image","metadata":{"content":"/api/files/image/content","prompt":"secret-prompt","negativePrompt":"secret-negative","composerContent":"secret-composer","sequencePrompt":"secret-shot","panoramaFinalPrompt":"secret-panorama","audioInstructions":"secret-voice","nested":[{"imagePromptCompiled":"secret-compiled"}]}},{"type":"config","metadata":{"content":"secret-config"}}]}`
    for _, price := range []int{0, 10} {
        work := model.ShowcaseWork{ID: "work", Price: price, SnapshotJSON: snapshot}
        detail, err := showcaseDetail(work)
        if err != nil { t.Fatal(err) }
        raw, err := json.Marshal(detail)
        if err != nil { t.Fatal(err) }
        for _, secret := range []string{"secret-text", "secret-prompt", "secret-negative", "secret-composer",
            "secret-shot", "secret-panorama", "secret-voice", "secret-compiled", "secret-config"} {
            if strings.Contains(string(raw), secret) != (price == 0) {
                t.Fatalf("price %d: incorrect visibility for %s", price, secret)
            }
        }
        if !strings.Contains(string(raw), "/api/showcase/work/files/image/content") {
            t.Fatal("preview lost output media")
        }
        if work.SnapshotJSON != snapshot { t.Fatal("private clone snapshot changed") }
    }
}
