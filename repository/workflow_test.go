package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func workflowSkillTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.CreativeWorkflow{}, &model.AgentSkill{}, &model.AgentSkillFile{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func workflowSkillTestContext(db *gorm.DB, owner, resource string) context.Context {
	return context.WithValue(context.Background(), businessContextKey{}, &businessTransaction{
		db: db, userID: owner, resource: resource, revision: 7,
	})
}

func TestCreativeWorkflowTombstoneCannotBeResurrected(t *testing.T) {
	db := workflowSkillTestDB(t)
	ctx := workflowSkillTestContext(db, "", "workflows")
	item := model.CreativeWorkflow{ID: "deleted-workflow", OwnerUserID: "owner", Scope: "public", Name: "original"}
	if _, err := SaveCreativeWorkflow(ctx, item); err != nil {
		t.Fatal(err)
	}
	if err := DeleteCreativeWorkflow(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	for _, viewer := range []string{"owner", "other"} {
		items, err := ListCreativeWorkflows(ctx, viewer)
		if err != nil || len(items) != 0 {
			t.Fatalf("deleted workflow visible to %s: %+v, %v", viewer, items, err)
		}
	}
	tombstone, found, err := GetCreativeWorkflow(ctx, item.ID)
	if err != nil || !found || !tombstone.DeletedAt.Valid || tombstone.OwnerUserID != item.OwnerUserID {
		t.Fatalf("permanent ownership tombstone missing: %+v, %v", tombstone, err)
	}
	item.Name = "resurrected"
	_, err = SaveCreativeWorkflow(ctx, item)
	var conflict *RevisionConflictError
	if !errors.As(err, &conflict) || !conflict.Deleted || conflict.Resource != "workflows" || conflict.CurrentRevision != 7 {
		t.Fatalf("save tombstone error = %v; want deleted revision conflict", err)
	}
	item.OwnerUserID = "other"
	if _, err := SaveCreativeWorkflow(ctx, item); err == nil || errors.As(err, &conflict) {
		t.Fatalf("other owner must receive authorization error, got %v", err)
	}
	var stored model.CreativeWorkflow
	if err := db.Unscoped().First(&stored, "id = ?", item.ID).Error; err != nil || !stored.DeletedAt.Valid || stored.Name != "original" || stored.OwnerUserID != "owner" {
		t.Fatalf("tombstone was changed: %+v, %v", stored, err)
	}
}

func TestCreativeWorkflowUsesRequestTransactionForReadsAndWrites(t *testing.T) {
	db := workflowSkillTestDB(t)
	rollback := errors.New("rollback request")
	err := db.Transaction(func(tx *gorm.DB) error {
		ctx := workflowSkillTestContext(tx, "", "workflows")
		item := model.CreativeWorkflow{ID: "transaction-workflow", OwnerUserID: "owner", Scope: "private", Name: "draft"}
		if _, err := SaveCreativeWorkflow(ctx, item); err != nil {
			return err
		}
		items, err := ListCreativeWorkflows(ctx, "owner")
		if err != nil {
			return err
		}
		if len(items) != 1 || items[0].Name != item.Name {
			t.Fatalf("list did not read its request transaction: %+v", items)
		}
		if err := DeleteCreativeWorkflow(ctx, item.ID); err != nil {
			return err
		}
		item, found, err := GetCreativeWorkflow(ctx, item.ID)
		if err != nil {
			return err
		}
		if !found || !item.DeletedAt.Valid {
			t.Fatal("delete did not use request transaction")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	var count int64
	if err := db.Unscoped().Model(&model.CreativeWorkflow{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("request rollback leaked workflow/tombstone: count=%d, %v", count, err)
	}
}

func TestCreativeWorkflowOwnerCannotBeOverwritten(t *testing.T) {
	db := workflowSkillTestDB(t)
	ctx := workflowSkillTestContext(db, "", "workflows")
	item := model.CreativeWorkflow{ID: "owned-workflow", OwnerUserID: "owner", Scope: "private", Name: "original"}
	if _, err := SaveCreativeWorkflow(ctx, item); err != nil {
		t.Fatal(err)
	}
	item.OwnerUserID, item.Name = "other", "stolen"
	if _, err := SaveCreativeWorkflow(ctx, item); err == nil {
		t.Fatal("another account overwrote the workflow")
	}
	items, err := ListCreativeWorkflows(ctx, "other")
	if err != nil || len(items) != 0 {
		t.Fatalf("private workflow exposed to another account: %+v, %v", items, err)
	}
}
