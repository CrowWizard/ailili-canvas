package repository

import (
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BillingAdminDetails is a read projection; it is never migrated or persisted.
type BillingAdminDetails struct {
	model.BillingCharge
	UserDisplayName string `json:"userDisplayName"`
}

func BillingDetailsByIDs(ids []string) ([]BillingAdminDetails, []model.VideoTask, error) {
	db, err := DB()
	if err != nil {
		return nil, nil, err
	}
	return billingDetailsByIDs(db, ids)
}

func billingDetailsByIDs(db *gorm.DB, ids []string) ([]BillingAdminDetails, []model.VideoTask, error) {
	bills := make([]BillingAdminDetails, 0)
	tasks := make([]model.VideoTask, 0)
	if len(ids) == 0 {
		return bills, tasks, nil
	}
	err := db.Model(&model.BillingCharge{}).Select("billing_charges.*, COALESCE(NULLIF(TRIM(users.display_name), ''), users.username, '') AS user_display_name").
		Joins("LEFT JOIN users ON users.id = billing_charges.user_id").Where("billing_charges.id IN ?", ids).Find(&bills).Error
	if err != nil {
		return nil, nil, err
	}
	err = db.Select("id", "user_id", "billing_id", "model", "status", "provider_status", "progress", "video_url", "storage_key", "upstream_task_id", "upstream_video_id", "updated_at").Where("billing_id IN ?", ids).Order("created_at DESC, id DESC").Find(&tasks).Error
	return bills, tasks, err
}

// RefundAdminBillingCharge applies the same ledger transition, but only permits
// video refunds after every linked provider task has definitively failed.
func RefundAdminBillingCharge(id, reason, updatedAt string) (model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return model.BillingCharge{}, err
	}
	return refundAdminBillingCharge(db, id, reason, updatedAt)
}

func refundAdminBillingCharge(db *gorm.DB, id, reason, updatedAt string) (model.BillingCharge, error) {
	return updateBillingCharge(db, id, func(tx *gorm.DB, user *model.User, charge *model.BillingCharge) error {
		if charge.Status == model.BillingSettled {
			return ErrBillingAlreadySettled
		}
		if charge.Status == model.BillingRefunded {
			return nil
		}
		if charge.Type == model.AIModelTypeVideo {
			var tasks []model.VideoTask
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("billing_id = ?", charge.ID).Find(&tasks).Error; err != nil {
				return err
			}
			if !AdminVideoRefundAllowed(*charge, tasks) {
				return ErrBillingVideoRefundUnsafe
			}
		}
		return applyBillingRefund(tx, user, charge, reason, updatedAt)
	})
}

func AdminVideoRefundAllowed(charge model.BillingCharge, tasks []model.VideoTask) bool {
	if len(tasks) == 0 {
		return false
	}
	for _, task := range tasks {
		if task.BillingID != charge.ID || task.UserID != charge.UserID || task.VideoURL != "" || task.StorageKey != "" {
			return false
		}
		outcome := strings.TrimSpace(task.ProviderStatus)
		if outcome == "" {
			outcome = strings.TrimSpace(task.Status)
		}
		switch strings.ToLower(outcome) {
		case "failed", "failure", "fail", "error", "cancelled", "canceled":
		default:
			return false
		}
	}
	return true
}
