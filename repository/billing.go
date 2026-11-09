package repository

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrBillingUserNotFound        = errors.New("billing user not found")
	ErrBillingNotFound            = errors.New("billing charge not found")
	ErrBillingInsufficientCredits = errors.New("insufficient available credits")
	ErrBillingAwaitingPayment     = errors.New("billing charge awaits payment")
	ErrBillingTooYoung            = errors.New("billing charge must be at least one hour old")
	ErrBillingBalanceBelowFrozen  = errors.New("balance cannot be below frozen credits")
	ErrBillingInvariant           = errors.New("invalid billing balance state")
	ErrBillingAlreadySettled      = errors.New("settled billing cannot be refunded as a reservation")
	ErrBillingVideoRefundUnsafe   = errors.New("video outcome does not permit refund")
)

// ReserveBillingCharge serializes reservations, finalizations and adjustments on
// the user row. Credits is the total balance; freezing never debits that balance.
func ReserveBillingCharge(charge model.BillingCharge) (model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return charge, err
	}
	return reserveBillingCharge(db, charge)
}

func reserveBillingCharge(db *gorm.DB, charge model.BillingCharge) (model.BillingCharge, error) {
	err := db.Transaction(func(tx *gorm.DB) error {
		user, err := lockBillingUser(tx, charge.UserID)
		if err != nil {
			return err
		}
		if !validBillingBalance(user) || charge.ReservedCredits < 0 {
			return ErrBillingInvariant
		}
		var pending int64
		if err := tx.Model(&model.BillingCharge{}).
			Where("user_id = ? AND status = ?", user.ID, model.BillingAwaitingPayment).
			Count(&pending).Error; err != nil {
			return err
		}
		if pending > 0 {
			return ErrBillingAwaitingPayment
		}
		if charge.ReservedCredits > user.Credits-user.FrozenCredits {
			return ErrBillingInsufficientCredits
		}
		charge.Status = model.BillingReserved
		charge.ActualCredits = 0
		charge.UsageJSON = ""
		user.FrozenCredits += charge.ReservedCredits
		if err := tx.Create(&charge).Error; err != nil {
			return err
		}
		if err := saveBillingBalance(tx, user, charge.UpdatedAt); err != nil {
			return err
		}
		return createBillingLog(tx, user, charge, model.CreditLogTypeAIFreeze, 0,
			charge.ReservedCredits, "模型调用预授权冻结", charge.CreatedAt)
	})
	return charge, err
}

func GetBillingCharge(id string) (model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return model.BillingCharge{}, err
	}
	var charge model.BillingCharge
	err = db.First(&charge, "id = ?", strings.TrimSpace(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrBillingNotFound
	}
	return charge, err
}

func ListBillingCharges(q model.Query, status string, userID string) ([]model.BillingCharge, int64, error) {
	db, err := DB()
	if err != nil {
		return nil, 0, err
	}
	return listBillingCharges(db, q, status, userID)
}

func listBillingCharges(db *gorm.DB, q model.Query, status string, userID string) ([]model.BillingCharge, int64, error) {
	q.Normalize()
	tx := db.Model(&model.BillingCharge{})
	if userID != "" {
		tx = tx.Where("user_id = ?", userID)
	}
	if status == "frozen" {
		tx = tx.Where("status IN ?", []model.BillingStatus{model.BillingReserved, model.BillingAwaitingUsage, model.BillingAwaitingPayment})
	} else if status != "" {
		tx = tx.Where("status = ?", status)
	}
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("(id LIKE ? OR user_id LIKE ? OR model LIKE ? OR reason LIKE ? OR user_id IN (SELECT id FROM users WHERE display_name LIKE ? OR username LIKE ?))", like, like, like, like, like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := make([]model.BillingCharge, 0)
	err := tx.Order("created_at DESC, id DESC").Offset(q.Offset()).Limit(q.PageSize).Find(&items).Error
	return items, total, err
}

// SettleBillingCharge commits known usage even when the balance cannot pay it.
// In that case the reservation remains frozen and the returned status is
// awaiting_payment. Repeated callbacks on terminal rows make no monetary changes.
func SettleBillingCharge(id, usageJSON string, actualCredits int, reason, updatedAt string) (model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return model.BillingCharge{}, err
	}
	return settleBillingCharge(db, id, usageJSON, actualCredits, reason, updatedAt)
}

