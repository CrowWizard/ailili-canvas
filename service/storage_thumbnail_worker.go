package service

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const thumbnailWorkerCount = 2
const thumbnailMaxAttempts = 3
const thumbnailLeaseDuration = time.Minute

var thumbnailWorkerWake = make(chan struct{}, thumbnailWorkerCount)

func newStorageThumbnailJob(object model.StorageObject) *model.StorageThumbnailJob {
	if object.Direct || !supportsStorageThumbnails(object) {
		return nil
	}
	now := time.Now().UTC()
	return &model.StorageThumbnailJob{ObjectID: object.ID, Status: model.StorageThumbnailPending, AvailableAt: now, CreatedAt: now, UpdatedAt: now}
}

func newStorageThumbnailJobs(objects []model.StorageObject) []model.StorageThumbnailJob {
	jobs := make([]model.StorageThumbnailJob, 0, len(objects))
	for _, object := range objects {
		if job := newStorageThumbnailJob(object); job != nil {
			jobs = append(jobs, *job)
		}
	}
	return jobs
}

func wakeStorageThumbnailWorkers() {
	for range thumbnailWorkerCount {
		select {
		case thumbnailWorkerWake <- struct{}{}:
		default:
		}
	}
}

// StartStorageThumbnailWorkers starts the process's workers; claims and leases live in PostgreSQL.
func StartStorageThumbnailWorkers(ctx context.Context) (func(), error) {
	if _, err := repository.DB(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	for range thumbnailWorkerCount {
		workers.Add(1)
		go func() {
			defer workers.Done()
			leaseID := uuid.NewString()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for ctx.Err() == nil {
				now := time.Now().UTC()
				job, found, err := repository.ClaimStorageThumbnailJob(ctx, leaseID, now, now.Add(thumbnailLeaseDuration))
				if err == nil && found {
					runStorageThumbnailJob(ctx, job)
					continue
				}
				if err != nil && ctx.Err() == nil {
					log.Printf("storage thumbnail queue read failed: %v", err)
				}
				select {
				case <-ctx.Done():
				case <-thumbnailWorkerWake:
				case <-ticker.C:
				}
			}
		}()
	}
	return func() { cancel(); workers.Wait() }, nil
}

func runStorageThumbnailJob(ctx context.Context, job model.StorageThumbnailJob) {
	runCtx, cancel := context.WithTimeout(ctx, thumbnailTimeout)
	object, err := repository.StorageThumbnailSource(runCtx, job.ObjectID)
	if err == nil {
		if job.Attempts > thumbnailMaxAttempts || object.Direct || !supportsStorageThumbnails(object) {
			err = ErrThumbnailUnsupported
		} else {
			err = ensureStorageThumbnails(runCtx, object, nil)
		}
	}
	cancel()
	now := time.Now().UTC()
	job.UpdatedAt, job.AvailableAt = now, now
	switch {
	case ctx.Err() != nil:
		job.Status, job.LastError = model.StorageThumbnailPending, ""
		job.Attempts--
	case err == nil:
		job.Status, job.LastError = model.StorageThumbnailReady, ""
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, ErrThumbnailUnsupported):
		job.Status, job.LastError = model.StorageThumbnailFailed, "source_unavailable"
	default:
		job.Status, job.LastError = model.StorageThumbnailFailed, "generation_failed"
		if job.Attempts < thumbnailMaxAttempts {
			job.Status = model.StorageThumbnailPending
			job.AvailableAt = now.Add(time.Duration(1<<job.Attempts) * time.Second)
		}
		log.Printf("storage thumbnail job failed object_id=%s attempt=%d reason=%s", job.ObjectID, job.Attempts, job.LastError)
	}
	// Persist cancellation/retry state even during graceful shutdown; an abrupt exit leaves an expiring lease.
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finishCancel()
	if _, err := repository.FinishStorageThumbnailJob(finishCtx, job.LeaseID, job); err != nil {
		log.Printf("storage thumbnail queue completion failed object_id=%s: %v", job.ObjectID, err)
	}
}
