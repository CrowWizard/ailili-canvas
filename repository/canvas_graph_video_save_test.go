package repository

import (
	"errors"
	"reflect"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphLegacyVideoSaveRequiresLiveLegacyProject(t *testing.T) {
	for _, state := range []string{"relational", "unknown-mode", "legacy", "missing", "foreign", "deleted", "missing-project-id"} {
		t.Run(state, func(t *testing.T) {
			db, scope := canvasGraphTestDB(t)
			if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
				t.Fatal(err)
			}
			task := model.VideoTask{ID: "agent-video", UserID: scope.UserID, Source: "canvas",
				SourceID: scope.ProjectID, Status: "queued", CreatedAt: "created"}
			switch state {
			case "unknown-mode":
				if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
					Update("graph_version", 2).Error; err != nil {
					t.Fatal(err)
				}
			case "legacy", "deleted":
				if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
					Update("graph_version", 0).Error; err != nil {
					t.Fatal(err)
				}
				if state == "deleted" {
					if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
						Update("deleted_at", "deleted").Error; err != nil {
						t.Fatal(err)
					}
				}
			case "missing":
				task.SourceID = "missing"
			case "foreign":
				task.UserID = "other"
			case "missing-project-id":
				task.SourceID = ""
			}
			_, err := saveVideoTask(db, task)
			if (err == nil) != (state == "legacy") {
				t.Fatalf("state=%s err=%v", state, err)
			}
			if state == "relational" && !errors.Is(err, ErrCanvasGraphRequired) {
				t.Fatal(err)
			}
			var rows []model.VideoTask
			if err := db.Find(&rows).Error; err != nil {
				t.Fatal(err)
			}
			expected := 0
			if state == "legacy" {
				expected = 1
			}
			if len(rows) != expected {
				t.Fatal("rejected save persisted task", rows)
			}
		})
	}
}

func TestCanvasGraphVideoSaveCannotChangeExistingTaskScope(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	original := model.VideoTask{ID: "original", UserID: scope.UserID, Source: "canvas", SourceID: scope.ProjectID,
		Status: "processing", BillingID: "bill", UpstreamTaskID: "provider", CreatedAt: "created"}
	if err := db.Create(&original).Error; err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"user", "project", "source"} {
		candidate := original
		switch field {
		case "user":
			candidate.UserID = "other"
		case "project":
			candidate.SourceID = "other-project"
		case "source":
			candidate.Source = "video-workbench"
		}
		if _, err := saveVideoTask(db, candidate); err == nil {
			t.Fatalf("changed %s accepted", field)
		}
		var stored model.VideoTask
		if err := db.First(&stored, "id = ?", original.ID).Error; err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(original, stored) {
			t.Fatal("rejected update changed task", stored)
		}
	}
}

func TestCanvasGraphVideoSaveRetainsLateTaskOutcomeAfterProjectDeletion(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	original := model.VideoTask{ID: "old", UserID: scope.UserID, Source: "canvas", SourceID: scope.ProjectID,
		Status: "processing", BillingID: "bill", UpstreamTaskID: "provider"}
	if err := db.Create(&original).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
		Update("deleted_at", "deleted").Error; err != nil {
		t.Fatal(err)
	}
	original.Status, original.CompletedAt = "failed", "completed"
	saved, err := saveVideoTask(db, original)
	if err != nil || saved.Status != "failed" || saved.BillingID != "bill" {
		t.Fatal(saved, err)
	}
	var project model.CanvasProject
	if err := db.First(&project, "user_id = ? AND id = ?", scope.UserID, scope.ProjectID).Error; err != nil {
		t.Fatal(err)
	}
	if project.DeletedAt != "deleted" || project.RuntimeRevision != 0 {
		t.Fatal("late save changed project", project)
	}
	if _, err := saveVideoTask(db, model.VideoTask{ID: "workbench", UserID: scope.UserID,
		Source: "video-workbench", Status: "queued"}); err != nil {
		t.Fatal("workbench save required canvas", err)
	}
}
