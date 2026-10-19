package repository

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasDeletedProjectCannotBeSavedAgain(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.Flow{}, &model.FlowVersion{}); err != nil {
		t.Fatal(err)
	}
	project := model.CanvasProject{UserID: "account-1", ID: "project-1", Title: "原画布", WorkspaceData: `{"assistantDraft":{"prompt":"原Prompt"}}`, CreatedAt: "2026-10-19T00:00:00Z", UpdatedAt: "2026-10-19T00:00:00Z"}
	flow := model.Flow{ID: "flow-1", UserID: project.UserID, ProjectID: project.ID, Data: `{"nodes":[],"connections":[]}`}
	_, savedFlow, err := saveCanvasProjectBundle(db, project, flow, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := softDeleteUserCanvasProjects(db, project.UserID, []string{project.ID}, "2000-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []int{0, savedFlow.Revision} {
		if _, _, err := saveCanvasProjectBundle(db, project, flow, expected, nil); !errors.Is(err, ErrCanvasProjectDeleted) {
			t.Fatalf("deleted project recreated with revision %d: %v", expected, err)
		}
	}
	var tombstone model.CanvasProject
	if err := db.First(&tombstone, "user_id = ? AND id = ?", project.UserID, project.ID).Error; err != nil || tombstone.DeletedAt == "" || tombstone.WorkspaceData != "" {
		t.Fatalf("canvas tombstone lost: %+v, %v", tombstone, err)
	}
	var count int64
	if err := db.Model(&model.Flow{}).Where("user_id = ? AND project_id = ?", project.UserID, project.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("deleted project flow recreated: %d, %v", count, err)
	}
}

func TestCanvasConcurrentDeleteAndSaveLeavesNoLiveFlow(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.Flow{}, &model.FlowVersion{}); err != nil {
		t.Fatal(err)
	}
	project := model.CanvasProject{UserID: "account-1", ID: "project-1", Title: "画布", WorkspaceData: `{}`, CreatedAt: "2026-10-19T00:00:00Z", UpdatedAt: "2026-10-19T00:00:00Z"}
	flow := model.Flow{ID: "flow-1", UserID: project.UserID, ProjectID: project.ID, Data: `{"nodes":[],"connections":[]}`}
	_, savedFlow, err := saveCanvasProjectBundle(db, project, flow, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	flow.Data = `{"nodes":[{"id":"new-node"}],"connections":[]}`
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, _, err := saveCanvasProjectBundle(db, project, flow, savedFlow.Revision, nil)
		if err != nil && !errors.Is(err, ErrCanvasProjectDeleted) {
			t.Errorf("concurrent save: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		if err := softDeleteUserCanvasProjects(db, project.UserID, []string{project.ID}, "2026-10-19T01:00:00Z"); err != nil {
			t.Errorf("concurrent delete: %v", err)
		}
	}()
	close(start)
	wg.Wait()
	var count int64
	if err := db.Model(&model.Flow{}).Where("user_id = ? AND project_id = ?", project.UserID, project.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("delete/save race left live flow: %d, %v", count, err)
	}
}

