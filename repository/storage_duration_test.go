package repository

import (
	"context"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
)

func TestStorageDurationLeaseAndPriority(t *testing.T) {
	ctx, db := thumbnailJobTestContext(t)
	if err := db.AutoMigrate(&model.StorageObject{}, &model.StorageDurationJob{}); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasIndex(&model.StorageDurationJob{}, "idx_storage_duration_work") ||
		!db.Migrator().HasIndex(&model.StorageThumbnailJob{}, "idx_storage_thumbnail_work") {
		t.Fatal("duration and thumbnail queues must have independent work indexes")
	}
	object := model.StorageObject{ID: "duration-object", ObjectKey: "media.mp4", Bytes: 123,
		MimeType: "video/mp4", CreatedBy: "owner"}
	if err := db.Create(&object).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := EnqueueStorageDuration(ctx, object); err != nil {
			t.Fatal(err)
		}
	}
	first, found, err := ClaimStorageDuration(ctx, object.ID, "first")
	if err != nil || !found {
		t.Fatalf("claim=%v err=%v", found, err)
	}
	if _, found, err := ClaimStorageDuration(ctx, object.ID, "second"); err != nil || found {
		t.Fatalf("live lease stolen: found=%v err=%v", found, err)
	}
	if err := db.Model(&model.StorageDurationJob{}).Where("object_id = ?", object.ID).
		Update("lease_until", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	second, found, err := ClaimStorageDuration(ctx, object.ID, "second")
	if err != nil || !found || second.Attempts != 2 {
		t.Fatalf("expired lease not resumed: %+v found=%v err=%v", second, found, err)
	}
	first.Status = "ready"
	if err := FinishStorageDuration(ctx, first, 12000, "probe"); err != nil {
		t.Fatal(err)
	}
	stored, err := GetStorageObjectContext(ctx, object.ID)
	if err != nil || stored.DurationMs != 0 {
		t.Fatalf("old lease published: %+v %v", stored, err)
	}
	if err := SaveStorageDuration(ctx, object, 6000, "request"); err != nil {
		t.Fatal(err)
	}
	second.Status = "ready"
	if err := FinishStorageDuration(ctx, second, 6400, "probe"); err != nil {
		t.Fatal(err)
	}
	stored, err = GetStorageObjectContext(ctx, object.ID)
	if err != nil || stored.DurationMs != 6000 || stored.DurationSource != "request" {
		t.Fatalf("probe overwrote request duration: %+v %v", stored, err)
	}
}

func TestStorageDurationGenerationAssociation(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}, &model.CanvasGenerationAttempt{},
		&model.CanvasGenerationOutput{}, &model.CanvasAudioTask{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), businessContextKey{}, &businessTransaction{db: db})
	object := model.StorageObject{ID: "linked", CreatedBy: "owner"}
	for _, task := range []model.VideoTask{
		{ID: "matching", UserID: "owner", StorageKey: "server:linked", Status: "completed", RequestBody: `{"seconds":6}`},
		{ID: "other-owner", UserID: "other", StorageKey: "server:linked", Status: "completed", RequestBody: `{"seconds":20}`},
		{ID: "other-file", UserID: "owner", StorageKey: "server:other", Status: "completed", Seconds: "10"},
	} {
		if err := db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
	}
	values, err := StorageGenerationDurations(ctx, object)
	if err != nil || len(values) != 1 || values[0].RequestBody != `{"seconds":6}` {
		t.Fatalf("incorrect generation association: %+v %v", values, err)
	}
}