func settleBillingCharge(db *gorm.DB, id, usageJSON string, actualCredits int, reason, updatedAt string) (model.BillingCharge, error) {
	return updateBillingCharge(db, id, func(tx *gorm.DB, user *model.User, charge *model.BillingCharge) error {
		if billingTerminal(charge.Status) {
			return nil
		}
		if actualCredits < 0 || !validBillingReservation(*user, *charge) {
			return ErrBillingInvariant
		}
		// Once actual usage is known, automatic duplicates cannot replace the due
		// amount. Administrative reconciliation may explicitly supply a reason.
		if charge.Status == model.BillingAwaitingPayment && reason == "" {
			usageJSON = charge.UsageJSON
			actualCredits = charge.ActualCredits
		}
		charge.UsageJSON = usageJSON
		charge.ActualCredits = actualCredits
		charge.UpdatedAt = updatedAt
		if actualCredits > user.Credits-(user.FrozenCredits-charge.ReservedCredits) {
			charge.Status = model.BillingAwaitingPayment
			charge.Reason = "实际费用超出可用余额，请补足余额后由管理员结算"
			if reason != "" {
				charge.Reason = reason
			}
			return tx.Save(charge).Error
		}
		user.FrozenCredits -= charge.ReservedCredits
		user.Credits -= actualCredits
		charge.Status = model.BillingSettled
		charge.Reason = reason
		if err := saveBillingBalance(tx, *user, updatedAt); err != nil {
			return err
		}
		if err := tx.Save(charge).Error; err != nil {
			return err
		}
		return createBillingLog(tx, *user, *charge, model.CreditLogTypeAISettle,
			actualCredits, -charge.ReservedCredits, fmt.Sprintf("模型调用结算，最终花费 %d 点", actualCredits), updatedAt)
	})
}

func RefundBillingCharge(id, reason, updatedAt string) (model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return model.BillingCharge{}, err
	}
	return refundBillingCharge(db, id, reason, updatedAt)
}

func refundBillingCharge(db *gorm.DB, id, reason, updatedAt string) (model.BillingCharge, error) {
	return updateBillingCharge(db, id, func(tx *gorm.DB, user *model.User, charge *model.BillingCharge) error {
		if billingTerminal(charge.Status) {
			return nil
		}
		return applyBillingRefund(tx, user, charge, reason, updatedAt)
	})
}

func ManualUnfreezeBillingCharge(id, updatedAt, reason string) (model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return model.BillingCharge{}, err
	}
	return manualUnfreezeBillingCharge(db, id, updatedAt, reason)
}

func manualUnfreezeBillingCharge(db *gorm.DB, id, updatedAt, reason string) (model.BillingCharge, error) {
	return updateBillingCharge(db, id, func(tx *gorm.DB, user *model.User, charge *model.BillingCharge) error {
		if charge.Status != model.BillingReserved && charge.Status != model.BillingAwaitingUsage {
			return ErrBillingAlreadySettled
		}
		createdAt, err := parseBillingTimestamp(charge.CreatedAt)
		if err != nil || time.Since(createdAt) < time.Hour {
			return ErrBillingTooYoung
		}
		if strings.TrimSpace(reason) == "" {
			return errors.New("manual unfreeze reason is required")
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
		if !validBillingReservation(*user, *charge) {
			return ErrBillingInvariant
		}
		user.FrozenCredits -= charge.ReservedCredits
		charge.Status = model.BillingRefunded
		charge.Reason = fmt.Sprintf("管理员手动解除冻结：%s", strings.TrimSpace(reason))
		charge.UpdatedAt = updatedAt
		if err := saveBillingBalance(tx, *user, updatedAt); err != nil {
			return err
		}
		if err := tx.Save(charge).Error; err != nil {
			return err
		}
		return createBillingLog(tx, *user, *charge, model.CreditLogTypeManualUnfreeze, 0, -charge.ReservedCredits, "手动解除："+strings.TrimSpace(reason), updatedAt)
	})
}

func parseBillingTimestamp(value string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if timestamp, err := time.Parse(layout, value); err == nil {
			return timestamp, nil
		}
	}
	return time.Time{}, errors.New("invalid billing timestamp")
}

