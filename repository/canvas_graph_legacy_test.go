package repository

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphStartupNeverDropsStorageReferences(t *testing.T) {
	source, err := os.ReadFile("db.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(source), "DropTable(") {
		t.Fatal("startup still destroys stored reference rows")
	}
}

func TestCanvasGraphLegacyTaskCreationRejectsGraphProjects(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if err := db.AutoMigrate(&model.CanvasAudioTask{}, &model.CanvasImageTask{}); err != nil {
		t.Fatal(err)
	}
	if err := createLegacyCanvasTask(db, scope, &model.CanvasAudioTask{ID: "audio", UserID: scope.UserID}); !errors.Is(err, ErrCanvasGraphRequired) {
		t.Fatal("graph audio accepted by legacy entrypoint", err)
	}
	if err := createLegacyCanvasTask(db, scope, &model.CanvasImageTask{ID: "image", UserID: scope.UserID}); !errors.Is(err, ErrCanvasGraphRequired) {
		t.Fatal("graph image accepted by legacy entrypoint", err)
	}
	if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
		Update("graph_version", 0).Error; err != nil {
		t.Fatal(err)
	}
	task := model.CanvasAudioTask{ID: "legacy", UserID: scope.UserID, SourceID: scope.ProjectID}
	if err := createLegacyCanvasTask(db, scope, &task); err != nil {
		t.Fatal(err)
	}
	if err := createLegacyCanvasTask(db, scope, &task); err == nil {
		t.Fatal("duplicate task recreated")
	}
	if err := createLegacyCanvasTask(db, CanvasGraphScope{"other", scope.ProjectID},
		&model.CanvasAudioTask{ID: "other", UserID: "other"}); err == nil {
		t.Fatal("foreign project accepted")
	}
	if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
		Update("deleted_at", "deleted").Error; err != nil {
		t.Fatal(err)
	}
	if err := createLegacyCanvasTask(db, scope, &model.CanvasAudioTask{ID: "deleted", UserID: scope.UserID}); !errors.Is(err, ErrCanvasProjectDeleted) {
		t.Fatal("deleted project accepted", err)
	}
	var audioCount, imageCount int64
	db.Model(&model.CanvasAudioTask{}).Count(&audioCount)
	db.Model(&model.CanvasImageTask{}).Count(&imageCount)
	if audioCount != 1 || imageCount != 0 {
		t.Fatal("rejected task persisted", audioCount, imageCount)
	}
}

func TestCanvasGraphLegacyVideoClaimChecksProjectBeforeDispatch(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	task := model.VideoTask{ID: "video", UserID: scope.UserID, Source: "canvas", SourceID: scope.ProjectID,
		Status: "processing", BillingID: "bill"}
	if err := claimLegacyCanvasVideoDispatch(db, task); !errors.Is(err, ErrCanvasGraphRequired) {
		t.Fatal("relational project accepted legacy video dispatch", err)
	}
	if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
		Update("graph_version", 0).Error; err != nil {
		t.Fatal(err)
	}
	if err := claimLegacyCanvasVideoDispatch(db, task); err != nil {
		t.Fatal(err)
	}
	if err := claimLegacyCanvasVideoDispatch(db, task); err == nil {
		t.Fatal("duplicate video dispatch accepted")
	}
	task.ID, task.SourceID = "missing", "node-not-project"
	if err := claimLegacyCanvasVideoDispatch(db, task); err == nil {
		t.Fatal("missing project dispatched")
	}
	task.ID, task.SourceID, task.UserID = "foreign", scope.ProjectID, "other"
	if err := claimLegacyCanvasVideoDispatch(db, task); err == nil {
		t.Fatal("foreign project dispatched")
	}
	var rows []model.VideoTask
	if err := db.Find(&rows).Error; err != nil || len(rows) != 1 || rows[0].BillingID != "bill" {
		t.Fatal(rows, err)
	}
}
