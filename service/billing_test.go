package service

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func TestNilModelBillingIsDeliberatelyUnbilled(t *testing.T) {
	var billing *ModelBilling
	if billing.ID() != "" || billing.Credits() != 0 {
		t.Fatal("nil BYOK billing exposed a charge or debit")
	}
	if err := billing.Settle(model.BillingUsage{}); err != nil {
		t.Fatal(err)
	}
	if err := billing.SettleResponse([]byte("not a provider response"), "application/json"); err != nil {
		t.Fatal(err)
	}
	if err := billing.Refund(""); err != nil {
		t.Fatal(err)
	}
	if err := billing.Hold(""); err != nil {
		t.Fatal(err)
	}
}

func TestModelBillingCreditsReportsOnlyCommittedActualDebit(t *testing.T) {
	for _, status := range []model.BillingStatus{
		model.BillingReserved, model.BillingAwaitingUsage, model.BillingAwaitingPayment,
		model.BillingSettled, model.BillingRefunded,
	} {
		billing := &ModelBilling{Charge: model.BillingCharge{ID: "bill", Status: status, ReservedCredits: 20, ActualCredits: 7}}
		want := 0
		if status == model.BillingSettled {
			want = 7
		}
		if billing.Credits() != want || billing.ID() != "bill" {
			t.Fatalf("status=%s: credits=%d, want=%d, id=%q", status, billing.Credits(), want, billing.ID())
		}
	}
}

func TestBillingBusinessErrorsHaveSafeActionableMessages(t *testing.T) {
	for _, err := range []error{
		repository.ErrBillingUserNotFound, repository.ErrBillingNotFound,
		repository.ErrBillingInsufficientCredits, repository.ErrBillingAwaitingPayment,
		repository.ErrBillingBalanceBelowFrozen, repository.ErrBillingInvariant,
	} {
		safe, ok := billingServiceError(err).(interface{ SafeMessage() string })
		if !ok || safe.SafeMessage() == "" {
			t.Fatalf("billing error %v has no safe message", err)
		}
	}
	if err := billingServiceError(nil); err != nil {
		t.Fatal(err)
	}
}

func TestPublicUserSeparatesTotalFrozenAndAvailableCredits(t *testing.T) {
	user := model.PublicUser(model.User{Credits: 100, FrozenCredits: 35})
	if user.Credits != 100 || user.FrozenCredits != 35 || user.AvailableCredits != 65 {
		t.Fatalf("public balances = %+v", user)
	}
}
