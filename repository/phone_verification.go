package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrPhoneVerificationUser       = errors.New("phone verification user unavailable")
	ErrPhoneVerificationBound      = errors.New("phone already bound")
	ErrPhoneVerificationTaken      = errors.New("phone belongs to another account")
	ErrPhoneVerificationThrottle   = errors.New("phone verification resend throttled")
	ErrPhoneVerificationDailyLimit = errors.New("phone verification daily limit reached")
	ErrPhoneVerificationInvalid    = errors.New("phone verification invalid or unsent")
	ErrPhoneVerificationExpired    = errors.New("phone verification expired")
	ErrPhoneVerificationAttempts   = errors.New("phone verification attempt limit reached")
)

const phoneVerificationPendingPrefix = "pending:"

var phoneVerificationTimezone = time.FixedZone("Asia/Shanghai", 8*60*60)

// ReservePhoneVerification charges both quotas before contacting the provider.
// A pending hash can never be used to bind a phone, including after a crash.
func ReservePhoneVerification(ctx context.Context, userID, phone, codeHash string) error {
	return reservePhoneVerification(ctx, userID, phone, codeHash, false)
}

func ReserveAdminPhoneVerification(ctx context.Context, userID, phone, codeHash string) error {
	return reservePhoneVerification(ctx, userID, phone, codeHash, true)
}

func reservePhoneVerification(ctx context.Context, userID, phone, codeHash string, allowBound bool) error {
	if userID == "" || phone == "" || codeHash == "" || strings.HasPrefix(codeHash, phoneVerificationPendingPrefix) {
		return ErrPhoneVerificationInvalid
	}
	database, err := DB()
	if err != nil {
		return err
	}
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockPhoneVerificationAccountForReservation(tx, userID, phone, allowBound); err != nil {
			return err
		}
		quota, err := lockPhoneVerificationQuota(tx, phone)
		if err != nil {
			return err
		}
		if err := checkPhoneVerificationOwner(tx, userID, phone); err != nil {
			return err
		}
		verification := model.PhoneVerification{UserID: userID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&verification).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&verification, "user_id = ?", userID).Error; err != nil {
			return err
		}
		current := time.Now().UTC()
		day := current.In(phoneVerificationTimezone).Format("2006-01-02")
		if phoneVerificationTooSoon(verification.SentAt, current) || phoneVerificationTooSoon(quota.SentAt, current) {
			return ErrPhoneVerificationThrottle
		}
		if verification.Day != day {
			verification.DailyCount = 0
		}
		if quota.Day != day {
			quota.DailyCount = 0
		}
		if verification.DailyCount >= 10 || quota.DailyCount >= 10 {
			return ErrPhoneVerificationDailyLimit
		}
		at := current.Format(time.RFC3339Nano)
		verification.Phone = phone
		verification.CodeHash = phoneVerificationPendingPrefix + codeHash
		verification.Attempts = 0
		verification.ExpiresAt = current.Add(5 * time.Minute).Format(time.RFC3339Nano)
		verification.SentAt = at
		verification.Day = day
		verification.DailyCount++
		quota.SentAt = at
		quota.Day = day
		quota.DailyCount++
		if err := tx.Save(&quota).Error; err != nil {
			return err
		}
		return tx.Save(&verification).Error
	})
	return err
}

// FinishPhoneVerificationSend activates only this exact successful reservation.
// Failed sends retain their quota and resend timestamp, but no usable hash.
func FinishPhoneVerificationSend(ctx context.Context, userID, phone, codeHash string, sent bool) error {
	database, err := DB()
	if err != nil {
		return err
	}
	updates := map[string]any{"code_hash": codeHash}
	if !sent {
		updates["code_hash"] = ""
		updates["expires_at"] = ""
	}
	result := database.WithContext(ctx).Model(&model.PhoneVerification{}).
		Where("user_id = ? AND phone = ? AND code_hash = ?", userID, phone, phoneVerificationPendingPrefix+codeHash).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrPhoneVerificationInvalid
	}
	return nil
}

