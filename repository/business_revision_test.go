package repository

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func businessTestContext(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.BusinessRevision{}, &model.BusinessTombstone{}, &model.UserConfig{}, &model.StorageObjectRef{}, &model.AIModel{}, &model.UserAIModel{}); err != nil {
		t.Fatal(err)
	}
	return context.WithValue(context.Background(), businessContextKey{}, &businessTransaction{db: db}), db
}

func TestBusinessRevisionConcurrentCASAndSnapshot(t *testing.T) {
	ctx, _ := businessTestContext(t)
	const userID = "account-1"
	zero := int64(0)
	var accepted atomic.Int32
	var callbacks atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			revision, err := BusinessResourceTransaction(ctx, userID, "assets", &zero, true, func(txCtx context.Context) error {
				callbacks.Add(1)
				_, err := SaveUserConfig(txCtx, model.UserConfig{UserID: userID, AssetData: `{"assets":[{"id":"confirmed"}]}`}, []string{"asset_data"})
				return err
			})
			if err == nil {
				accepted.Add(1)
				if revision != 1 {
					t.Errorf("successful revision = %d", revision)
				}
				return
			}
			var conflict *RevisionConflictError
			if !errors.As(err, &conflict) || conflict.Resource != "assets" || conflict.CurrentRevision != 1 {
				t.Errorf("unexpected CAS failure: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if accepted.Load() != 1 || callbacks.Load() != 1 {
		t.Fatalf("accepted=%d callbacks=%d; want one each", accepted.Load(), callbacks.Load())
	}
	revision, err := BusinessResourceTransaction(ctx, userID, "assets", nil, false, func(txCtx context.Context) error {
		config, found, err := GetUserConfig(txCtx, userID)
		if err != nil || !found || config.AssetData != `{"assets":[{"id":"confirmed"}]}` {
			t.Fatalf("snapshot = %+v, %v, %v", config, found, err)
		}
		return nil
	})
	if err != nil || revision != 1 {
		t.Fatalf("snapshot revision=%d err=%v", revision, err)
	}
}

func TestBusinessResourcesDoNotOverwriteOtherUserConfigFields(t *testing.T) {
	ctx, _ := businessTestContext(t)
	zero := int64(0)
	var wg sync.WaitGroup
	for _, item := range []struct {
		resource string
		field string
		config model.UserConfig
	}{
		{"assets", "asset_data", model.UserConfig{UserID: "account-1", AssetData: `{"assets":[{"id":"a"}]}`}},
		{"image-history", "image_history", model.UserConfig{UserID: "account-1", ImageHistory: `{"categories":[{"id":"c"}]}`}},
		{"config", "model_config", model.UserConfig{UserID: "account-1", ModelConfig: `{"syncEnabled":true}`}},
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := BusinessResourceTransaction(ctx, "account-1", item.resource, &zero, true, func(txCtx context.Context) error {
				_, err := SaveUserConfig(txCtx, item.config, []string{item.field})
				return err
			})
			if err != nil {
				t.Errorf("%s write: %v", item.resource, err)
			}
		}()
	}
	wg.Wait()
	config, found, err := GetUserConfig(ctx, "account-1")
	if err != nil || !found || config.AssetData == "" || config.ImageHistory == "" || config.ModelConfig == "" {
		t.Fatalf("cross-resource data lost: %+v found=%v err=%v", config, found, err)
	}
}

func TestBusinessFailedWriteRollsBackDataDefaultsReferencesAndRevision(t *testing.T) {
	ctx, db := businessTestContext(t)
	zero := int64(0)
	failure := errors.New("business handler returned code 1")
	_, err := BusinessResourceTransaction(ctx, "account-1", "config", &zero, true, func(txCtx context.Context) error {
		if _, err := SaveUserConfig(txCtx, model.UserConfig{UserID: "account-1", ModelConfig: "unconfirmed"}, []string{"model_config"}); err != nil {
			return err
		}
		if err := SetUserAIModelDefault(txCtx, model.UserAIModel{ID: "preference-1", UserID: "account-1", AIModelID: "model-1", IsDefaultText: true}, model.AIModelTypeText); err != nil {
			return err
		}
		tx, err := DBContext(txCtx)
		if err != nil {
			return err
		}
		if err := tx.Create(&model.StorageObjectRef{ObjectID: "object-1", RefType: model.StorageRefAsset, RefID: "asset-1", UserID: "account-1"}).Error; err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	for _, table := range []any{&model.UserConfig{}, &model.UserAIModel{}, &model.StorageObjectRef{}, &model.BusinessRevision{}} {
		var count int64
		if err := db.Model(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("failed write persisted %T: count=%d err=%v", table, count, err)
		}
	}
}

func TestBusinessSnapshotDeletionIsPermanentAndAccountScoped(t *testing.T) {
	ctx, _ := businessTestContext(t)
	zero, one := int64(0), int64(1)
	_, err := BusinessResourceTransaction(ctx, "account-1", "assets", &zero, true, func(txCtx context.Context) error {
		return ProtectBusinessSnapshot(txCtx, "account-1", "assets", []string{"deleted-asset"}, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = BusinessResourceTransaction(ctx, "account-1", "assets", &one, true, func(txCtx context.Context) error {
		return ProtectBusinessSnapshot(txCtx, "account-1", "assets", nil, []string{"deleted-asset"})
	})
	var conflict *RevisionConflictError
	if !errors.As(err, &conflict) || !conflict.Deleted || conflict.CurrentRevision != 1 {
		t.Fatalf("latest revision resurrected deleted identity: %v", err)
	}
	revision, err := BusinessResourceTransaction(ctx, "account-2", "assets", &zero, true, func(txCtx context.Context) error {
		return ProtectBusinessSnapshot(txCtx, "account-2", "assets", nil, []string{"deleted-asset"})
	})
	if err != nil || revision != 1 {
		t.Fatalf("other account blocked: revision=%d err=%v", revision, err)
	}
}

func TestPublicWorkflowRevisionIsSharedAcrossAccounts(t *testing.T) {
	ctx, _ := businessTestContext(t)
	zero := int64(0)
	if _, err := BusinessResourceTransaction(ctx, "account-1", "workflows", &zero, true, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	_, err := BusinessResourceTransaction(ctx, "account-2", "workflows", &zero, true, func(context.Context) error {
		t.Fatal("stale public workflow callback executed")
		return nil
	})
	var conflict *RevisionConflictError
	if !errors.As(err, &conflict) || conflict.CurrentRevision != 1 || conflict.Resource != "workflows" {
		t.Fatalf("public workflow revision was not shared: %v", err)
	}
}
