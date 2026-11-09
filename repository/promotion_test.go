package repository

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const promotionTestAt = "2026-10-21T01:00:00Z"

func promotionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.PromotionSettings{}, &model.PromotionAccount{}, &model.DailyCheckIn{},
		&model.PhoneVerification{}, &model.PhoneVerificationQuota{}, &model.RechargeCard{}, &model.PromotionTransfer{}, &model.PromotionCommission{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func promotionTestAccount(t *testing.T, db *gorm.DB, userID, status string, rate int) model.PromotionAccount {
	t.Helper()
	phone := "phone-" + uuid.NewString()
	account := model.PromotionAccount{UserID: userID, Phone: &phone, PhoneVerifiedAt: promotionTestAt,
		AgentStatus: status, CommissionBPS: rate, CreatedAt: promotionTestAt, UpdatedAt: promotionTestAt}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	return account
}

func TestAdminPhoneVerificationReservationRequiresBoundAdminPhone(t *testing.T) {
	db := promotionTestDB(t)
	admin := billingTestUser(t, db, 0)
	admin.Role = model.UserRoleAdmin
	if err := db.Model(&admin).Update("role", model.UserRoleAdmin).Error; err != nil {
		t.Fatal(err)
	}
	account := promotionTestAccount(t, db, admin.ID, "none", 0)
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := lockPhoneVerificationAccountForReservation(tx, admin.ID, *account.Phone, true)
		return err
	}); err != nil {
		t.Fatalf("bound administrator phone rejected: %v", err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := lockPhoneVerificationAccountForReservation(tx, admin.ID, "other-phone", true)
		return err
	}); !errors.Is(err, ErrPhoneVerificationUser) {
		t.Fatalf("unbound number error = %v", err)
	}
	regular := billingTestUser(t, db, 0)
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := lockPhoneVerificationAccountForReservation(tx, regular.ID, "other-phone", true)
		return err
	}); !errors.Is(err, ErrPhoneVerificationUser) {
		t.Fatalf("non-admin error = %v", err)
	}
}

func promotionTestCustomer(t *testing.T, db *gorm.DB, inviterID string, credits int) model.User {
	t.Helper()
	user := billingTestUser(t, db, credits)
	user.InviterID = inviterID
	if err := db.Model(&user).Update("inviter_id", inviterID).Error; err != nil {
		t.Fatal(err)
	}
	return user
}

func promotionAssertBalance(t *testing.T, db *gorm.DB, userID string, credits, frozen int) {
	t.Helper()
	var user model.User
	if err := db.First(&user, "id = ?", userID).Error; err != nil {
		t.Fatal(err)
	}
	if user.Credits != credits || user.FrozenCredits != frozen || !validBillingBalance(user) {
		t.Fatalf("user %s balance=%d frozen=%d; want %d/%d", userID, user.Credits, user.FrozenCredits, credits, frozen)
	}
}

func promotionAssertCount(t *testing.T, db *gorm.DB, value any, condition string, args []any, want int64) {
	t.Helper()
	var count int64
	if err := db.Model(value).Where(condition, args...).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("%T count=%d; want %d (%s)", value, count, want, condition)
	}
}