func TestCanvasContentSavePreservesWorkspaceAndMetadata(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.Flow{}, &model.FlowVersion{}); err != nil { t.Fatal(err) }
	project := model.CanvasProject{UserID: "account-1", ID: "project-1", Title: "画布", MetadataData: `{}`, MetadataRevision: 1, WorkspaceRevision: 1, WorkspaceData: `{"nodeLayouts":{"n1":{"position":{"x":1,"y":2},"width":320,"height":240}},"assistantDraft":{"prompt":"original"}}`, CreatedAt: "2026-10-19T00:00:00Z", UpdatedAt: "2026-10-19T00:00:00Z"}
	flow := model.Flow{ID: "flow-1", UserID: project.UserID, ProjectID: project.ID, Name: project.Title, Data: `{"nodes":[{"id":"n1","title":"old"}],"connections":[],"config":{"agentConfig":{"model":"kept"}}}`}
	_, first, err := saveCanvasProjectBundle(db, project, flow, 0, nil)
	if err != nil { t.Fatal(err) }
	latest, latestFlow, err := updateCanvasProjectState(db, project.UserID, project.ID, func(p *model.CanvasProject, f *model.Flow) error {
		p.Title = "renamed"; f.Name = p.Title; p.MetadataRevision++
		p.WorkspaceData = `{"nodeLayouts":{"n1":{"position":{"x":99,"y":88},"width":480,"height":240}},"nodeRuntime":{"n1":{"status":"loading"}},"assistantDraft":{"prompt":"latest"}}`
		p.WorkspaceRevision++
		return nil
	})
	if err != nil || latestFlow.Revision != first.Revision { t.Fatalf("state write changed content: %+v %v", latestFlow, err) }
	// An old full candidate may change content, but may not overwrite an existing node's current display/runtime or metadata.
	flow.Data = `{"nodes":[{"id":"n1","title":"new"},{"id":"n2"}],"connections":[]}`
	project.WorkspaceData = `{"nodeLayouts":{"n1":{"position":{"x":0,"y":0}},"n2":{"position":{"x":600,"y":20},"width":320,"height":240}},"assistantDraft":{"prompt":"stale"}}`
	saved, second, err := saveCanvasProjectBundle(db, project, flow, first.Revision, nil)
	if err != nil { t.Fatal(err) }
	if second.Revision != first.Revision+1 || saved.Title != latest.Title || saved.MetadataRevision != latest.MetadataRevision || second.Name != latest.Title { t.Fatalf("independent state lost: %+v %+v", saved, second) }
	var workspace struct { NodeLayouts map[string]struct { Position struct { X int `json:"x"` } `json:"position"`; Width int `json:"width"` } `json:"nodeLayouts"`; AssistantDraft struct { Prompt string `json:"prompt"` } `json:"assistantDraft"`; NodeRuntime map[string]struct { Status string `json:"status"` } `json:"nodeRuntime"` }
	if err := json.Unmarshal([]byte(saved.WorkspaceData), &workspace); err != nil { t.Fatal(err) }
	if workspace.NodeLayouts["n1"].Position.X != 99 || workspace.NodeLayouts["n1"].Width != 480 || workspace.NodeLayouts["n2"].Position.X != 600 || workspace.AssistantDraft.Prompt != "latest" || workspace.NodeRuntime["n1"].Status != "loading" { t.Fatalf("workspace merge lost state: %s", saved.WorkspaceData) }
	var content map[string]json.RawMessage
	_ = json.Unmarshal([]byte(second.Data), &content)
	if string(content["config"]) != `{"agentConfig":{"model":"kept"}}` { t.Fatalf("omitted semantic config erased: %s", second.Data) }
	_, noOp, err := saveCanvasProjectBundle(db, project, flow, second.Revision, nil)
	if err != nil || noOp.Revision != second.Revision { t.Fatalf("no-op advanced revision: %+v %v", noOp, err) }
	var count int64
	if err := db.Model(&model.FlowVersion{}).Where("flow_id = ?", first.ID).Count(&count).Error; err != nil || count != 2 { t.Fatalf("every semantic save must version, no-op/state must not: %d %v", count, err) }
	if _, _, err := saveCanvasProjectBundle(db, project, flow, first.Revision, nil); !errors.Is(err, ErrFlowRevisionConflict) { t.Fatalf("stale content accepted: %v", err) }
}

