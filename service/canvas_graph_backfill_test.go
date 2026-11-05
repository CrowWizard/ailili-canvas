package service

import (
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func graphBackfillSource() repository.CanvasBackfillSource {
	raw := `{"nodes":[{"id":"a","type":"audio","title":"Audio","metadata":{"prompt":"hello","content":"/api/files/audio/content","storageKey":"server:audio"}}],"connections":[]}`
	return repository.CanvasBackfillSource{
		Project: model.CanvasProject{UserID: "owner", ID: "project", UpdatedAt: "updated",
			WorkspaceData: `{"viewport":{"x":1,"y":2,"k":1},"nodeLayouts":{"a":{"position":{"x":22,"y":33},"width":400,"height":200,"fontSize":18}},"nodeRuntime":{"a":{"audioTaskId":"task","status":"loading","progress":9}}}`},
		Flow:     model.Flow{ID: "flow", UserID: "owner", ProjectID: "project", Revision: 1, Data: raw},
		Versions: []model.FlowVersion{{ID: "v1", FlowID: "flow", Revision: 1, Data: raw}},
		Audios: []model.CanvasAudioTask{{ID: "task", UserID: "owner", Source: "canvas", SourceID: "project",
			NodeID: "a", Status: "completed", Progress: 100,
			StorageKey: "server:audio", SubtitleStorageKey: "server:subtitle", DownloadStorageKey: "server:download"}},
		Objects: []model.StorageObject{{ID: "audio", CreatedBy: "owner", MimeType: "audio/mpeg"},
			{ID: "subtitle", CreatedBy: "owner", MimeType: "application/json"},
			{ID: "download", CreatedBy: "owner", MimeType: "audio/pcm"}},
	}
}

func TestCanvasGraphBackfillSplitsLayoutRuntimeAndOutputs(t *testing.T) {
	data, issues := prepareCanvasBackfill(graphBackfillSource())
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	if len(data.Nodes) != 1 || data.Nodes[0].PositionX != 22 || data.Nodes[0].Width != 400 ||
		data.Nodes[0].CurrentAttemptID == "" || strings.Contains(data.Nodes[0].ContentJSON, "storageKey") ||
		strings.Contains(data.Nodes[0].ContentJSON, "status") || !strings.Contains(data.Nodes[0].ContentJSON, "hello") {
		t.Fatalf("invalid migrated content: %+v", data.Nodes)
	}
	if len(data.Attempts) != 1 || len(data.Outputs) != 3 || len(data.Revisions) != 1 ||
		data.Nodes[0].CurrentAttemptID != data.Attempts[0].ID || data.View.ViewportJSON == "" {
		t.Fatalf("missing relational records: %+v", data)
	}
	for _, output := range data.Outputs {
		if output.AttemptID != data.Attempts[0].ID || output.NodeID != "a" {
			t.Fatal(output)
		}
	}
	if data.Revisions[0].Nodes[0].PositionX == 22 {
		t.Fatal("current layout presented as historical layout")
	}
}

func TestCanvasGraphBackfillReportsInvalidAssociations(t *testing.T) {
	cases := []func(*repository.CanvasBackfillSource){
		func(s *repository.CanvasBackfillSource) { s.Audios[0].NodeID = "missing" },
		func(s *repository.CanvasBackfillSource) { s.Objects[0].CreatedBy = "foreign" },
		func(s *repository.CanvasBackfillSource) { s.Audios[0].DownloadStorageKey = "data:audio;base64,abc" },
		func(s *repository.CanvasBackfillSource) { s.Versions = nil },
		func(s *repository.CanvasBackfillSource) {
			s.Videos = []model.VideoTask{{ID: "unlinked", Status: "queued"}}
		},
		func(s *repository.CanvasBackfillSource) {
			s.Flow.Data = `{"nodes":[{"id":"a","type":"audio"},{"id":"a","type":"audio"}],"connections":[]}`
		},
		func(s *repository.CanvasBackfillSource) {
			s.Flow.Data = `{"nodes":[],"connections":[{"id":"e","fromNodeId":"a","toNodeId":"b"}]}`
		},
	}
	for i, mutate := range cases {
		source := graphBackfillSource()
		mutate(&source)
		if _, issues := prepareCanvasBackfill(source); len(issues) == 0 {
			t.Fatalf("case %d silently accepted", i)
		}
	}
}

func TestCanvasGraphBackfillPreservesLaterUserMedia(t *testing.T) {
	source := graphBackfillSource()
	source.Flow.Data = strings.ReplaceAll(source.Flow.Data, "server:audio", "server:user-upload")
	source.Flow.Data = strings.ReplaceAll(source.Flow.Data, "/api/files/audio/content", "/api/files/user-upload/content")
	source.Objects = append(source.Objects, model.StorageObject{ID: "user-upload", CreatedBy: "owner"})
	data, issues := prepareCanvasBackfill(source)
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	if !strings.Contains(data.Nodes[0].ContentJSON, "user-upload") {
		t.Fatal("user media overwritten by historical task")
	}
}
