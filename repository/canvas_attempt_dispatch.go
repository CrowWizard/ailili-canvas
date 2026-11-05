package repository

import (
	"errors"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrCanvasAttemptDispatched = errors.New("生成请求已经进入派发，不能重复执行")

func ClaimCanvasAttemptDispatch(scope CanvasGraphScope, id, billingID, at string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	return claimCanvasAttemptDispatch(db, scope, id, billingID, at)
}

// 派发标记与账单绑定同事务提交；标记后崩溃只允许核对，不自动重发。
func claimCanvasAttemptDispatch(db *gorm.DB, scope CanvasGraphScope, id, billingID, at string) (bool, error) {
	if scope.UserID == "" || scope.ProjectID == "" || id == "" || billingID == "" || at == "" {
		return false, errors.New("生成派发参数无效")
	}
	allowed := false
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := lockCanvasProject(tx, scope.UserID, scope.ProjectID); err != nil {
			return err
		}
		if _, err := canvasGraphProject(tx, scope); err != nil {
			return err
		}
		var attempt model.CanvasGenerationAttempt
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(
			"id = ? AND user_id = ? AND project_id = ?", id, scope.UserID, scope.ProjectID).
			First(&attempt).Error; err != nil {
			return err
		}
		if attempt.DispatchStartedAt != "" {
			return ErrCanvasAttemptDispatched
		}
		if attempt.Status != "queued" && attempt.Status != "processing" {
			return ErrCanvasAttemptDispatched
		}
		if attempt.BillingID != "" && attempt.BillingID != billingID {
			return errors.New("生成尝试不能更换账单")
		}
		var node model.CanvasNode
		err := tx.Where("user_id = ? AND project_id = ? AND id = ? AND deleted_at = ''",
			scope.UserID, scope.ProjectID, attempt.NodeID).First(&node).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		cancelled := attempt.CancelRequestedAt != "" || attempt.SupersededByID != "" ||
			errors.Is(err, gorm.ErrRecordNotFound) || node.CurrentAttemptID != id
		updates := map[string]any{"billing_id": billingID, "updated_at": at}
		if cancelled {
			updates["status"], updates["completed_at"] = "cancelled", at
		} else {
			updates["status"], updates["dispatch_started_at"] = "processing", at
		}
		if err := tx.Model(&attempt).Updates(updates).Error; err != nil {
			return err
		}
		if err := advanceCanvasRuntimeRevision(tx, scope); err != nil {
			return err
		}
		allowed = !cancelled
		return nil
	})
	return allowed, err
}