func TestCanvasStatePatchCannotReviveDeletedOrOtherUsersProject(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.Flow{}, &model.FlowVersion{}); err != nil { t.Fatal(err) }
	project := model.CanvasProject{UserID: "owner", ID: "deleted", WorkspaceData: `{}`, CreatedAt: "now", UpdatedAt: "now"}
	flow := model.Flow{ID: "deleted-flow", UserID: project.UserID, ProjectID: project.ID, Data: `{"nodes":[],"connections":[]}`}
	if _, _, err := saveCanvasProjectBundle(db, project, flow, 0, nil); err != nil { t.Fatal(err) }
	mutated := false
	mutate := func(*model.CanvasProject, *model.Flow) error { mutated = true; return nil }
	if _, _, err := updateCanvasProjectState(db, "other-user", project.ID, mutate); !errors.Is(err, ErrCanvasProjectDeleted) { t.Fatalf("ownership bypass: %v", err) }
	if err := softDeleteUserCanvasProjects(db, project.UserID, []string{project.ID}, "later"); err != nil { t.Fatal(err) }
	if _, _, err := updateCanvasProjectState(db, project.UserID, project.ID, mutate); !errors.Is(err, ErrCanvasProjectDeleted) || mutated { t.Fatalf("deleted state patch ran: %v %v", mutated, err) }
}

func TestCanvasRestorePreservesWorkspaceAndOnlyVersionsSemanticChanges(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.Flow{}, &model.FlowVersion{}); err != nil { t.Fatal(err) }
	project := model.CanvasProject{UserID: "restore-owner", ID: "p", Title: "title", WorkspaceRevision: 3, MetadataRevision: 4, MetadataData: `{}`, WorkspaceData: `{"nodeLayouts":{"restored":{"position":{"x":300,"y":400},"width":320,"height":240}}}`, CreatedAt: "now", UpdatedAt: "now"}
	flow := model.Flow{ID: "restore-flow", UserID: project.UserID, ProjectID: project.ID, Data: `{"nodes":[{"id":"restored"}],"connections":[]}`}
	_, first, err := saveCanvasProjectBundle(db, project, flow, 0, nil)
	if err != nil { t.Fatal(err) }
	flow.Data = `{"nodes":[],"connections":[]}`
	_, second, err := saveCanvasProjectBundle(db, project, flow, first.Revision, nil)
	if err != nil { t.Fatal(err) }
	third, err := restoreCanvasFlow(db, project.UserID, project.ID, second.Revision, first.Data, "restored", project.UserID)
	if err != nil || third.Revision != second.Revision+1 { t.Fatalf("restore revision: %+v %v", third, err) }
	noOp, err := restoreCanvasFlow(db, project.UserID, project.ID, third.Revision, first.Data, "noop", project.UserID)
	if err != nil || noOp.Revision != third.Revision { t.Fatalf("no-op restore created history: %+v %v", noOp, err) }
	var stored model.CanvasProject
	if err := db.First(&stored, "user_id = ? AND id = ?", project.UserID, project.ID).Error; err != nil { t.Fatal(err) }
	if stored.WorkspaceData != project.WorkspaceData || stored.WorkspaceRevision != 3 || stored.MetadataRevision != 4 { t.Fatalf("restore lost independent state: %+v", stored) }
	var count int64
	if err := db.Model(&model.FlowVersion{}).Where("flow_id = ?", flow.ID).Count(&count).Error; err != nil || count != 3 { t.Fatalf("restore history count: %d %v", count, err) }
}

func TestCanvasConcurrentContentAndWorkspacePreserveBoth(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.Flow{}, &model.FlowVersion{}); err != nil { t.Fatal(err) }
	project := model.CanvasProject{UserID: "concurrent-owner", ID: "p", Title: "title", MetadataRevision: 1, WorkspaceRevision: 1, WorkspaceData: `{"nodeLayouts":{"n":{"width":320}}}`, CreatedAt: "now", UpdatedAt: "now"}
	flow := model.Flow{ID: "concurrent-flow", UserID: project.UserID, ProjectID: project.ID, Data: `{"nodes":[{"id":"n","title":"old"}],"connections":[]}`}
	_, initial, err := saveCanvasProjectBundle(db, project, flow, 0, nil)
	if err != nil { t.Fatal(err) }
	flow.Data = `{"nodes":[{"id":"n","title":"new"}],"connections":[]}`
	start := make(chan struct{}); results := make(chan error, 2)
	go func() { <-start; _, _, err := saveCanvasProjectBundle(db, project, flow, initial.Revision, nil); results <- err }()
	go func() { <-start; _, _, err := updateCanvasProjectState(db, project.UserID, project.ID, func(p *model.CanvasProject, _ *model.Flow) error { p.WorkspaceData = `{"nodeLayouts":{"n":{"width":640}},"nodeRuntime":{"n":{"status":"loading"}}}`; p.WorkspaceRevision++; return nil }); results <- err }()
	close(start)
	for range 2 { if err := <-results; err != nil { t.Fatal(err) } }
	var savedProject model.CanvasProject; var savedFlow model.Flow
	if err := db.First(&savedProject, "user_id = ? AND id = ?", project.UserID, project.ID).Error; err != nil { t.Fatal(err) }
	if err := db.First(&savedFlow, "id = ?", flow.ID).Error; err != nil { t.Fatal(err) }
	if !canvasJSONEqual(savedProject.WorkspaceData, `{"nodeLayouts":{"n":{"width":640}},"nodeRuntime":{"n":{"status":"loading"}}}`) || !canvasJSONEqual(savedFlow.Data, flow.Data) || savedFlow.Revision != initial.Revision+1 || savedProject.WorkspaceRevision != 2 { t.Fatalf("concurrent updates lost: %+v %+v", savedProject, savedFlow) }
}

