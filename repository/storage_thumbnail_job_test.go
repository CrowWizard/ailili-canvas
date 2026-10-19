package repository

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func thumbnailJobTestContext(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.StorageThumbnailJob{}); err != nil {
		t.Fatal(err)
	}
	return context.WithValue(context.Background(), businessContextKey{}, &businessTransaction{db: db}), db
}

func TestThumbnailJobConcurrentEnqueueAndClaimNeverDuplicateWork(t *testing.T) {
	ctx, _ := thumbnailJobTestContext(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	job := model.StorageThumbnailJob{ObjectID: "shared-object", Status: model.StorageThumbnailPending, AvailableAt: now, CreatedAt: now, UpdatedAt: now}
	var workers sync.WaitGroup
	errors := make(chan error, 16)
	for range 16 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			_, err := EnqueueStorageThumbnailJob(ctx, job, false)
			errors <- err
		}()
	}
	workers.Wait()
	for range 16 {
		if err := <-errors; err != nil {
			t.Fatal(err)
		}
	}
	claimed := make(chan model.StorageThumbnailJob, 16)
	for index := range 16 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			current, found, err := ClaimStorageThumbnailJob(ctx, fmt.Sprint("worker-", index), now, now.Add(time.Minute))
			errors <- err
			if found {
				claimed <- current
			}
		}()
	}
	workers.Wait()
	for range 16 {
		if err := <-errors; err != nil {
			t.Fatal(err)
		}
	}
	if len(claimed) != 1 {
		t.Fatalf("same source was claimed %d times", len(claimed))
	}
	current := <-claimed
	if current.ObjectID != job.ObjectID || current.Attempts != 1 || current.Status != model.StorageThumbnailRunning {
		t.Fatalf("lost durable claim: %+v", current)
	}
}

func TestThumbnailJobExpiredLeaseCanResumeButOldWorkerCannotFinish(t *testing.T) {
	ctx, db := thumbnailJobTestContext(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	job := model.StorageThumbnailJob{ObjectID: "restart-object", Status: model.StorageThumbnailPending, AvailableAt: now, CreatedAt: now, UpdatedAt: now}
	if _, err := EnqueueStorageThumbnailJob(ctx, job, false); err != nil {
		t.Fatal(err)
	}
	first, found, err := ClaimStorageThumbnailJob(ctx, "first-process", now, now.Add(time.Minute))
	if err != nil || !found {
		t.Fatalf("initial claim: %v %v", found, err)
	}
	if _, found, err := ClaimStorageThumbnailJob(ctx, "second-process", now.Add(59*time.Second), now.Add(2*time.Minute)); err != nil || found {
		t.Fatalf("live lease was stolen: %v %v", found, err)
	}
	recovered, found, err := ClaimStorageThumbnailJob(ctx, "second-process", now.Add(61*time.Second), now.Add(2*time.Minute))
	if err != nil || !found || recovered.Attempts != 2 {
		t.Fatalf("expired lease did not resume: %+v %v %v", recovered, found, err)
	}
	first.Status, first.UpdatedAt = model.StorageThumbnailReady, now.Add(62*time.Second)
	if saved, err := FinishStorageThumbnailJob(ctx, first.LeaseID, first); err != nil || saved {
		t.Fatalf("old process overwrote a newer lease: %v %v", saved, err)
	}
	recovered.Status, recovered.UpdatedAt = model.StorageThumbnailReady, now.Add(63*time.Second)
	if saved, err := FinishStorageThumbnailJob(ctx, recovered.LeaseID, recovered); err != nil || !saved {
		t.Fatalf("new process could not publish ready state: %v %v", saved, err)
	}
	var final model.StorageThumbnailJob
	if err := db.First(&final, "object_id = ?", job.ObjectID).Error; err != nil || final.Status != model.StorageThumbnailReady || final.LeaseID != "" {
		t.Fatalf("incorrect resumed result: %+v %v", final, err)
	}
}

func TestThumbnailJobCacheRepairDoesNotStealActiveOrFailedJobs(t *testing.T) {
	ctx, _ := thumbnailJobTestContext(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	job := model.StorageThumbnailJob{ObjectID: "repair-object", Status: model.StorageThumbnailPending, AvailableAt: now, CreatedAt: now, UpdatedAt: now}
	if _, err := EnqueueStorageThumbnailJob(ctx, job, false); err != nil {
		t.Fatal(err)
	}
	claimed, found, err := ClaimStorageThumbnailJob(ctx, "active-worker", now, now.Add(time.Minute))
	if err != nil || !found {
		t.Fatalf("claim failed: %v %v", found, err)
	}
	unchanged, err := EnqueueStorageThumbnailJob(ctx, job, true)
	if err != nil || unchanged.Status != model.StorageThumbnailRunning || unchanged.LeaseID != claimed.LeaseID {
		t.Fatalf("cache miss reset an active job: %+v %v", unchanged, err)
	}
	claimed.Status, claimed.UpdatedAt = model.StorageThumbnailReady, now
	if saved, err := FinishStorageThumbnailJob(ctx, claimed.LeaseID, claimed); err != nil || !saved {
		t.Fatalf("finish failed: %v %v", saved, err)
	}
	repaired, err := EnqueueStorageThumbnailJob(ctx, job, true)
	if err != nil || repaired.Status != model.StorageThumbnailPending || repaired.Attempts != 0 {
		t.Fatalf("evicted cache did not queue new work: %+v %v", repaired, err)
	}
	claimed, found, err = ClaimStorageThumbnailJob(ctx, "repair-worker", now, now.Add(time.Minute))
	if err != nil || !found {
		t.Fatalf("repair claim failed: %v %v", found, err)
	}
	claimed.Status, claimed.UpdatedAt = model.StorageThumbnailFailed, now
	if saved, err := FinishStorageThumbnailJob(ctx, claimed.LeaseID, claimed); err != nil || !saved {
		t.Fatalf("failure was not saved: %v %v", saved, err)
	}
	failed, err := EnqueueStorageThumbnailJob(ctx, job, true)
	if err != nil || failed.Status != model.StorageThumbnailFailed {
		t.Fatalf("a read silently restarted failed work: %+v %v", failed, err)
	}
}