func applyBillingRefund(tx *gorm.DB, user *model.User, charge *model.BillingCharge, reason, updatedAt string) error {
	if !validBillingReservation(*user, *charge) {
		return ErrBillingInvariant
	}
	user.FrozenCredits -= charge.ReservedCredits
	charge.Status = model.BillingRefunded
	charge.Reason = reason
	charge.UpdatedAt = updatedAt
	if err := saveBillingBalance(tx, *user, updatedAt); err != nil {
		return err
	}
	if err := tx.Save(charge).Error; err != nil {
		return err
	}
	// Reservations never debit Credits: release frozen funds without minting balance.
	return createBillingLog(tx, *user, *charge, model.CreditLogTypeAIRefund, 0,
		-charge.ReservedCredits, "模型调用退款解除冻结", updatedAt)
}

func HoldBillingCharge(id, reason, updatedAt, usageJSON string) (model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return model.BillingCharge{}, err
	}
	return holdBillingCharge(db, id, reason, updatedAt, usageJSON)
}

func holdBillingCharge(db *gorm.DB, id, reason, updatedAt, usageJSON string) (model.BillingCharge, error) {
	return updateBillingCharge(db, id, func(tx *gorm.DB, user *model.User, charge *model.BillingCharge) error {
		if billingTerminal(charge.Status) || charge.Status == model.BillingAwaitingPayment {
			return nil
		}
		if !validBillingReservation(*user, *charge) {
			return ErrBillingInvariant
		}
		if usageJSON != "" {
			charge.UsageJSON = usageJSON
		}
		charge.Status = model.BillingAwaitingUsage
		charge.Reason = reason
		charge.UpdatedAt = updatedAt
		return tx.Save(charge).Error
	})
}

// Always lock user before charge, matching reservation and balance adjustments.
// The initial unlocked read only identifies the immutable owner of a charge.
func updateBillingCharge(db *gorm.DB, id string, apply func(*gorm.DB, *model.User, *model.BillingCharge) error) (model.BillingCharge, error) {
	var charge model.BillingCharge
	var owner model.BillingCharge
	if err := db.Select("id", "user_id").First(&owner, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = ErrBillingNotFound
		}
		return charge, err
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		user, err := lockBillingUser(tx, owner.UserID)
		if err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&charge, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrBillingNotFound
			}
			return err
		}
		if charge.UserID != user.ID {
			return ErrBillingInvariant
		}
		return apply(tx, &user, &charge)
	})
	return charge, err
}

func AdjustUserCredits(id string, credits int, updatedAt string) (model.User, error) {
	db, err := DB()
	if err != nil {
		return model.User{}, err
	}
	return adjustUserCredits(db, id, credits, updatedAt)
}

func adjustUserCredits(db *gorm.DB, id string, credits int, updatedAt string) (model.User, error) {
	var user model.User
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		user, err = lockBillingUser(tx, id)
		if err != nil {
			return err
		}
		if !validBillingBalance(user) {
			return ErrBillingInvariant
		}
		if credits < user.FrozenCredits {
			return ErrBillingBalanceBelowFrozen
		}
		amount := credits - user.Credits
		if amount == 0 {
			return nil
		}
		user.Credits = credits
		user.UpdatedAt = updatedAt
		if err := saveBillingBalance(tx, user, updatedAt); err != nil {
			return err
		}
		return tx.Create(&model.CreditLog{
			ID: "credit-" + uuid.NewString(), UserID: id, Type: model.CreditLogTypeAdminAdjust,
			Amount: amount, Balance: credits, FrozenBalance: user.FrozenCredits,
			Remark: "后台手动调整", CreatedAt: updatedAt,
		}).Error
	})
	return user, err
}

func lockBillingUser(tx *gorm.DB, id string) (model.User, error) {
	var user model.User
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrBillingUserNotFound
	}
	return user, err
}

func saveBillingBalance(tx *gorm.DB, user model.User, updatedAt string) error {
	return tx.Model(&model.User{}).Where("id = ?", user.ID).Updates(map[string]any{
		"credits": user.Credits, "frozen_credits": user.FrozenCredits, "updated_at": updatedAt,
	}).Error
}