func promotionRejectLogs(t *testing.T, db *gorm.DB, kind string) {
	t.Helper()
	if err := db.Exec(`CREATE FUNCTION promotion_reject_log() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'forced promotion ledger failure'; END; $$`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TRIGGER promotion_reject_log BEFORE INSERT ON credit_logs
FOR EACH ROW WHEN (NEW.type = '` + kind + `') EXECUTE FUNCTION promotion_reject_log()`).Error; err != nil {
		t.Fatal(err)
	}
}

func TestPromotionRegistrationAwardsConfiguredCreditsAndDefersInviteReward(t *testing.T) {
	db := promotionTestDB(t)
	inviter := billingTestUser(t, db, 5)
	id := uuid.NewString()
	newUser := model.User{ID: id, Username: id, AffCode: id, Credits: 999, FrozenCredits: 999,
		AffCount: 999, InviterID: "untrusted", Status: model.UserStatusActive, CreatedAt: promotionTestAt}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			user, err := registerInvitedUserWithReward(db, newUser, inviter.AffCode, 13)
			if err == nil {
				accepted.Add(1)
				if user.InviterID != inviter.ID || user.Credits != 13 || user.FrozenCredits != 0 || user.AffCount != 0 {
					t.Errorf("registered user=%+v", user)
				}
			} else if !errors.Is(err, ErrPromotionConflict) {
				t.Errorf("register: %v", err)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatalf("accepted registrations=%d; want 1", accepted.Load())
	}
	promotionAssertBalance(t, db, inviter.ID, 5, 0)
	promotionAssertBalance(t, db, id, 13, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ? AND type = ? AND amount = ?", []any{id, "registration_reward", 13}, 1)
	var updated model.User
	if err := db.First(&updated, "id = ?", inviter.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updated.AffCount != 1 {
		t.Fatalf("inviter count=%d; want 1", updated.AffCount)
	}
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ? AND type = ?", []any{id, "invite_reward"}, 0)
}

func TestPromotionRegistrationRewardFailureRollsBackUser(t *testing.T) {
	db := promotionTestDB(t)
	userID := uuid.NewString()
	user := model.User{ID: userID, Username: userID, AffCode: userID, Status: model.UserStatusActive, CreatedAt: promotionTestAt}
	promotionRejectLogs(t, db, "registration_reward")
	if _, err := registerInvitedUser(db, user, ""); err == nil {
		t.Fatal("registration ignored failed reward ledger")
	}
	promotionAssertCount(t, db, &model.User{}, "id = ?", []any{userID}, 0)
}

func TestPromotionRegistrationRejectsInvalidOrBannedInviter(t *testing.T) {
	db := promotionTestDB(t)
	inviter := billingTestUser(t, db, 0)
	newUser := func() model.User {
		id := uuid.NewString()
		return model.User{ID: id, Username: id, AffCode: id, Status: model.UserStatusActive}
	}
	invalid := newUser()
	if _, err := registerInvitedUser(db, invalid, "missing"); !errors.Is(err, ErrPromotionInvite) {
		t.Fatalf("invalid invitation: %v", err)
	}
	promotionAssertCount(t, db, &model.User{}, "id = ?", []any{invalid.ID}, 0)
	if err := db.Model(&inviter).Update("status", model.UserStatusBan).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := registerInvitedUser(db, newUser(), inviter.AffCode); !errors.Is(err, ErrPromotionInvite) {
		t.Fatalf("banned inviter: %v", err)
	}
}

func TestPhoneVerificationRewardsInviteeAndDefersInviterDraw(t *testing.T) {
	db := promotionTestDB(t)
	inviter := billingTestUser(t, db, 7)
	inviteeID := uuid.NewString()
	invitee, err := registerInvitedUserWithReward(db, model.User{ID: inviteeID, Username: inviteeID, AffCode: inviteeID, Status: model.UserStatusActive}, inviter.AffCode, 3)
	if err != nil {
		t.Fatal(err)
	}
	phone := "13812345678"
	verification := model.PhoneVerification{UserID: invitee.ID, Phone: phone, CodeHash: "verification-digest", ExpiresAt: time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)}
	if err := db.Create(&verification).Error; err != nil {
		t.Fatal(err)
	}
	if err := consumePhoneVerification(db, invitee.ID, phone, 100, 5, func(string) bool { return false }); !errors.Is(err, ErrPhoneVerificationInvalid) {
		t.Fatalf("wrong code result = %v", err)
	}
	promotionAssertBalance(t, db, inviter.ID, 7, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ? AND type = ?", []any{invitee.ID, "invite_reward"}, 0)
	if err := consumePhoneVerification(db, invitee.ID, phone, 100, 11, func(hash string) bool { return hash == "verification-digest" }); err != nil {
		t.Fatal(err)
	}
	promotionAssertBalance(t, db, inviter.ID, 7, 0)
	promotionAssertBalance(t, db, invitee.ID, 103, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ? AND type = ?", []any{invitee.ID, "invite_reward"}, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ? AND type = ? AND amount = ?", []any{invitee.ID, "phone_verification_reward", 100}, 1)
	if err := consumePhoneVerification(db, invitee.ID, phone, 100, 5, func(string) bool { return true }); !errors.Is(err, ErrPhoneVerificationBound) {
		t.Fatalf("repeat verification = %v", err)
	}
	promotionAssertBalance(t, db, inviter.ID, 7, 0)
}

func TestPhoneVerificationInviteRewardFailureRollsBackBinding(t *testing.T) {
	db := promotionTestDB(t)
	inviter := billingTestUser(t, db, 0)
	inviteeID := uuid.NewString()
	invitee, err := registerInvitedUser(db, model.User{ID: inviteeID, Username: inviteeID, AffCode: inviteeID, Status: model.UserStatusActive}, inviter.AffCode)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.PromotionAccount{UserID: invitee.ID, AgentStatus: "none", CreatedAt: promotionTestAt, UpdatedAt: promotionTestAt}).Error; err != nil {
		t.Fatal(err)
	}
	phone := "13912345678"
	verification := model.PhoneVerification{UserID: invitee.ID, Phone: phone, CodeHash: "verification-digest", ExpiresAt: time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)}
	if err := db.Create(&verification).Error; err != nil {
		t.Fatal(err)
	}
	promotionRejectLogs(t, db, "phone_verification_reward")
	if err := consumePhoneVerification(db, invitee.ID, phone, 100, 5, func(string) bool { return true }); err == nil {
		t.Fatal("verification ignored failed invite reward ledger")
	}
	promotionAssertBalance(t, db, invitee.ID, 5, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ? AND type = ?", []any{invitee.ID, "phone_verification_reward"}, 0)
	promotionAssertBalance(t, db, inviter.ID, 0, 0)
	var account model.PromotionAccount
	if err := db.First(&account, "user_id = ?", invitee.ID).Error; err != nil {
		t.Fatal(err)
	}
	if account.Phone != nil || account.PhoneVerifiedAt != "" {
		t.Fatalf("failed reward left phone bound: %+v", account)
	}
}

func TestPromotionCheckInRequiresPhoneAndIsAtomicPerDay(t *testing.T) {
	db := promotionTestDB(t)
	user := billingTestUser(t, db, 0)
	if _, err := checkIn(db, user.ID, "2026-10-21", 10, promotionTestAt); !errors.Is(err, ErrPromotionPhone) {
		t.Fatalf("unverified check-in: %v", err)
	}
	if _, err := applyAgent(db, user.ID, "application", promotionTestAt); !errors.Is(err, ErrPromotionPhone) {
		t.Fatalf("unverified application: %v", err)
	}
	promotionTestAccount(t, db, user.ID, "none", 0)
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := checkIn(db, user.ID, "2026-10-21", 10, promotionTestAt)
			if err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, ErrPromotionDuplicateCheckIn) {
				t.Errorf("check-in: %v", err)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatalf("successful check-ins=%d; want 1", accepted.Load())
	}
	promotionAssertBalance(t, db, user.ID, 10, 0)
	promotionAssertCount(t, db, &model.DailyCheckIn{}, "user_id = ?", []any{user.ID}, 1)
	promotionAssertCount(t, db, &model.CreditLog{}, "user_id = ? AND type = ?", []any{user.ID, "check_in"}, 1)
	if _, err := checkIn(db, user.ID, "2026-10-22", 10, promotionTestAt); err != nil {
		t.Fatal(err)
	}
	promotionAssertBalance(t, db, user.ID, 20, 0)
}

func TestPromotionCheckInLedgerFailureKeepsDayAvailable(t *testing.T) {
	db := promotionTestDB(t)
	user := billingTestUser(t, db, 0)
	promotionTestAccount(t, db, user.ID, "none", 0)
	promotionRejectLogs(t, db, "check_in")
	if _, err := checkIn(db, user.ID, "2026-10-21", 10, promotionTestAt); err == nil {
		t.Fatal("check-in unexpectedly ignored ledger failure")
	}
	promotionAssertBalance(t, db, user.ID, 0, 0)
	promotionAssertCount(t, db, &model.DailyCheckIn{}, "user_id = ?", []any{user.ID}, 0)
	if err := db.Exec("DROP TRIGGER promotion_reject_log ON credit_logs").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := checkIn(db, user.ID, "2026-10-21", 10, promotionTestAt); err != nil {
		t.Fatal(err)
	}
	promotionAssertBalance(t, db, user.ID, 10, 0)
}

func TestPromotionAgentReviewAndReapplication(t *testing.T) {
	db := promotionTestDB(t)
	user := billingTestUser(t, db, 0)
	promotionTestAccount(t, db, user.ID, "none", 0)
	if _, err := reviewAgent(db, user.ID, "approved", "", 1250, promotionTestAt); !errors.Is(err, ErrPromotionApplication) {
		t.Fatalf("review without application: %v", err)
	}
	if _, err := applyAgent(db, user.ID, "first", promotionTestAt); err != nil {
		t.Fatal(err)
	}
	if _, err := applyAgent(db, user.ID, "duplicate", promotionTestAt); !errors.Is(err, ErrPromotionApplication) {
		t.Fatalf("duplicate application: %v", err)
	}
	if _, err := reviewAgent(db, user.ID, "rejected", "reason", 1250, promotionTestAt); err != nil {
		t.Fatal(err)
	}
	account, err := applyAgent(db, user.ID, "second", promotionTestAt)
	if err != nil || account.ReviewRemark != "" || account.ReviewedAt != "" || account.CommissionBPS != 0 {
		t.Fatalf("reapplication=%+v, error=%v", account, err)
	}
	account, err = reviewAgent(db, user.ID, "approved", "ok", 1250, promotionTestAt)
	if err != nil || account.AgentStatus != "approved" || account.CommissionBPS != 1250 {
		t.Fatalf("approval=%+v, error=%v", account, err)
	}
	if _, err := reviewAgent(db, user.ID, "approved", "replace", 9000, promotionTestAt); !errors.Is(err, ErrPromotionApplication) {
		t.Fatalf("repeated approval: %v", err)
	}
	if _, err := applyAgent(db, user.ID, "replace", promotionTestAt); !errors.Is(err, ErrPromotionApplication) {
		t.Fatalf("approved reapplication: %v", err)
	}
}

func TestPromotionTransferPermissionsAvailableBalanceAndIdempotency(t *testing.T) {
	db := promotionTestDB(t)
	agent := billingTestUser(t, db, 100)
	promotionTestAccount(t, db, agent.ID, "approved", 1000)
	customer := promotionTestCustomer(t, db, agent.ID, 5)
	outsider := billingTestUser(t, db, 0)
	indirect := promotionTestCustomer(t, db, customer.ID, 0)
	banned := promotionTestCustomer(t, db, agent.ID, 0)
	if err := db.Model(&banned).Update("status", model.UserStatusBan).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&agent).Update("frozen_credits", 40).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{outsider.ID, indirect.ID, banned.ID, agent.ID, "missing"} {
		if _, err := transferPromotionCredits(db, agent.ID, id, uuid.NewString(), 1, promotionTestAt); !errors.Is(err, ErrPromotionCustomer) {
			t.Fatalf("unauthorized customer %s: %v", id, err)
		}
	}
	if _, err := transferPromotionCredits(db, agent.ID, customer.ID, uuid.NewString(), 61, promotionTestAt); !errors.Is(err, ErrPromotionCredits) {
		t.Fatalf("frozen balance spent: %v", err)
	}
	requestID := uuid.NewString()
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			item, err := transferPromotionCredits(db, agent.ID, customer.ID, requestID, 60, promotionTestAt)
			if err != nil || item.Credits != 60 || item.ID != requestID {
				t.Errorf("transfer=%+v, error=%v", item, err)
			}
		}()
	}
	wg.Wait()
	promotionAssertBalance(t, db, agent.ID, 40, 40)
	promotionAssertBalance(t, db, customer.ID, 65, 0)
	promotionAssertCount(t, db, &model.PromotionTransfer{}, "id = ?", []any{requestID}, 1)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ?", []any{requestID}, 2)
	var logs []model.CreditLog
	if err := db.Where("related_id = ?", requestID).Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	for _, log := range logs {
		if log.UserID == agent.ID {
			if log.Amount != -60 || log.Balance != 40 || log.FrozenBalance != 40 || string(log.Type) != "transfer_out" {
				t.Fatalf("outgoing ledger=%+v", log)
			}
		} else if log.UserID != customer.ID || log.Amount != 60 || log.Balance != 65 || string(log.Type) != "transfer_in" {
			t.Fatalf("incoming ledger=%+v", log)
		}
	}
	if _, err := transferPromotionCredits(db, agent.ID, customer.ID, requestID, 59, promotionTestAt); !errors.Is(err, ErrPromotionConflict) {
		t.Fatalf("idempotency changed amount: %v", err)
	}
	if _, err := transferPromotionCredits(db, outsider.ID, customer.ID, requestID, 60, promotionTestAt); !errors.Is(err, ErrPromotionConflict) {
		t.Fatalf("idempotency changed agent: %v", err)
	}
	if _, err := transferPromotionCredits(db, agent.ID, outsider.ID, requestID, 60, promotionTestAt); !errors.Is(err, ErrPromotionConflict) {
		t.Fatalf("idempotency changed customer: %v", err)
	}
	items, total, err := listPromotionCustomers(db, agent.ID, model.Query{})
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != customer.ID {
		t.Fatalf("direct active customer list=%+v total=%d, error=%v", items, total, err)
	}
	if items, _, err := listPromotionCustomers(db, outsider.ID, model.Query{}); !errors.Is(err, ErrPromotionAgent) || items == nil {
		t.Fatalf("unapproved list=%+v, error=%v", items, err)
	}
}

func TestPromotionTransferRequiresApprovedVerifiedActiveAgent(t *testing.T) {
	db := promotionTestDB(t)
	agent := billingTestUser(t, db, 100)
	customer := promotionTestCustomer(t, db, agent.ID, 0)
	account := promotionTestAccount(t, db, agent.ID, "pending", 0)
	if _, err := transferPromotionCredits(db, agent.ID, customer.ID, uuid.NewString(), 1, promotionTestAt); !errors.Is(err, ErrPromotionAgent) {
		t.Fatalf("pending agent transfer: %v", err)
	}
	if err := db.Model(&account).Updates(map[string]any{"agent_status": "approved", "phone_verified_at": ""}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := transferPromotionCredits(db, agent.ID, customer.ID, uuid.NewString(), 1, promotionTestAt); !errors.Is(err, ErrPromotionPhone) {
		t.Fatalf("unverified agent transfer: %v", err)
	}
	if err := db.Model(&account).Update("phone_verified_at", promotionTestAt).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&agent).Update("status", model.UserStatusBan).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := transferPromotionCredits(db, agent.ID, customer.ID, uuid.NewString(), 1, promotionTestAt); !errors.Is(err, ErrPromotionAgent) {
		t.Fatalf("banned agent transfer: %v", err)
	}
	promotionAssertBalance(t, db, agent.ID, 100, 0)
	promotionAssertBalance(t, db, customer.ID, 0, 0)
	promotionAssertCount(t, db, &model.PromotionTransfer{}, "agent_id = ?", []any{agent.ID}, 0)
}

func TestPromotionConcurrentTransfersCannotOverspend(t *testing.T) {
	db := promotionTestDB(t)
	agent := billingTestUser(t, db, 100)
	promotionTestAccount(t, db, agent.ID, "approved", 1000)
	customer := promotionTestCustomer(t, db, agent.ID, 0)
	if err := db.Model(&agent).Update("frozen_credits", 20).Error; err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := transferPromotionCredits(db, agent.ID, customer.ID, uuid.NewString(), 7, promotionTestAt)
			if err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, ErrPromotionCredits) {
				t.Errorf("transfer: %v", err)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 11 {
		t.Fatalf("accepted transfers=%d; want 11", accepted.Load())
	}
	promotionAssertBalance(t, db, agent.ID, 23, 20)
	promotionAssertBalance(t, db, customer.ID, 77, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "type IN ?", []any{[]string{"transfer_out", "transfer_in"}}, 22)
}

func TestPromotionTransferLedgerFailureRollsBackBothSides(t *testing.T) {
	db := promotionTestDB(t)
	agent := billingTestUser(t, db, 100)
	promotionTestAccount(t, db, agent.ID, "approved", 1000)
	customer := promotionTestCustomer(t, db, agent.ID, 5)
	promotionRejectLogs(t, db, "transfer_in")
	requestID := uuid.NewString()
	if _, err := transferPromotionCredits(db, agent.ID, customer.ID, requestID, 10, promotionTestAt); err == nil {
		t.Fatal("transfer unexpectedly ignored ledger failure")
	}
	promotionAssertBalance(t, db, agent.ID, 100, 0)
	promotionAssertBalance(t, db, customer.ID, 5, 0)
	promotionAssertCount(t, db, &model.PromotionTransfer{}, "id = ?", []any{requestID}, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ?", []any{requestID}, 0)
}

func TestPromotionRechargeUniqueRedemptionAndApprovalRateSnapshot(t *testing.T) {
	db := promotionTestDB(t)
	grandparent := billingTestUser(t, db, 0)
	promotionTestAccount(t, db, grandparent.ID, "approved", 9000)
	agent := promotionTestCustomer(t, db, grandparent.ID, 0)
	promotionTestAccount(t, db, agent.ID, "none", 0)
	if _, err := applyAgent(db, agent.ID, "application", promotionTestAt); err != nil {
		t.Fatal(err)
	}
	if _, err := reviewAgent(db, agent.ID, "approved", "", 1250, promotionTestAt); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.PromotionSettings{ID: 1, CommissionBPS: 9000}).Error; err != nil {
		t.Fatal(err)
	}
	customer := promotionTestCustomer(t, db, agent.ID, 0)
	outsider := billingTestUser(t, db, 0)
	card := model.RechargeCard{ID: uuid.NewString(), CodeHash: uuid.NewString(), Credits: 101, CreatedAt: promotionTestAt}
	if err := createRechargeCards(db, []model.RechargeCard{card}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := redeemRechargeCard(db, customer.ID, card.CodeHash, promotionTestAt)
			if err != nil || got.RedeemedBy != customer.ID {
				t.Errorf("redeem=%+v, error=%v", got, err)
			}
		}()
	}
	wg.Wait()
	if _, err := redeemRechargeCard(db, outsider.ID, card.CodeHash, promotionTestAt); !errors.Is(err, ErrPromotionCard) {
		t.Fatalf("another user redeemed used card: %v", err)
	}
	promotionAssertBalance(t, db, customer.ID, 101, 0)
	promotionAssertBalance(t, db, agent.ID, 12, 0)
	promotionAssertBalance(t, db, grandparent.ID, 0, 0)
	promotionAssertBalance(t, db, outsider.ID, 0, 0)
	var commission model.PromotionCommission
	if err := db.First(&commission, "recharge_id = ?", card.ID).Error; err != nil {
		t.Fatal(err)
	}
	if commission.AgentID != agent.ID || commission.CustomerID != customer.ID || commission.Credits != 12 || commission.RateBPS != 1250 {
		t.Fatalf("commission snapshot=%+v", commission)
	}
	promotionAssertCount(t, db, &model.PromotionCommission{}, "recharge_id = ?", []any{card.ID}, 1)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ?", []any{card.ID}, 2)
	var recharge, reward model.CreditLog
	if err := db.First(&recharge, "related_id = ? AND type = ?", card.ID, "recharge").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&reward, "related_id = ? AND type = ?", card.ID, "commission").Error; err != nil {
		t.Fatal(err)
	}
	if recharge.Amount != 101 || recharge.Balance != 101 || reward.Amount != 12 || reward.Balance != 12 {
		t.Fatalf("recharge ledger=%+v commission ledger=%+v", recharge, reward)
	}
}

func TestPromotionRechargeCompetingUsersHaveOneWinner(t *testing.T) {
	db := promotionTestDB(t)
	first := billingTestUser(t, db, 0)
	second := billingTestUser(t, db, 0)
	card := model.RechargeCard{ID: uuid.NewString(), CodeHash: uuid.NewString(), Credits: 100}
	if err := createRechargeCards(db, []model.RechargeCard{card}); err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for _, user := range []model.User{first, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := redeemRechargeCard(db, user.ID, card.CodeHash, promotionTestAt); err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, ErrPromotionCard) {
				t.Errorf("competing redeem: %v", err)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatalf("accepted redemptions=%d; want 1", accepted.Load())
	}
	var users []model.User
	if err := db.Where("id IN ?", []string{first.ID, second.ID}).Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if users[0].Credits+users[1].Credits != 100 {
		t.Fatalf("redeemed credits=%d; want 100", users[0].Credits+users[1].Credits)
	}
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ?", []any{card.ID}, 1)
}

func TestPromotionRechargeSkipsUnapprovedOrInactiveInviter(t *testing.T) {
	for _, status := range []string{"none", "pending", "rejected", "banned"} {
		t.Run(status, func(t *testing.T) {
			db := promotionTestDB(t)
			agent := billingTestUser(t, db, 0)
			accountStatus := status
			if status == "banned" {
				accountStatus = "approved"
				if err := db.Model(&agent).Update("status", model.UserStatusBan).Error; err != nil {
					t.Fatal(err)
				}
			}
			promotionTestAccount(t, db, agent.ID, accountStatus, 1000)
			customer := promotionTestCustomer(t, db, agent.ID, 0)
			card := model.RechargeCard{ID: uuid.NewString(), CodeHash: uuid.NewString(), Credits: 100}
			if err := createRechargeCards(db, []model.RechargeCard{card}); err != nil {
				t.Fatal(err)
			}
			if _, err := redeemRechargeCard(db, customer.ID, card.CodeHash, promotionTestAt); err != nil {
				t.Fatal(err)
			}
			promotionAssertBalance(t, db, customer.ID, 100, 0)
			promotionAssertBalance(t, db, agent.ID, 0, 0)
			promotionAssertCount(t, db, &model.PromotionCommission{}, "recharge_id = ?", []any{card.ID}, 0)
		})
	}
}

func TestPromotionRechargeBatchAndLedgerFailureRollBack(t *testing.T) {
	db := promotionTestDB(t)
	cards := []model.RechargeCard{
		{ID: uuid.NewString(), CodeHash: "duplicate-hash", Credits: 100},
		{ID: uuid.NewString(), CodeHash: "duplicate-hash", Credits: 100},
	}
	if err := createRechargeCards(db, cards); !errors.Is(err, ErrPromotionConflict) {
		t.Fatalf("duplicate batch: %v", err)
	}
	promotionAssertCount(t, db, &model.RechargeCard{}, "code_hash = ?", []any{"duplicate-hash"}, 0)
	agent := billingTestUser(t, db, 0)
	promotionTestAccount(t, db, agent.ID, "approved", 1000)
	customer := promotionTestCustomer(t, db, agent.ID, 0)
	card := model.RechargeCard{ID: uuid.NewString(), CodeHash: uuid.NewString(), Credits: 100}
	if err := createRechargeCards(db, []model.RechargeCard{card}); err != nil {
		t.Fatal(err)
	}
	promotionRejectLogs(t, db, "commission")
	if _, err := redeemRechargeCard(db, customer.ID, card.CodeHash, promotionTestAt); err == nil {
		t.Fatal("redemption unexpectedly ignored ledger failure")
	}
	promotionAssertBalance(t, db, customer.ID, 0, 0)
	promotionAssertBalance(t, db, agent.ID, 0, 0)
	promotionAssertCount(t, db, &model.PromotionCommission{}, "recharge_id = ?", []any{card.ID}, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ?", []any{card.ID}, 0)
	var saved model.RechargeCard
	if err := db.First(&saved, "id = ?", card.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.RedeemedBy != "" || saved.RedeemedAt != "" {
		t.Fatalf("failed redemption consumed card=%+v", saved)
	}
}

func TestPromotionCreditOverflowRollsBackEveryOperation(t *testing.T) {
	db := promotionTestDB(t)
	agent := billingTestUser(t, db, math.MaxInt)
	promotionTestAccount(t, db, agent.ID, "approved", 10000)
	customer := promotionTestCustomer(t, db, agent.ID, math.MaxInt)
	promotionTestAccount(t, db, customer.ID, "none", 0)
	id := uuid.NewString()
	newUser := model.User{ID: id, Username: id, AffCode: id, Status: model.UserStatusActive}
	registered, err := registerInvitedUser(db, newUser, agent.AffCode)
	if err != nil || registered.InviterID != agent.ID {
		t.Fatalf("registration should defer invite reward: user=%+v error=%v", registered, err)
	}
	promotionAssertCount(t, db, &model.User{}, "id = ?", []any{id}, 1)
	promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ? AND type = ?", []any{id, "invite_reward"}, 0)
	if _, err := checkIn(db, customer.ID, "2026-10-21", 1, promotionTestAt); !errors.Is(err, ErrPromotionCredits) {
		t.Fatalf("check-in overflow: %v", err)
	}
	promotionAssertCount(t, db, &model.DailyCheckIn{}, "user_id = ?", []any{customer.ID}, 0)
	if _, err := transferPromotionCredits(db, agent.ID, customer.ID, uuid.NewString(), 1, promotionTestAt); !errors.Is(err, ErrPromotionCredits) {
		t.Fatalf("transfer overflow: %v", err)
	}
	promotionAssertCount(t, db, &model.PromotionTransfer{}, "agent_id = ?", []any{agent.ID}, 0)
	card := model.RechargeCard{ID: uuid.NewString(), CodeHash: uuid.NewString(), Credits: 1}
	if err := createRechargeCards(db, []model.RechargeCard{card}); err != nil {
		t.Fatal(err)
	}
	if _, err := redeemRechargeCard(db, customer.ID, card.CodeHash, promotionTestAt); !errors.Is(err, ErrPromotionCredits) {
		t.Fatalf("recharge overflow: %v", err)
	}
	if err := db.Model(&customer).Update("credits", 0).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := redeemRechargeCard(db, customer.ID, card.CodeHash, promotionTestAt); !errors.Is(err, ErrPromotionCredits) {
		t.Fatalf("commission overflow: %v", err)
	}
	promotionAssertBalance(t, db, agent.ID, math.MaxInt, 0)
	promotionAssertBalance(t, db, customer.ID, 0, 0)
	promotionAssertCount(t, db, &model.RechargeCard{}, "id = ? AND redeemed_by = ?", []any{card.ID, ""}, 1)
	promotionAssertCount(t, db, &model.CreditLog{}, "user_id IN ?", []any{[]string{agent.ID, customer.ID}}, 0)
}

func TestPromotionMaximumCardCommissionDoesNotMultiplyOverflow(t *testing.T) {
	db := promotionTestDB(t)
	agent := billingTestUser(t, db, 0)
	promotionTestAccount(t, db, agent.ID, "approved", 10000)
	customer := promotionTestCustomer(t, db, agent.ID, 0)
	card := model.RechargeCard{ID: uuid.NewString(), CodeHash: uuid.NewString(), Credits: math.MaxInt}
	if err := createRechargeCards(db, []model.RechargeCard{card}); err != nil {
		t.Fatal(err)
	}
	if _, err := redeemRechargeCard(db, customer.ID, card.CodeHash, promotionTestAt); err != nil {
		t.Fatal(err)
	}
	promotionAssertBalance(t, db, customer.ID, math.MaxInt, 0)
	promotionAssertBalance(t, db, agent.ID, math.MaxInt, 0)
}

func TestPromotionSettingsPersistRechargePackagesJSON(t *testing.T) {
	db := promotionTestDB(t)
	packagesJSON := `[{"credits":10000,"url":"https://shop.example/large"},{"credits":2000,"url":"https://shop.example/medium"},{"credits":1000,"url":"https://shop.example/small"},{"credits":200,"url":"https://shop.example/mini"}]`
	settings := model.PromotionSettings{ID: 1, RechargePackagesJSON: packagesJSON}
	if err := db.Create(&settings).Error; err != nil {
		t.Fatal(err)
	}
	var saved model.PromotionSettings
	if err := db.First(&saved, "id = ?", 1).Error; err != nil {
		t.Fatal(err)
	}
	if saved.RechargePackagesJSON != packagesJSON {
		t.Fatalf("saved recharge packages = %q", saved.RechargePackagesJSON)
	}
}

func TestRechargeCardInventoryFiltersPaginatesAndHidesHashes(t *testing.T) {
	db := promotionTestDB(t)
	unusedA := model.RechargeCard{ID: "card-unused-a", CodeHash: "secret-a", Batch: "batch-a", Credits: 200, CreatedAt: "2026-10-20"}
	unusedB := model.RechargeCard{ID: "card-unused-b", CodeHash: "secret-b", Batch: "batch-b", Credits: 1000, CreatedAt: "2026-10-21"}
	redeemed := model.RechargeCard{ID: "card-used", CodeHash: "secret-used", Batch: "batch-a", Credits: 2000, CreatedAt: "2026-10-22"}
	if err := createRechargeCards(db, []model.RechargeCard{unusedA, unusedB, redeemed}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.RechargeCard{}).Where("id = ?", redeemed.ID).Updates(map[string]any{"redeemed_by": "user-1", "redeemed_at": promotionTestAt}).Error; err != nil {
		t.Fatal(err)
	}

	items, total, err := listRechargeCards(db, model.Query{Type: "unused", Page: 1, PageSize: 1})
	if err != nil || total != 2 || len(items) != 1 || items[0].ID != unusedB.ID || items[0].Status != "未兑换" {
		t.Fatalf("unused first page = %+v total=%d error=%v", items, total, err)
	}
	items, total, err = listRechargeCards(db, model.Query{Type: "redeemed", Keyword: "batch-a", Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != redeemed.ID || items[0].Status != "已兑换" {
		t.Fatalf("redeemed batch search = %+v total=%d error=%v", items, total, err)
	}
	payload, err := json.Marshal(items[0])
	if err != nil || strings.Contains(string(payload), "secret-used") || strings.Contains(string(payload), "codeHash") {
		t.Fatalf("inventory response exposed card secret: %s (%v)", payload, err)
	}
}
