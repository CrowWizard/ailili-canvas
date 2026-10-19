package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type generationLogTestStore struct {
	resource string
	table    string
	upsert   func(context.Context, string, string, string, string, string) (string, error)
	remove   func(context.Context, string, []string, string) ([]string, error)
	list     func(context.Context, string) (int, error)
	hasAny   func(context.Context, string) (bool, error)
}

func generationLogTestStores() []generationLogTestStore {
	return []generationLogTestStore{
		{
			resource: "video-history", table: "video_generation_logs",
			upsert: func(ctx context.Context, userID, id, taskID, mediaID, payload string) (string, error) {
				logs := []model.VideoGenerationLog{{ID: id, TaskID: taskID, VideoID: mediaID, PayloadJSON: payload}}
				err := UpsertVideoGenerationLogs(ctx, userID, logs)
				return logs[0].ID, err
			},
			remove: SoftDeleteVideoGenerationLogs,
			list: func(ctx context.Context, userID string) (int, error) {
				logs, err := ListVideoGenerationLogs(ctx, userID, 100)
				return len(logs), err
			},
			hasAny: HasAnyVideoGenerationLog,
		},
		{
			resource: "image-history", table: "image_generation_logs",
			upsert: func(ctx context.Context, userID, id, taskID, mediaID, payload string) (string, error) {
				logs := []model.ImageGenerationLog{{ID: id, TaskID: taskID, ImageID: mediaID, PayloadJSON: payload}}
				err := UpsertImageGenerationLogs(ctx, userID, logs)
				return logs[0].ID, err
			},
			remove: SoftDeleteImageGenerationLogs,
			list: func(ctx context.Context, userID string) (int, error) {
				logs, err := ListImageGenerationLogs(ctx, userID, 100)
				return len(logs), err
			},
			hasAny: HasAnyImageGenerationLog,
		},
	}
}

func generationLogTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.VideoGenerationLog{}, &model.ImageGenerationLog{}, &model.BusinessRevision{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func generationLogTestContext(db *gorm.DB, userID, resource string) context.Context {
	return context.WithValue(context.Background(), businessContextKey{}, &businessTransaction{
		db: db, userID: userID, resource: resource, revision: 17,
	})
}

func TestGenerationLogPermanentTombstoneProtectsEveryIdentity(t *testing.T) {
	db := generationLogTestDB(t)
	for _, store := range generationLogTestStores() {
		t.Run(store.resource, func(t *testing.T) {
			userID := uuid.NewString()
			ctx := generationLogTestContext(db, userID, store.resource)
			id, taskID, mediaID := uuid.NewString(), uuid.NewString(), uuid.NewString()
			if _, err := store.upsert(ctx, userID, id, taskID, mediaID, `{"id":"original"}`); err != nil {
				t.Fatal(err)
			}
			const deletedAt = "2000-01-01T00:00:00Z"
			ids, err := store.remove(ctx, userID, []string{" " + taskID + " ", taskID, ""}, deletedAt)
			if err != nil || len(ids) != 1 || ids[0] != id {
				t.Fatalf("delete did not return canonical reference ID: %v %v", ids, err)
			}
			if count, err := store.list(ctx, userID); err != nil || count != 0 {
				t.Fatalf("tombstone appeared in live snapshot: count=%d err=%v", count, err)
			}
			if found, err := store.hasAny(ctx, userID); err != nil || !found {
				t.Fatalf("old tombstone identity was lost: found=%v err=%v", found, err)
			}
			for _, identity := range []string{id, taskID, mediaID} {
				for column := range 3 {
					values := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
					values[column] = identity
					_, err := store.upsert(ctx, userID, values[0], values[1], values[2], `{"resurrected":true}`)
					var conflict *RevisionConflictError
					if !errors.As(err, &conflict) || !conflict.Deleted || conflict.Resource != store.resource || conflict.CurrentRevision != 17 {
						t.Fatalf("identity %q in column %d was not rejected as deleted: %v", identity, column, err)
					}
				}
			}
			var preserved struct {
				DeletedAt   string
				PayloadJSON string
			}
			if err := db.Table(store.table).Where("id = ?", id).Take(&preserved).Error; err != nil {
				t.Fatal(err)
			}
			if preserved.DeletedAt != deletedAt || preserved.PayloadJSON != "" {
				t.Fatalf("tombstone was modified: %+v", preserved)
			}
			otherUser := uuid.NewString()
			if _, err := store.upsert(ctx, otherUser, uuid.NewString(), taskID, mediaID, `{"otherAccount":true}`); err != nil {
				t.Fatalf("another account's identity was incorrectly blocked: %v", err)
			}
		})
	}
}

func TestGenerationLogCanonicalIDsAndAccountIsolation(t *testing.T) {
	db := generationLogTestDB(t)
	for _, store := range generationLogTestStores() {
		t.Run(store.resource, func(t *testing.T) {
			userID := uuid.NewString()
			ctx := generationLogTestContext(db, userID, store.resource)
			id, taskID, mediaID := uuid.NewString(), uuid.NewString(), uuid.NewString()
			if _, err := store.upsert(ctx, userID, id, taskID, mediaID, `{"version":1}`); err != nil {
				t.Fatal(err)
			}
			canonicalID, err := store.upsert(ctx, userID, uuid.NewString(), taskID, mediaID, `{"version":2}`)
			if err != nil || canonicalID != id {
				t.Fatalf("task alias did not preserve storage reference ID: %q %v", canonicalID, err)
			}
			canonicalID, err = store.upsert(ctx, userID, uuid.NewString(), "", mediaID, `{"version":3}`)
			if err != nil || canonicalID != id {
				t.Fatalf("media alias did not preserve storage reference ID: %q %v", canonicalID, err)
			}
			otherUser := uuid.NewString()
			if _, err := store.upsert(ctx, otherUser, id, "", "", `{"unauthorized":true}`); err == nil {
				t.Fatal("another account overwrote an existing primary key")
			}
			var saved struct {
				UserID      string
				PayloadJSON string
			}
			if err := db.Table(store.table).Where("id = ?", id).Take(&saved).Error; err != nil {
				t.Fatal(err)
			}
			if saved.UserID != userID || saved.PayloadJSON != `{"version":3}` {
				t.Fatalf("account ownership or payload changed: %+v", saved)
			}
			ids, err := store.remove(ctx, otherUser, []string{mediaID}, "2026-10-19T00:00:00Z")
			if err != nil || len(ids) != 0 {
				t.Fatalf("another account deleted a record: %v %v", ids, err)
			}
			ids, err = store.remove(ctx, userID, []string{mediaID}, "2026-10-19T00:00:00Z")
			if err != nil || len(ids) != 1 || ids[0] != id {
				t.Fatalf("media deletion lost canonical reference ID: %v %v", ids, err)
			}
		})
	}
}

func TestGenerationLogConflictRollsBackEarlierWrites(t *testing.T) {
	db := generationLogTestDB(t)
	for _, store := range generationLogTestStores() {
		t.Run(store.resource, func(t *testing.T) {
			userID := uuid.NewString()
			ctx := generationLogTestContext(db, userID, store.resource)
			deletedID, taskID := uuid.NewString(), uuid.NewString()
			if _, err := store.upsert(ctx, userID, deletedID, taskID, "", `{"deleted":true}`); err != nil {
				t.Fatal(err)
			}
			if _, err := store.remove(ctx, userID, []string{deletedID}, "2000-01-01T00:00:00Z"); err != nil {
				t.Fatal(err)
			}
			freshID := uuid.NewString()
			err := db.Transaction(func(tx *gorm.DB) error {
				txCtx := generationLogTestContext(tx, userID, store.resource)
				if _, err := store.upsert(txCtx, userID, freshID, "", "", `{"fresh":true}`); err != nil {
					return err
				}
				if count, err := store.list(txCtx, userID); err != nil || count != 1 {
					t.Fatalf("read did not share the mutation transaction: count=%d err=%v", count, err)
				}
				_, err := store.upsert(txCtx, userID, uuid.NewString(), taskID, "", `{"stale":true}`)
				return err
			})
			var conflict *RevisionConflictError
			if !errors.As(err, &conflict) || !conflict.Deleted {
				t.Fatalf("expected deleted conflict: %v", err)
			}
			var count int64
			if err := db.Table(store.table).Where("id = ?", freshID).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("earlier write escaped rollback: count=%d err=%v", count, err)
			}
			canceledCtx, cancel := context.WithCancel(ctx)
			cancel()
			if _, err := store.upsert(canceledCtx, userID, uuid.NewString(), "", "", `{}`); !errors.Is(err, context.Canceled) {
				t.Fatalf("tombstone lookup failure was swallowed: %v", err)
			}
		})
	}
}

