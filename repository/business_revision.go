package repository

import (
	"context"
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type businessContextKey struct{}

type businessTransaction struct {
	db       *gorm.DB
	userID   string
	resource string
	revision int64
}

type RevisionConflictError struct {
	Resource        string `json:"resource"`
	CurrentRevision int64  `json:"currentRevision"`
	Deleted         bool   `json:"deleted,omitempty"`
}

func (e *RevisionConflictError) Error() string { return "业务数据已在其他设备更新，请重新加载后再操作" }
func (e *RevisionConflictError) SafeMessage() string {
	if e.Deleted {
		return "数据已被删除，请保留草稿并重新加载，不能覆盖已删除的数据"
	}
	return e.Error()
}

func DBContext(ctx context.Context) (*gorm.DB, error) {
	if state, ok := ctx.Value(businessContextKey{}).(*businessTransaction); ok {
		return state.db.WithContext(ctx), nil
	}
	db, err := DB()
	if err != nil {
		return nil, err
	}
	return db.WithContext(ctx), nil
}

func BusinessRevisionConflict(ctx context.Context, deleted bool) error {
	state, _ := ctx.Value(businessContextKey{}).(*businessTransaction)
	if state == nil {
		return &RevisionConflictError{Deleted: deleted}
	}
	return &RevisionConflictError{Resource: state.resource, CurrentRevision: state.revision, Deleted: deleted}
}

// BusinessResourceTransaction keeps the version lock until the response snapshot and
// every business/reference write have completed. Public workflows share one version.
func BusinessResourceTransaction(ctx context.Context, userID, resource string, expected *int64, write bool, fn func(context.Context) error) (int64, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return 0, err
	}
	if resource == "workflows" {
		userID = ""
	}
	var revision int64
	err = db.Transaction(func(tx *gorm.DB) error {
		row := model.BusinessRevision{UserID: userID, Resource: resource}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		strength := "SHARE"
		if write {
			strength = "UPDATE"
		}
		if err := tx.Clauses(clause.Locking{Strength: strength}).First(&row, "user_id = ? AND resource = ?", userID, resource).Error; err != nil {
			return err
		}
		revision = row.Revision
		state := &businessTransaction{db: tx, userID: userID, resource: resource, revision: revision}
		transactionCtx := context.WithValue(ctx, businessContextKey{}, state)
		if write && expected != nil && *expected != revision {
			return BusinessRevisionConflict(transactionCtx, false)
		}
		if err := fn(transactionCtx); err != nil {
			return err
		}
		if !write {
			return nil
		}
		if revision == int64(^uint64(0)>>1) {
			return errors.New("业务版本已达到上限")
		}
		revision++
		return tx.Model(&model.BusinessRevision{}).Where("user_id = ? AND resource = ?", userID, resource).Update("revision", revision).Error
	})
	return revision, err
}

// UpdateBusinessResource also versions server-originated writes. HTTP writes already
// hold the resource lock and must not increment the version a second time.
func UpdateBusinessResource(ctx context.Context, userID, resource string, fn func(context.Context) error) error {
	if state, ok := ctx.Value(businessContextKey{}).(*businessTransaction); ok && state.resource == resource && (state.userID == userID || resource == "workflows") {
		return fn(ctx)
	}
	_, err := BusinessResourceTransaction(ctx, userID, resource, nil, true, fn)
	return err
}

func ProtectBusinessSnapshot(ctx context.Context, userID, resource string, previousIDs, nextIDs []string) error {
	db, err := DBContext(ctx)
	if err != nil {
		return err
	}
	nextIDs = uniqueTrimmedValues(nextIDs...)
	if len(nextIDs) > 0 {
		var count int64
		if err := db.Model(&model.BusinessTombstone{}).Where("user_id = ? AND resource = ? AND entity_id IN ?", userID, resource, nextIDs).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return BusinessRevisionConflict(ctx, true)
		}
	}
	live := make(map[string]bool, len(nextIDs))
	for _, id := range nextIDs {
		live[id] = true
	}
	var removed []model.BusinessTombstone
	for _, id := range uniqueTrimmedValues(previousIDs...) {
		if !live[id] {
			removed = append(removed, model.BusinessTombstone{UserID: userID, Resource: resource, EntityID: id})
		}
	}
	if len(removed) == 0 {
		return nil
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&removed).Error
}