func createBillingLog(tx *gorm.DB, user model.User, charge model.BillingCharge, kind model.CreditLogType, amount, frozenChange int, remark, createdAt string) error {
	return tx.Create(&model.CreditLog{
		ID: "credit-" + uuid.NewString(), UserID: user.ID, Type: kind,
		Amount: amount, Balance: user.Credits, FrozenChange: frozenChange,
		FrozenBalance: user.FrozenCredits, RelatedID: charge.ID,
		Remark: remark + " " + charge.Model, CreatedAt: createdAt,
	}).Error
}

func validBillingBalance(user model.User) bool {
	return user.Credits >= 0 && user.FrozenCredits >= 0 && user.FrozenCredits <= user.Credits
}

func validBillingReservation(user model.User, charge model.BillingCharge) bool {
	return validBillingBalance(user) && charge.ReservedCredits >= 0 && charge.ReservedCredits <= user.FrozenCredits
}

func billingTerminal(status model.BillingStatus) bool {
	return status == model.BillingSettled || status == model.BillingRefunded
}

func ListUserFrozenBillingCharges(userID string) ([]model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var charges []model.BillingCharge
	err = db.Where("user_id = ? AND status IN ?", userID, []model.BillingStatus{model.BillingReserved, model.BillingAwaitingUsage, model.BillingAwaitingPayment}).Order("created_at ASC").Find(&charges).Error
	return charges, err
}

// CleanupUserFrozenBillingCharges atomically releases every non-terminal charge
// and clears the user's remaining frozen balance for the verified admin action.
func CleanupUserFrozenBillingCharges(userID, updatedAt, reason string) ([]model.BillingCharge, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	return cleanupUserFrozenBillingCharges(db, userID, updatedAt, reason)
}

func cleanupUserFrozenBillingCharges(db *gorm.DB, userID, updatedAt, reason string) ([]model.BillingCharge, error) {
	if db == nil || strings.TrimSpace(userID) == "" || strings.TrimSpace(updatedAt) == "" || strings.TrimSpace(reason) == "" {
		return nil, ErrBillingInvariant
	}
	var charges []model.BillingCharge
	err := db.Transaction(func(tx *gorm.DB) error {
		user, err := lockBillingUser(tx, userID)
		if err != nil {
			return err
		}
		if !validBillingBalance(user) {
			return ErrBillingInvariant
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND status IN ?", userID, []model.BillingStatus{model.BillingReserved, model.BillingAwaitingUsage, model.BillingAwaitingPayment}).
			Order("created_at ASC").Find(&charges).Error; err != nil {
			return err
		}
		remaining := user.FrozenCredits
		for i := range charges {
			charge := &charges[i]
			if charge.ReservedCredits < 0 || charge.ReservedCredits > remaining {
				return ErrBillingInvariant
			}
			remaining -= charge.ReservedCredits
			user.FrozenCredits -= charge.ReservedCredits
			charge.Status = model.BillingRefunded
			charge.Reason = reason
			charge.UpdatedAt = updatedAt
			if err := tx.Save(charge).Error; err != nil {
				return err
			}
			if err := createBillingLog(tx, user, *charge, model.CreditLogTypeManualUnfreeze, 0,
				-charge.ReservedCredits, "批量清理冻结："+reason, updatedAt); err != nil {
				return err
			}
		}
		if user.FrozenCredits > 0 {
			if err := tx.Create(&model.CreditLog{
				ID: "credit-" + uuid.NewString(), UserID: user.ID,
				Type: model.CreditLogTypeManualUnfreeze, Balance: user.Credits,
				FrozenChange: -user.FrozenCredits, FrozenBalance: 0,
				Remark: "批量清理无关联账单的历史冻结：" + reason, CreatedAt: updatedAt,
			}).Error; err != nil {
				return err
			}
		}
		// 冻结余额可能包含历史遗留的无账单部分，验证通过后也必须一并清零。
		user.FrozenCredits = 0
		return saveBillingBalance(tx, user, updatedAt)
	})
	if err != nil {
		return nil, err
	}
	return charges, nil
}