func TestVideoGenerationBackfillReadsCurrentTransactionRecord(t *testing.T) {
	db := generationLogTestDB(t)
	userID := uuid.NewString()
	ctx := generationLogTestContext(db, userID, "video-history")
	id := uuid.NewString()
	logs := []model.VideoGenerationLog{{ID: id, PayloadJSON: `{"version":1}`}}
	if err := UpsertVideoGenerationLogs(ctx, userID, logs); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback")
	err := db.Transaction(func(tx *gorm.DB) error {
		txCtx := generationLogTestContext(tx, userID, "video-history")
		logs[0].PayloadJSON = `{"version":2}`
		if err := UpsertVideoGenerationLogs(txCtx, userID, logs); err != nil {
			return err
		}
		current, err := GetVideoGenerationLog(txCtx, userID, id)
		if err != nil || current.PayloadJSON != `{"version":2}` {
			t.Fatalf("backfill did not read transaction's current payload: %+v %v", current, err)
		}
		if _, err := GetVideoGenerationLog(txCtx, uuid.NewString(), id); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("backfill read another account's record: %v", err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	current, err := GetVideoGenerationLog(ctx, userID, id)
	if err != nil || current.PayloadJSON != `{"version":1}` {
		t.Fatalf("backfill write escaped rollback: %+v %v", current, err)
	}
}

func TestGenerationLogBackgroundMutationVersionsSameSnapshot(t *testing.T) {
	db := generationLogTestDB(t)
	for _, store := range generationLogTestStores() {
		t.Run(store.resource, func(t *testing.T) {
			userID := uuid.NewString()
			// Supply the isolated DB without pretending the resource lock is held.
			ctx := generationLogTestContext(db, userID, "test-db")
			var count int
			revision, err := BusinessResourceTransaction(ctx, userID, store.resource, nil, false, func(ctx context.Context) error {
				var err error
				count, err = store.list(ctx, userID)
				return err
			})
			if err != nil || revision != 0 || count != 0 {
				t.Fatalf("initial snapshot: revision=%d count=%d err=%v", revision, count, err)
			}
			staleRevision := revision
			if err := UpdateBusinessResource(ctx, userID, store.resource, func(ctx context.Context) error {
				_, err := store.upsert(ctx, userID, uuid.NewString(), "", "", `{"background":true}`)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			revision, err = BusinessResourceTransaction(ctx, userID, store.resource, nil, false, func(ctx context.Context) error {
				var err error
				count, err = store.list(ctx, userID)
				return err
			})
			if err != nil || revision != 1 || count != 1 {
				t.Fatalf("background write snapshot: revision=%d count=%d err=%v", revision, count, err)
			}
			called := false
			_, err = BusinessResourceTransaction(ctx, userID, store.resource, &staleRevision, true, func(context.Context) error {
				called = true
				return nil
			})
			var conflict *RevisionConflictError
			if !errors.As(err, &conflict) || conflict.CurrentRevision != 1 || called {
				t.Fatalf("stale client write was not rejected before mutation: called=%v err=%v", called, err)
			}
			revision, err = BusinessResourceTransaction(ctx, userID, store.resource, &revision, true, func(ctx context.Context) error {
				return UpdateBusinessResource(ctx, userID, store.resource, func(ctx context.Context) error {
					_, err := store.upsert(ctx, userID, uuid.NewString(), "", "", `{"http":true}`)
					return err
				})
			})
			if err != nil || revision != 2 {
				t.Fatalf("HTTP mutation nested background helper bumped more than once: revision=%d err=%v", revision, err)
			}
		})
	}
}