// ConsumePhoneVerification commits failed-attempt counters as well as successful
// bindings. The matcher receives only a stored keyed digest, never a raw code.
func ConsumePhoneVerification(userID, phone string, inviteReward, verificationReward int, matches func(string) bool) error {
	database, err := DB()
	if err != nil {
		return err
	}
	return consumePhoneVerification(database, userID, phone, inviteReward, verificationReward, matches)
}

func consumePhoneVerification(database *gorm.DB, userID, phone string, inviteReward, verificationReward int, matches func(string) bool) error {
	if inviteReward < 0 || verificationReward < 0 {
		return ErrPromotionCredits
	}
	var outcome error
	err := database.Transaction(func(tx *gorm.DB) error {
		var initial model.User
		if err := tx.Select("id", "inviter_id").First(&initial, "id = ?", userID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPhoneVerificationUser
			}
			return err
		}
		ids := []string{userID}
		if initial.InviterID != "" && initial.InviterID != userID {
			ids = append(ids, initial.InviterID)
		}
		users, err := lockPromotionUsers(tx, ids...)
		if err != nil {
			return err
		}
		user, ok := users[userID]
		if !ok || (user.Status != "" && user.Status != model.UserStatusActive) {
			return ErrPhoneVerificationUser
		}
		account, err := lockPromotionAccount(tx, userID, time.Now().UTC().Format(time.RFC3339Nano))
		if err != nil {
			return err
		}
		if account.PhoneVerifiedAt != "" || (account.Phone != nil && *account.Phone != "") {
			return ErrPhoneVerificationBound
		}
		if _, err := lockPhoneVerificationQuota(tx, phone); err != nil {
			return err
		}
		if err := checkPhoneVerificationOwner(tx, userID, phone); err != nil {
			return err
		}
		var verification model.PhoneVerification
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&verification, "user_id = ?", userID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPhoneVerificationInvalid
		}
		if err != nil {
			return err
		}
		if verification.Phone != phone || verification.CodeHash == "" || strings.HasPrefix(verification.CodeHash, phoneVerificationPendingPrefix) {
			return ErrPhoneVerificationInvalid
		}
		if verification.Attempts >= 5 {
			return ErrPhoneVerificationAttempts
		}
		current := time.Now().UTC()
		expires, parseErr := time.Parse(time.RFC3339Nano, verification.ExpiresAt)
		if parseErr != nil || !current.Before(expires) {
			outcome = ErrPhoneVerificationExpired
			return tx.Model(&verification).Update("code_hash", "").Error
		}
		if matches == nil || !matches(verification.CodeHash) {
			verification.Attempts++
			outcome = ErrPhoneVerificationInvalid
			if verification.Attempts >= 5 {
				outcome = ErrPhoneVerificationAttempts
			}
			return tx.Model(&verification).Update("attempts", verification.Attempts).Error
		}
		at := current.Format(time.RFC3339Nano)
		account.Phone, account.PhoneVerifiedAt, account.UpdatedAt = &phone, at, at
		if err := tx.Save(&account).Error; err != nil {
			return err
		}
		if user.InviterID != "" {
			verificationReward = 100
		}
		if err := addPromotionCredits(tx, &user, verificationReward, string(model.CreditLogTypePhoneVerificationReward), user.ID, "手机验证奖励", at); err != nil {
			return err
		}
		return tx.Model(&verification).Updates(map[string]any{"code_hash": "", "expires_at": ""}).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) || isPostgresError(err, "23505") {
		return ErrPhoneVerificationTaken
	}
	if err != nil {
		return err
	}
	return outcome
}

