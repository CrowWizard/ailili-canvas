package repository

import (
	"errors"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func TestAgentSkillTombstoneCannotBeResurrected(t *testing.T) {
	db := workflowSkillTestDB(t)
	ctx := workflowSkillTestContext(db, "owner", "skills")
	item := model.AgentSkill{ID: "deleted-skill", OwnerUserID: "owner", Source: model.AgentSkillSourceUser, Name: "original", Content: "instructions", Enabled: true}
	files := []model.AgentSkillFile{{SkillID: item.ID, Path: "guide.txt", Kind: "file", Content: "original file"}}
	if _, err := SaveAgentSkill(ctx, item, files); err != nil {
		t.Fatal(err)
	}
	if err := DeleteAgentSkill(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	items, err := ListAgentSkills(ctx, model.AgentSkillSourceUser, "owner", false)
	if err != nil || len(items) != 0 {
		t.Fatalf("deleted skill visible: %+v, %v", items, err)
	}
	tombstone, found, err := GetAgentSkill(ctx, item.ID)
	if err != nil || !found || !tombstone.DeletedAt.Valid || tombstone.OwnerUserID != "owner" {
		t.Fatalf("ownership tombstone missing: %+v, %v", tombstone, err)
	}
	item.Name = "resurrected"
	_, err = SaveAgentSkill(ctx, item, files)
	var conflict *RevisionConflictError
	if !errors.As(err, &conflict) || !conflict.Deleted || conflict.Resource != "skills" || conflict.CurrentRevision != 7 {
		t.Fatalf("save tombstone error = %v; want deleted revision conflict", err)
	}
	for _, replacement := range []model.AgentSkill{
		{ID: item.ID, Source: model.AgentSkillSourceUser, OwnerUserID: "other"},
		{ID: item.ID, Source: model.AgentSkillSourceSystem},
	} {
		if _, err := SaveAgentSkill(ctx, replacement, files); err == nil || errors.As(err, &conflict) {
			t.Fatalf("foreign/source-mismatched tombstone writable: %v", err)
		}
	}
	var count int64
	if err := db.Model(&model.AgentSkillFile{}).Where("skill_id = ?", item.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("deleted skill files restored: count=%d, %v", count, err)
	}
	// Even a leftover file cannot be read through a deleted parent.
	if err := db.Create(&files[0]).Error; err != nil {
		t.Fatal(err)
	}
	listed, err := ListAgentSkillFiles(ctx, item.ID)
	if err != nil || len(listed) != 0 {
		t.Fatalf("file list exposed tombstoned skill: %+v, %v", listed, err)
	}
	if _, found, err := GetAgentSkillFile(ctx, item.ID, files[0].Path); err != nil || found {
		t.Fatalf("file read exposed tombstoned skill: found=%v, %v", found, err)
	}
}

func TestAgentSkillFileFailureRollsBackSkillAndFiles(t *testing.T) {
	db := workflowSkillTestDB(t)
	ctx := workflowSkillTestContext(db, "owner", "skills")
	item := model.AgentSkill{ID: "atomic-skill", Source: model.AgentSkillSourceUser, OwnerUserID: "owner", Name: "original", Content: "original", Enabled: true}
	original := model.AgentSkillFile{SkillID: item.ID, Path: "original.txt", Kind: "file", Content: "original file"}
	if _, err := SaveAgentSkill(ctx, item, []model.AgentSkillFile{original}); err != nil {
		t.Fatal(err)
	}
	item.Name, item.Content, item.Enabled = "changed", "changed", false
	duplicate := model.AgentSkillFile{SkillID: item.ID, Path: "duplicate.txt", Kind: "file"}
	if _, err := SaveAgentSkill(ctx, item, []model.AgentSkillFile{duplicate, duplicate}); err == nil {
		t.Fatal("duplicate file path accepted")
	}
	stored, found, err := GetAgentSkill(ctx, item.ID)
	if err != nil || !found || stored.Name != "original" || stored.Content != "original" || !stored.Enabled {
		t.Fatalf("failed file write changed parent: %+v, %v", stored, err)
	}
	files, err := ListAgentSkillFiles(ctx, item.ID)
	if err != nil || len(files) != 1 || files[0].Path != original.Path || files[0].Content != original.Content {
		t.Fatalf("failed file write changed attachments: %+v, %v", files, err)
	}
	if _, err := SaveAgentSkill(ctx, item, nil); err != nil {
		t.Fatal(err)
	}
	stored, found, err = GetAgentSkill(ctx, item.ID)
	if err != nil || !found || stored.Enabled {
		t.Fatalf("explicit false value was not saved: %+v, %v", stored, err)
	}
	files, err = ListAgentSkillFiles(ctx, item.ID)
	if err != nil || len(files) != 0 {
		t.Fatalf("explicit empty file list was not saved: %+v, %v", files, err)
	}
}

func TestAgentSkillFilesUseRequestTransaction(t *testing.T) {
	db := workflowSkillTestDB(t)
	rollback := errors.New("rollback request")
	err := db.Transaction(func(tx *gorm.DB) error {
		ctx := workflowSkillTestContext(tx, "owner", "skills")
		item := model.AgentSkill{ID: "request-skill", Source: model.AgentSkillSourceUser, OwnerUserID: "owner", Name: "draft", Content: "instructions"}
		file := model.AgentSkillFile{SkillID: item.ID, Path: "guide.txt", Kind: "file", Content: "transaction file"}
		if _, err := SaveAgentSkill(ctx, item, []model.AgentSkillFile{file}); err != nil {
			return err
		}
		items, err := ListAgentSkills(ctx, model.AgentSkillSourceUser, "owner", false)
		if err != nil {
			return err
		}
		if len(items) != 1 || items[0].ID != item.ID {
			t.Fatal("skill list did not read request transaction")
		}
		files, err := ListAgentSkillFiles(ctx, item.ID)
		if err != nil {
			return err
		}
		if len(files) != 1 || files[0].Content != file.Content {
			t.Fatal("file list did not read request transaction")
		}
		stored, found, err := GetAgentSkillFile(ctx, item.ID, file.Path)
		if err != nil {
			return err
		}
		if !found || stored.Content != file.Content {
			t.Fatal("file read did not read request transaction")
		}
		if err := DeleteAgentSkill(ctx, item.ID); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	var parents, files int64
	if err := db.Unscoped().Model(&model.AgentSkill{}).Count(&parents).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.AgentSkillFile{}).Count(&files).Error; err != nil || parents != 0 || files != 0 {
		t.Fatalf("request rollback leaked records: parents=%d, files=%d, %v", parents, files, err)
	}
}

func TestAgentSkillOwnerAndSourceCannotBeOverwritten(t *testing.T) {
	db := workflowSkillTestDB(t)
	ctx := workflowSkillTestContext(db, "owner", "skills")
	item := model.AgentSkill{ID: "owned-skill", Source: model.AgentSkillSourceUser, OwnerUserID: "owner", Name: "original", Content: "original"}
	if _, err := SaveAgentSkill(ctx, item, nil); err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []model.AgentSkill{
		{ID: item.ID, Source: model.AgentSkillSourceUser, OwnerUserID: "other"},
		{ID: item.ID, Source: model.AgentSkillSourceSystem},
	} {
		if _, err := SaveAgentSkill(ctx, replacement, nil); err == nil {
			t.Fatal("another account/source overwrote the skill")
		}
	}
	items, err := ListAgentSkills(ctx, model.AgentSkillSourceUser, "other", false)
	if err != nil || len(items) != 0 {
		t.Fatalf("personal skill exposed to another account: %+v, %v", items, err)
	}
}

func TestSystemAgentSkillCRUDPreservesEnabledFiltering(t *testing.T) {
	db := workflowSkillTestDB(t)
	ctx := workflowSkillTestContext(db, "", "system-skills")
	for _, item := range []model.AgentSkill{
		{ID: "enabled-system", Source: model.AgentSkillSourceSystem, Name: "enabled", Content: "instructions", Enabled: true},
		{ID: "disabled-system", Source: model.AgentSkillSourceSystem, Name: "disabled", Content: "instructions"},
	} {
		if _, err := SaveAgentSkill(ctx, item, nil); err != nil {
			t.Fatal(err)
		}
	}
	public, err := ListAgentSkills(ctx, model.AgentSkillSourceSystem, "", true)
	if err != nil || len(public) != 1 || public[0].ID != "enabled-system" {
		t.Fatalf("public system list changed enabled filtering: %+v, %v", public, err)
	}
	admin, err := ListAgentSkills(ctx, model.AgentSkillSourceSystem, "", false)
	if err != nil || len(admin) != 2 {
		t.Fatalf("admin system list hid disabled skills: %+v, %v", admin, err)
	}
	if err := DeleteAgentSkill(ctx, "enabled-system"); err != nil {
		t.Fatal(err)
	}
	admin, err = ListAgentSkills(ctx, model.AgentSkillSourceSystem, "", false)
	if err != nil || len(admin) != 1 || admin[0].ID != "disabled-system" {
		t.Fatalf("deleted system skill visible to admin: %+v, %v", admin, err)
	}
}
