package repository

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestVideoTaskEnqueueImmutableAndSingleDispatch(t *testing.T) {
	db, _ := canvasGraphTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	original := model.VideoTask{ID: "client_video_task_one", UserID: "owner", Model: "video",
		ChannelID: "channel", Source: "video-workbench", Status: "queued", RequestContentType: "application/json",
		RequestPayload: []byte(`{"model":"video","prompt":"original"}`), VideoCapabilityJSON: `{"version":1,"limit":8}`}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			task, err := enqueueVideoTask(db, original)
			if err != nil {
				t.Error(err)
				return
			}
			claimed, err := claimVideoTaskDispatch(db, task, "started")
			if err != nil {
				t.Error(err)
				return
			}
			if claimed {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatalf("dispatches=%d", accepted.Load())
	}
	changed := original
	changed.VideoCapabilityJSON = `{"version":1,"limit":30}`
	changed.RequestPayload, changed.ChannelID = []byte(`{"prompt":"changed"}`), "other"
	saved, err := enqueueVideoTask(db, changed)
	if err != nil || string(saved.RequestPayload) != string(original.RequestPayload) || saved.ChannelID != "channel" || saved.VideoCapabilityJSON != original.VideoCapabilityJSON {
		t.Fatal("duplicate replaced immutable snapshot", saved, err)
	}
	if saved.Status != "dispatching" {
		t.Fatal(saved.Status)
	}
	changed = saved
	changed.Model, changed.ChannelID = "other-model", "other-channel"
	changed.RequestPayload = []byte(`{"changed":true}`)
	changed.VideoCapabilityJSON = "null"
	changed.DispatchStartedAt = ""
	preserved, err := saveVideoTask(db, changed)
	if err != nil || preserved.Model != "video" || preserved.ChannelID != "channel" ||
		string(preserved.RequestPayload) != string(original.RequestPayload) || preserved.DispatchStartedAt != "started" ||
		preserved.VideoCapabilityJSON != original.VideoCapabilityJSON {
		t.Fatal("progress update changed execution identity", preserved, err)
	}
	changed.UserID = "foreign"
	if _, err := enqueueVideoTask(db, changed); err == nil {
		t.Fatal("foreign ID accepted")
	}
	for _, status := range []string{"dispatching", "submission_unknown", "processing", "completed", "failed"} {
		if err := db.Model(&model.VideoTask{}).Where("id = ?", original.ID).Update("status", status).Error; err != nil {
			t.Fatal(err)
		}
		claimed, err := claimVideoTaskDispatch(db, original, "again")
		if err != nil || claimed {
			t.Fatalf("status=%s claimed=%v err=%v", status, claimed, err)
		}
	}
}

func TestVideoTaskEnqueueRetainsOwnedInputsAndRejectsForeign(t *testing.T) {
	db, _ := canvasGraphTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.StorageObject{ID: "owned", CreatedBy: "owner"}).Error; err != nil {
		t.Fatal(err)
	}
	task := model.VideoTask{ID: "video", UserID: "owner", Model: "video", ChannelID: "channel",
		Status: "queued", Source: "video-workbench", RequestPayload: []byte(`{}`),
		RequestContentType: "application/json", InputObjectIDs: []string{"owned"}}
	if _, err := enqueueVideoTask(db, task); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&model.StorageObjectRef{}).Where("ref_id = ? AND ref_type = ?", task.ID,
		model.StorageRefVideoTask).Count(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
	task.ID, task.UserID = "foreign", "other"
	if _, err := enqueueVideoTask(db, task); err == nil {
		t.Fatal("foreign media accepted")
	}
	if err := db.Model(&model.VideoTask{}).Where("id = ?", task.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatal(count, err)
	}
	if err := deleteUserVideoTask(db, "owner", "video"); err == nil {
		t.Fatal("queued task deleted before dispatch")
	}
}
