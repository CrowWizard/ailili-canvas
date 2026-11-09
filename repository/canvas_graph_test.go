package repository

import (
	"errors"
	"reflect"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func canvasGraphTestDB(t *testing.T) (*gorm.DB, CanvasGraphScope) {
	t.Helper()
	db := billingTestDB(t)
	var database, schema string
	if err := db.Raw("SELECT current_database(), current_schema()").Row().Scan(&database, &schema); err != nil {
		t.Fatal(err)
	}
	if database != "canvas_relational_test" || len(schema) < len("billing_test_") || schema[:13] != "billing_test_" {
		t.Fatalf("refusing non-isolated graph database: %s/%s", database, schema)
	}
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.CanvasNode{}, &model.CanvasEdge{},
		&model.CanvasProjectView{}, &model.CanvasGenerationAttempt{}, &model.CanvasGenerationOutput{},
		&model.CanvasRevision{}, &model.CanvasRevisionNode{}, &model.CanvasRevisionEdge{},
		&model.StorageObject{}, &model.StorageObjectRef{}); err != nil {
		t.Fatal(err)
	}
	scope := CanvasGraphScope{UserID: "owner", ProjectID: "project"}
	if err := db.Create(&model.CanvasProject{UserID: scope.UserID, ID: scope.ProjectID,
		Title: "test", GraphVersion: 1, WorkspaceData: `{}`, MetadataData: `{}`, CreatedAt: "created", UpdatedAt: "created"}).Error; err != nil {
		t.Fatal(err)
	}
	return db, scope
}

func graphTestChange(revision int, nodes ...string) CanvasGraphChange {
	change := CanvasGraphChange{ExpectedRevision: revision, Revision: model.CanvasRevision{
		ID: uuid.NewString(), CreatedBy: "owner", ChangeType: "edit", CreatedAt: uuid.NewString()}}
	for _, id := range nodes {
		change.Nodes = append(change.Nodes, model.CanvasNode{ID: id, NodeType: "audio", Title: id,
			ContentJSON: `{}`, LayoutJSON: `{}`, Width: 320, Height: 240,
			CreatedAt: change.Revision.CreatedAt, UpdatedAt: change.Revision.CreatedAt, Revision: 1})
	}
	return change
}

func graphTestAttempt(id string) model.CanvasGenerationAttempt {
	return model.CanvasGenerationAttempt{ID: id, UserID: "owner", ProjectID: "project", NodeID: "a",
		Kind: "audio", Status: "queued", RequestJSON: `{}`, CreatedAt: "created", UpdatedAt: "created"}
}

func graphTestOutput(id string) CanvasAttemptResult {
	return CanvasAttemptResult{Status: "completed", Progress: 100, CompletedAt: "completed", UpdatedAt: "completed",
		Outputs: []model.CanvasGenerationOutput{{ID: id, Role: "primary", InlineValue: "result",
			MimeType: "text/plain", CreatedAt: "completed"}}}
}

func TestCanvasGraphVideoCapabilitySnapshotSurvivesProgress(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	change := graphTestChange(0, "a")
	change.Nodes[0].NodeType = "video"
	if _, err := applyCanvasGraph(db, scope, change); err != nil {
		t.Fatal(err)
	}
	attempt := graphTestAttempt("video-rule")
	attempt.Kind = "video"
	attempt.VideoCapabilityJSON = `{"version":1,"template":"wan3.0-openai","limit":8}`
	if err := createCanvasAttempt(db, attempt); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"processing", "failed"} {
		if err := saveCanvasAttemptResult(db, scope, attempt.ID,
			CanvasAttemptResult{Status: status, Progress: 20, UpdatedAt: status}); err != nil {
			t.Fatal(err)
		}
		snapshot, err := getCanvasAttempt(db, scope, attempt.ID)
		if err != nil || snapshot.Attempt.VideoCapabilityJSON != attempt.VideoCapabilityJSON {
			t.Fatalf("rule snapshot changed on %s: %+v %v", status, snapshot, err)
		}
	}
}

func TestCanvasGraphTransactionCASAndEndpointIsolation(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	change := graphTestChange(0, "a", "b")
	change.Edges = []model.CanvasEdge{{ID: "e", FromNodeID: "a", ToNodeID: "b", ConfigJSON: `{}`}}
	graph, err := applyCanvasGraph(db, scope, change)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 2 || len(graph.Edges) != 1 || graph.Project.ContentRevision != 1 {
		t.Fatal(graph)
	}
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "c")); !errors.Is(err, ErrFlowRevisionConflict) {
		t.Fatalf("stale save accepted: %v", err)
	}
	bad := graphTestChange(1, "c")
	bad.Edges = []model.CanvasEdge{{ID: "bad", FromNodeID: "c", ToNodeID: "foreign", ConfigJSON: `{}`}}
	if _, err := applyCanvasGraph(db, scope, bad); err == nil {
		t.Fatal("invalid endpoint accepted")
	}
	var count int64
	if err := db.Model(&model.CanvasNode{}).Where("id = 'c'").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("failed transaction left node: %d %v", count, err)
	}
	if _, err := canvasGraphProject(db, CanvasGraphScope{"other", scope.ProjectID}); !errors.Is(err, ErrCanvasProjectDeleted) {
		t.Fatalf("cross-account access: %v", err)
	}
}

