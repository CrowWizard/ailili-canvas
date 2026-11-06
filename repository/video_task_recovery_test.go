package repository

import (
	"github.com/CrowWizard/canvas/model"
	"sync"
	"testing"
)

func TestLegacyVideoRecoveryOwnerAndIdempotency(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if err := db.AutoMigrate(&model.Flow{}, &model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.CanvasProject{}).Where("id = ? AND user_id = ?", scope.ProjectID, scope.UserID).Update("graph_version", 0).Error; err != nil {
		t.Fatal(err)
	}
	snapshot := func(p model.CanvasProject, f model.Flow) (model.VideoTask, error) {
		return model.VideoTask{ID: "recovered-one", UserID: p.UserID, Source: "canvas", SourceID: p.ID, Model: "m", ChannelID: "c", Status: "submission_unknown", RecoveryOnly: true, UpstreamTaskID: "upstream"}, nil
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			task, err := recoverCanvasVideoTask(db, scope.UserID, scope.ProjectID, snapshot)
			if err != nil || task.ID != "recovered-one" {
				t.Error(task, err)
			}
		})
	}
	wg.Wait()
	var count int64
	if err := db.Model(&model.VideoTask{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if _, err := recoverCanvasVideoTask(db, "foreign", scope.ProjectID, snapshot); err == nil {
		t.Fatal("foreign project accepted")
	}
	task, err := recoverCanvasVideoTask(db, scope.UserID, scope.ProjectID, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if claimed, err := claimVideoTaskDispatch(db, task, "now"); err != nil || claimed {
		t.Fatal("recovery dispatched", claimed, err)
	}
	if err := db.Model(&model.CanvasProject{}).Where("id = ? AND user_id = ?", scope.ProjectID, scope.UserID).Update("graph_version", 1).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := recoverCanvasVideoTask(db, scope.UserID, scope.ProjectID, snapshot); err == nil {
		t.Fatal("graph1 accepted")
	}
	if err := db.Model(&model.CanvasProject{}).Where("id = ? AND user_id = ?", scope.ProjectID, scope.UserID).Updates(map[string]any{"graph_version": 0, "deleted_at": "deleted"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := recoverCanvasVideoTask(db, scope.UserID, scope.ProjectID, snapshot); err == nil {
		t.Fatal("deleted project accepted")
	}
}
