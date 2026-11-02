package repository

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
)

func TestInvitationDrawRequiresOwnBoundInvitee(t *testing.T) {
	db := promotionTestDB(t)
	inviter := billingTestUser(t, db, 0)
	invitee := promotionTestCustomer(t, db, inviter.ID, 0)
	other := billingTestUser(t, db, 0)
	if _, err := drawPromotionInvitation(db, inviter.ID, invitee.ID, 10, promotionTestAt); !errors.Is(err, ErrPromotionPhone) {
		t.Fatalf("unbound draw: %v", err)
	}
	promotionTestAccount(t, db, invitee.ID, "none", 0)
	if _, err := drawPromotionInvitation(db, other.ID, invitee.ID, 10, promotionTestAt); !errors.Is(err, ErrPromotionInvite) {
		t.Fatalf("foreign draw: %v", err)
	}
	for _, amount := range []int{9, 51} {
		if _, err := drawPromotionInvitation(db, inviter.ID, invitee.ID, amount, promotionTestAt); !errors.Is(err, ErrPromotionCredits) {
			t.Fatalf("invalid amount %d: %v", amount, err)
		}
	}
}

func TestInvitationDrawIsAtomicAndRetriesReturnSameAmount(t *testing.T) {
	db := promotionTestDB(t)
	inviter := billingTestUser(t, db, 7)
	invitee := promotionTestCustomer(t, db, inviter.ID, 0)
	promotionTestAccount(t, db, invitee.ID, "none", 0)
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			amount, err := drawPromotionInvitation(db, inviter.ID, invitee.ID, 25, promotionTestAt)
			if err != nil || amount != 25 {
				t.Errorf("draw=%d err=%v", amount, err)
			}
		}()
	}
	wg.Wait()
	amount, err := drawPromotionInvitation(db, inviter.ID, invitee.ID, 50, promotionTestAt)
	if err != nil || amount != 25 {
		t.Fatalf("retry=%d err=%v", amount, err)
	}
	promotionAssertBalance(t, db, inviter.ID, 32, 0)
	promotionAssertCount(t, db, &model.CreditLog{}, "user_id = ? AND related_id = ? AND type = ?",
		[]any{inviter.ID, invitee.ID, "invite_reward"}, 1)
	items, total, err := listPromotionInvitations(db, inviter.ID, model.Query{Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("list=%v total=%d err=%v", items, total, err)
	}
	if !items[0].PhoneBound || items[0].LotteryCredits != 25 || items[0].DrawnAt == "" {
		t.Fatalf("invitation=%+v", items[0])
	}
	_, total, err = listPromotionInvitations(db, invitee.ID, model.Query{})
	if err != nil || total != 0 {
		t.Fatalf("foreign list total=%d err=%v", total, err)
	}
}

func TestInvitationDrawLedgerFailureRollsBack(t *testing.T) {
	db := promotionTestDB(t)
	inviter := billingTestUser(t, db, 0)
	invitee := promotionTestCustomer(t, db, inviter.ID, 0)
	promotionTestAccount(t, db, invitee.ID, "none", 0)
	promotionRejectLogs(t, db, "invite_reward")
	if _, err := drawPromotionInvitation(db, inviter.ID, invitee.ID, 50, promotionTestAt); err == nil {
		t.Fatal("draw ignored ledger failure")
	}
	promotionAssertBalance(t, db, inviter.ID, 0, 0)
}

func TestPhoneCannotBindTwoAccounts(t *testing.T) {
	db := promotionTestDB(t)
	first := billingTestUser(t, db, 0)
	second := billingTestUser(t, db, 0)
	phone := "13812345678"
	for _, user := range []model.User{first, second} {
		row := model.PhoneVerification{UserID: user.ID, Phone: phone, CodeHash: "digest",
			ExpiresAt: time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := consumePhoneVerification(db, first.ID, phone, 100, 5, func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if err := consumePhoneVerification(db, second.ID, phone, 100, 5, func(string) bool { return true }); !errors.Is(err, ErrPhoneVerificationTaken) {
		t.Fatalf("duplicate phone: %v", err)
	}
	promotionAssertBalance(t, db, second.ID, 0, 0)
}