func TestCanvasStorageReferencesRetainVersionsAndClearDeletedProjects(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.Flow{}, &model.FlowVersion{}, &model.StorageObject{}, &model.StorageObjectRef{}); err != nil { t.Fatal(err) }
	objects := []model.StorageObject{{ID: "old-media", ObjectKey: "old-key"}, {ID: "current-media", ObjectKey: "current-key"}}
	if err := db.Create(&objects).Error; err != nil { t.Fatal(err) }
	project := model.CanvasProject{UserID: "media-owner", ID: "p", Title: "title", WorkspaceData: `{}`, CreatedAt: "now", UpdatedAt: "now"}
	flow := model.Flow{ID: "media-flow", UserID: project.UserID, ProjectID: project.ID, Data: `{"nodes":[{"id":"n","metadata":{"storageKey":"old-media"}}],"connections":[]}`}
	_, first, err := saveCanvasProjectBundle(db, project, flow, 0, nil)
	if err != nil { t.Fatal(err) }
	flow.Data = `{"nodes":[{"id":"n","metadata":{"storageKey":"current-media"}}],"connections":[]}`
	if _, _, err := saveCanvasProjectBundle(db, project, flow, first.Revision, nil); err != nil { t.Fatal(err) }
	collect := func(payloads []string) []string {
		ids := []string{}
		for _, raw := range payloads {
			var data struct { Nodes []struct { Metadata struct { StorageKey string `json:"storageKey"` } `json:"metadata"` } `json:"nodes"` }
			if json.Unmarshal([]byte(raw), &data) == nil { for _, node := range data.Nodes { ids = append(ids, node.Metadata.StorageKey) } }
		}
		return ids
	}
	if err := syncCanvasProjectStorageRefs(db, project.UserID, project.ID, collect); err != nil { t.Fatal(err) }
	var refs []model.StorageObjectRef
	if err := db.Where("user_id = ? AND ref_type = ? AND ref_id = ?", project.UserID, model.StorageRefProject, project.ID).Find(&refs).Error; err != nil { t.Fatal(err) }
	if len(refs) != 2 { t.Fatalf("historical media no longer protected from GC: %+v", refs) }
	if err := softDeleteUserCanvasProjects(db, project.UserID, []string{project.ID}, "deleted"); err != nil { t.Fatal(err) }
	if err := syncCanvasProjectStorageRefs(db, project.UserID, project.ID, collect); err != nil { t.Fatal(err) }
	var count int64
	if err := db.Model(&model.StorageObjectRef{}).Where("user_id = ? AND ref_id = ?", project.UserID, project.ID).Count(&count).Error; err != nil || count != 0 { t.Fatalf("deleted project kept media refs: %d %v", count, err) }
	if err := db.Model(&model.FlowVersion{}).Where("flow_id = ?", flow.ID).Count(&count).Error; err != nil || count != 0 { t.Fatalf("deleted project kept versions: %d %v", count, err) }
}
