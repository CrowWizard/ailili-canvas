package repository

import (
	"context"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphAttemptWorkerLockSerializesAcrossConnections(t *testing.T) {
	db, _ := canvasGraphTestDB(t)
	calls := 0
	ok, err := withCanvasAttemptWorker(context.Background(), db, "same", func() error {
		calls++
		second, err := withCanvasAttemptWorker(context.Background(), db, "same", func() error {
			t.Fatal("concurrent worker admitted")
			return nil
		})
		if err != nil || second {
			t.Fatal(second, err)
		}
		return nil
	})
	if err != nil || !ok || calls != 1 {
		t.Fatal(ok, calls, err)
	}
	ok, err = withCanvasAttemptWorker(context.Background(), db, "same", func() error { calls++; return nil })
	if err != nil || !ok || calls != 2 {
		t.Fatal(ok, calls, err)
	}
}

func TestCanvasGraphVideoRecoveryListUsesBoundedCursor(t *testing.T) {
	db, _ := canvasGraphTestDB(t)
	for _, item := range []struct{ id, kind, status string }{
		{"a", "video", "processing"}, {"b", "video", "queued"},
		{"c", "audio", "processing"}, {"d", "video", "completed"},
	} {
		if err := db.Create(&model.CanvasGenerationAttempt{ID: item.id, Kind: item.kind, Status: item.status}).Error; err != nil {
			t.Fatal(err)
		}
	}
	rows, err := listRecoverableCanvasVideos(db, "", 1)
	if err != nil || len(rows) != 1 || rows[0].ID != "a" {
		t.Fatal(rows, err)
	}
	rows, err = listRecoverableCanvasVideos(db, "a", 4)
	if err != nil || len(rows) != 1 || rows[0].ID != "b" {
		t.Fatal(rows, err)
	}
}
