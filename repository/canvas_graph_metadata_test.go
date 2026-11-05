package repository

import (
	"errors"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphMetadataDoesNotRequireFlowOrChangeOtherDomains(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	mutate := func(project *model.CanvasProject, _ *model.Flow) error {
		project.Title, project.MetadataData, project.MetadataRevision = "renamed", `{"autoTitlePending":false}`, 1
		project.WorkspaceData, project.ContentRevision, project.RuntimeRevision = "forbidden", 900, 900
		return nil
	}
	if _, _, err := updateCanvasProjectMetadata(db, scope.UserID, scope.ProjectID, mutate); err != nil {
		t.Fatal(err)
	}
	var project model.CanvasProject
	if err := db.First(&project).Error; err != nil {
		t.Fatal(err)
	}
	if project.Title != "renamed" || project.MetadataRevision != 1 || project.ContentRevision != 0 ||
		project.RuntimeRevision != 0 || project.WorkspaceData != `{}` {
		t.Fatalf("metadata crossed domains: %+v", project)
	}
	rejected := errors.New("stale metadata revision")
	if _, _, err := updateCanvasProjectMetadata(db, scope.UserID, scope.ProjectID,
		func(*model.CanvasProject, *model.Flow) error { return rejected }); !errors.Is(err, rejected) {
		t.Fatal(err)
	}
	if _, _, err := updateCanvasProjectMetadata(db, "other", scope.ProjectID, mutate); !errors.Is(err, ErrCanvasProjectDeleted) {
		t.Fatal("cross-account metadata accepted", err)
	}
}