func lockPhoneVerificationAccountForReservation(tx *gorm.DB, userID, phone string, allowBound bool) (model.PromotionAccount, error) {
	var user model.User
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, "id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && user.Status != "" && user.Status != model.UserStatusActive) {
		return model.PromotionAccount{}, ErrPhoneVerificationUser
	}
	if err != nil {
		return model.PromotionAccount{}, err
	}
	at := time.Now().UTC().Format(time.RFC3339Nano)
	account := model.PromotionAccount{UserID: userID, AgentStatus: "none", CreatedAt: at, UpdatedAt: at}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&account).Error; err != nil {
		return account, err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, "user_id = ?", userID).Error; err != nil {
		return account, err
	}
	if allowBound && (user.Role != model.UserRoleAdmin || account.Phone == nil || *account.Phone != phone || account.PhoneVerifiedAt == "") {
		return account, ErrPhoneVerificationUser
	}
	if !allowBound && (account.PhoneVerifiedAt != "" || (account.Phone != nil && *account.Phone != "")) {
		return account, ErrPhoneVerificationBound
	}
	return account, nil
}

func lockPhoneVerificationQuota(tx *gorm.DB, phone string) (model.PhoneVerificationQuota, error) {
	quota := model.PhoneVerificationQuota{Phone: phone}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&quota).Error; err != nil {
		return quota, err
	}
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&quota, "phone = ?", phone).Error
	return quota, err
}

func checkPhoneVerificationOwner(tx *gorm.DB, userID, phone string) error {
	var count int64
	if err := tx.Model(&model.PromotionAccount{}).Where("phone = ? AND user_id <> ?", phone, userID).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return ErrPhoneVerificationTaken
	}
	return nil
}

func phoneVerificationTooSoon(sentAt string, current time.Time) bool {
	if sentAt == "" {
		return false
	}
	sent, err := time.Parse(time.RFC3339Nano, sentAt)
	return err != nil || current.Sub(sent) < time.Minute
}

// ConsumeAdminPhoneCode validates and consumes a successful SMS challenge for the authenticated admin.
func ConsumeAdminPhoneCode(ctx context.Context, adminID, phone, code string, matches func(string) bool) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return consumeAdminPhoneCode(db.WithContext(ctx), adminID, phone, code, matches)
}

func ConsumeAdminPhoneCodeFromDB(db *gorm.DB, adminID, phone, code string, matches func(string) bool) error {
	return consumeAdminPhoneCode(db, adminID, phone, code, matches)
}

func consumeAdminPhoneCode(db *gorm.DB, adminID, phone, code string, matches func(string) bool) error {
	var result error
	err := db.Transaction(func(tx *gorm.DB) error {
		var admin model.User
		if err := tx.First(&admin, "id = ? AND role = ?", adminID, model.UserRoleAdmin).Error; err != nil {
			return ErrPhoneVerificationInvalid
		}
		var account model.PromotionAccount
		if err := tx.Where("user_id = ?", adminID).First(&account).Error; err != nil || account.Phone == nil || strings.TrimSpace(*account.Phone) == "" || *account.Phone != phone {
			return ErrPhoneVerificationInvalid
		}
		var verification model.PhoneVerification
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&verification, "user_id = ?", adminID).Error; err != nil {
			return ErrPhoneVerificationInvalid
		}
		if verification.Phone != *account.Phone || verification.CodeHash == "" || strings.HasPrefix(verification.CodeHash, phoneVerificationPendingPrefix) || verification.Attempts >= 5 {
			return ErrPhoneVerificationInvalid
		}
		expires, err := time.Parse(time.RFC3339Nano, verification.ExpiresAt)
		if err != nil || !time.Now().Before(expires) {
			return ErrPhoneVerificationExpired
		}
		if !matches(verification.CodeHash) {
			verification.Attempts++
			if err := tx.Save(&verification).Error; err != nil {
				return err
			}
			result = ErrPhoneVerificationInvalid
			return nil
		}
		return tx.Delete(&verification).Error
	})
	if err != nil {
		return err
	}
	return result
}