func TestCanvasGraphLateAttemptCannotOverwriteOrRevive(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"old", "new"} {
		if err := createCanvasAttempt(db, graphTestAttempt(id)); err != nil {
			t.Fatal(err)
		}
	}
	if err := saveCanvasAttemptResult(db, scope, "old", graphTestOutput("old-result")); err != nil {
		t.Fatal(err)
	}
	var node model.CanvasNode
	if err := db.First(&node).Error; err != nil {
		t.Fatal(err)
	}
	if node.CurrentAttemptID != "new" || node.ContentJSON != `{}` {
		t.Fatalf("late result replaced node: %+v", node)
	}
	deletion := graphTestChange(1)
	deletion.DeleteNodeIDs = []string{"a"}
	if _, err := applyCanvasGraph(db, scope, deletion); err != nil {
		t.Fatal(err)
	}
	if err := saveCanvasAttemptResult(db, scope, "new", graphTestOutput("new-result")); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&node).Error; err != nil || node.DeletedAt == "" {
		t.Fatalf("node revived: %+v %v", node, err)
	}
	if err := createCanvasAttempt(db, graphTestAttempt("third")); err == nil {
		t.Fatal("deleted node accepts generation")
	}
	if _, err := applyCanvasGraph(db, scope, graphTestChange(2, "a")); err == nil {
		t.Fatal("node ID reused")
	}
}

func TestCanvasGraphOutputAtomicityOwnershipAndIdempotency(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	if err := createCanvasAttempt(db, graphTestAttempt("task")); err != nil {
		t.Fatal(err)
	}
	result := graphTestOutput("one")
	result.Outputs = append(result.Outputs, model.CanvasGenerationOutput{ID: "two", Role: "download",
		StorageObjectID: "foreign-object"})
	if err := saveCanvasAttemptResult(db, scope, "task", result); err == nil {
		t.Fatal("foreign output accepted")
	}
	var count int64
	if err := db.Model(&model.CanvasGenerationOutput{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("partial output commit: %d %v", count, err)
	}
	var attempt model.CanvasGenerationAttempt
	if err := db.First(&attempt).Error; err != nil || attempt.Status != "queued" {
		t.Fatal(attempt, err)
	}
	object := model.StorageObject{ID: "owned", CreatedBy: scope.UserID, ObjectKey: "owned", DeletedAt: ""}
	if err := db.Create(&object).Error; err != nil {
		t.Fatal(err)
	}
	result = graphTestOutput("one")
	result.Outputs[0].InlineValue, result.Outputs[0].StorageObjectID = "", object.ID
	for range 2 {
		if err := saveCanvasAttemptResult(db, scope, "task", result); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&model.CanvasGenerationOutput{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if err := db.Model(&model.StorageObjectRef{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestCanvasGraphRestoreDoesNotRollbackAttempts(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	if err := createCanvasAttempt(db, graphTestAttempt("task")); err != nil {
		t.Fatal(err)
	}
	change := graphTestChange(1, "b")
	change.DeleteNodeIDs = []string{"a"}
	if _, err := applyCanvasGraph(db, scope, change); err != nil {
		t.Fatal(err)
	}
	if err := saveCanvasAttemptResult(db, scope, "task", graphTestOutput("result")); err != nil {
		t.Fatal(err)
	}
	restored, err := restoreCanvasGraph(db, scope, 1, graphTestChange(2))
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.Nodes) != 1 || restored.Nodes[0].ID != "a" || restored.Nodes[0].CurrentAttemptID != "" {
		t.Fatalf("restored deleted node rebound old generation: %+v", restored.Nodes)
	}
	if restored.Project.RuntimeRevision != 3 {
		t.Fatal("restored pointer snapshot did not advance runtime revision", restored.Project.RuntimeRevision)
	}
	var attempt model.CanvasGenerationAttempt
	if err := db.First(&attempt).Error; err != nil || attempt.Status != "completed" {
		t.Fatal(attempt, err)
	}
	var count int64
	if err := db.Model(&model.CanvasGenerationOutput{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestCanvasGraphRestoreValidatesReferencesAtomically(t *testing.T) {
	for _, state := range []string{"owned", "missing", "foreign", "deleted"} {
		t.Run(state, func(t *testing.T) {
			db, scope := canvasGraphTestDB(t)
			if state != "missing" {
				object := model.StorageObject{ID: "file", ObjectKey: "file", CreatedBy: scope.UserID}
				if state == "foreign" {
					object.CreatedBy = "other"
				}
				if state == "deleted" {
					object.DeletedAt = "deleted"
				}
				if err := db.Create(&object).Error; err != nil {
					t.Fatal(err)
				}
			}
			if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
				t.Fatal(err)
			}
			deletion := graphTestChange(1)
			deletion.DeleteNodeIDs = []string{"a"}
			before, err := applyCanvasGraph(db, scope, deletion)
			if err != nil {
				t.Fatal(err)
			}
			restore := graphTestChange(2)
			restore.StorageObjectIDs = []string{"file", "file"}
			_, err = restoreCanvasGraph(db, scope, 1, restore)
			if (err == nil) != (state == "owned") {
				t.Fatalf("restore reference %s: %v", state, err)
			}
			after, readErr := getCanvasGraph(db, scope)
			if readErr != nil {
				t.Fatal(readErr)
			}
			var refs, revisions int64
			if err := db.Model(&model.StorageObjectRef{}).Where("user_id = ? AND ref_type = ? AND ref_id = ?",
				scope.UserID, model.StorageRefProject, scope.ProjectID).Count(&refs).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Model(&model.CanvasRevision{}).Count(&revisions).Error; err != nil {
				t.Fatal(err)
			}
			if state == "owned" {
				if refs != 1 || revisions != 3 || len(after.Nodes) != 1 {
					t.Fatal("restore not atomic", refs, revisions, after)
				}
			} else if refs != 0 || revisions != 2 || !reflect.DeepEqual(before, after) {
				t.Fatal("failed restore changed graph or history", refs, revisions)
			}
		})
	}
}

func TestCanvasGraphInputRefsRollbackAndDuplicateAcceptance(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	attempt := graphTestAttempt("task")
	attempt.InputObjectIDs = []string{"missing"}
	if err := createCanvasAttempt(db, attempt); err == nil {
		t.Fatal("missing input accepted")
	}
	graph, err := getCanvasGraph(db, scope)
	if err != nil || graph.Nodes[0].CurrentAttemptID != "" {
		t.Fatal(graph, err)
	}
	object := model.StorageObject{ID: "input", CreatedBy: scope.UserID, ObjectKey: "input"}
	if err := db.Create(&object).Error; err != nil {
		t.Fatal(err)
	}
	attempt.InputObjectIDs = []string{object.ID, object.ID}
	if err := createCanvasAttempt(db, attempt); err != nil {
		t.Fatal(err)
	}
	if err := createCanvasAttempt(db, attempt); err == nil {
		t.Fatal("duplicate request reaccepted")
	}
	var refs []model.StorageObjectRef
	if err := db.Find(&refs).Error; err != nil || len(refs) != 1 {
		t.Fatal(refs, err)
	}
	snapshot, err := getCanvasAttempt(db, scope, attempt.ID)
	if err != nil || len(snapshot.Attempt.InputObjectIDs) != 2 {
		t.Fatal(snapshot, err)
	}
	if _, err := getCanvasAttempt(db, CanvasGraphScope{"other", scope.ProjectID}, attempt.ID); err == nil {
		t.Fatal("foreign attempt readable")
	}
}

func TestCanvasGraphCreateCommitsNoLegacySnapshot(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	project := model.CanvasProject{UserID: scope.UserID, ID: "new", Title: "new", ConfigJSON: "{}"}
	change := graphTestChange(0, "a")
	graph, err := createCanvasGraphProject(db, project, change)
	if err != nil || len(graph.Nodes) != 1 || graph.Project.ContentRevision != 1 ||
		graph.Project.WorkspaceData != "" {
		t.Fatal(graph, err)
	}
	if _, err := createCanvasGraphProject(db, project, change); err == nil {
		t.Fatal("duplicate project accepted")
	}
	bad := project
	bad.ID = "rollback"
	change.StorageObjectIDs = []string{"foreign"}
	if _, err := createCanvasGraphProject(db, bad, change); err == nil {
		t.Fatal("foreign file accepted")
	}
	var count int64
	if err := db.Model(&model.CanvasProject{}).Where("id = ?", bad.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestCanvasGraphCreateInitialViewIsAtomic(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	project := model.CanvasProject{UserID: scope.UserID, ID: "with-view", Title: "new", ConfigJSON: "{}"}
	project.MetadataData = `{"cover":{"mode":"image","nodeId":"a"},"autoTitlePending":false}`
	project.MetadataRevision = 1
	change := graphTestChange(0, "a")
	change.InitialView = &model.CanvasProjectView{UserID: "forged", ProjectID: "other", Revision: 99,
		ViewportJSON: `{"x":40,"y":20,"k":1}`, BackgroundMode: "dots", UpdatedAt: "view-time"}
	graph, err := createCanvasGraphProject(db, project, change)
	if err != nil {
		t.Fatal(err)
	}
	if graph.Project.ViewRevision != 1 || graph.View.Revision != 1 || graph.View.UserID != scope.UserID ||
		graph.View.ProjectID != project.ID || graph.View.ViewportJSON != change.InitialView.ViewportJSON {
		t.Fatal("initial view was not committed with project", graph)
	}
	if graph.Project.MetadataData != project.MetadataData || graph.Project.MetadataRevision != 1 ||
		len(graph.Attempts) != 0 || len(graph.Outputs) != 0 {
		t.Fatal("initial metadata or detached task boundary lost", graph)
	}
	invalid := project
	invalid.ID = "invalid-view"
	change.InitialView.StorageObjectIDs = []string{"missing"}
	if _, err := createCanvasGraphProject(db, invalid, change); err == nil {
		t.Fatal("foreign view file accepted")
	}
	for _, entity := range []any{&model.CanvasProject{}, &model.CanvasNode{}, &model.CanvasProjectView{}, &model.CanvasRevision{}} {
		var count int64
		field := "project_id"
		if _, ok := entity.(*model.CanvasProject); ok {
			field = "id"
		}
		if err := db.Model(entity).Where(field+" = ?", invalid.ID).Count(&count).Error; err != nil || count != 0 {
			t.Fatal("failed initial view left partial project", count, err)
		}
	}
}

func TestCanvasGraphRejectsInvalidOutputWithoutCompletingAttempt(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	if err := createCanvasAttempt(db, graphTestAttempt("task")); err != nil {
		t.Fatal(err)
	}
	cases := []model.CanvasGenerationOutput{
		{ID: "empty", Role: "primary"},
		{ID: "binary", Role: "primary", InlineValue: "data:audio;base64,abc", MimeType: "audio/mpeg"},
		{ID: "role", Role: "unknown", InlineValue: "text", MimeType: "text/plain"},
		{ID: "ordinal", Role: "primary", Ordinal: -1, InlineValue: "text", MimeType: "text/plain"},
		{ID: "size", Role: "primary", Bytes: -1, InlineValue: "text", MimeType: "text/plain"},
		{ID: "metadata", Role: "primary", InlineValue: "text", MimeType: "text/plain", MetadataJSON: `[]`},
	}
	for _, output := range cases {
		result := graphTestOutput(output.ID)
		result.Outputs = []model.CanvasGenerationOutput{output}
		if err := saveCanvasAttemptResult(db, scope, "task", result); err == nil {
			t.Fatalf("invalid output accepted: %s", output.ID)
		}
		snapshot, err := getCanvasAttempt(db, scope, "task")
		if err != nil || snapshot.Attempt.Status != "queued" || len(snapshot.Outputs) != 0 {
			t.Fatalf("invalid output changed attempt: %+v %v", snapshot, err)
		}
	}
}

func TestCanvasGraphAuthorityRejectsMixedWrites(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if err := db.AutoMigrate(&model.Flow{}, &model.FlowVersion{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
		Update("content_revision", 1).Error; err != nil {
		t.Fatal(err)
	}
	project := model.CanvasProject{UserID: scope.UserID, ID: scope.ProjectID}
	flow := model.Flow{ID: "legacy", UserID: scope.UserID, ProjectID: scope.ProjectID,
		Data: `{"nodes":[],"connections":[]}`}
	if _, _, err := saveCanvasProjectBundle(db, project, flow, 0, nil); !errors.Is(err, ErrCanvasGraphRequired) {
		t.Fatalf("legacy writer did not reject relational authority: %v", err)
	}
	called := false
	if _, _, err := updateCanvasProjectState(db, scope.UserID, scope.ProjectID,
		func(*model.CanvasProject, *model.Flow) error { called = true; return nil }); !errors.Is(err, ErrCanvasGraphRequired) || called {
		t.Fatal("legacy workspace mutator ran against relational project")
	}
	if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
		Updates(map[string]any{"content_revision": 0, "graph_version": 0}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := getCanvasGraph(db, scope); err == nil {
		t.Fatal("legacy project exposed as empty graph")
	}
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err == nil {
		t.Fatal("legacy project accepted relational delta without explicit backfill")
	}
}
