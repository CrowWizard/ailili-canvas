package repository

import (
	"errors"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
)

func TestAdminVideoRefundRequiresDefinitiveFailureWithoutResults(t *testing.T) {
	charge := model.BillingCharge{ID: "bill", UserID: "user"}
	failed := model.VideoTask{ID: "task", BillingID: charge.ID, UserID: charge.UserID, Status: "failed", ProviderStatus: "failed"}
	for _, test := range []struct {
		name    string
		tasks   []model.VideoTask
		allowed bool
	}{
		{"no association", nil, false},
		{"normalized provider failure", []model.VideoTask{{BillingID: charge.ID, UserID: charge.UserID, Status: "processing", ProviderStatus: " FAILED "}}, true},
		{"provider failed", []model.VideoTask{failed}, true},
		{"processing", []model.VideoTask{{BillingID: charge.ID, UserID: charge.UserID, Status: "processing"}}, false},
		{"mixed failure and pending", []model.VideoTask{failed, {BillingID: charge.ID, UserID: charge.UserID, Status: "processing"}}, false},
		{"stored output blocks release", []model.VideoTask{{BillingID: charge.ID, UserID: charge.UserID, Status: "failed", StorageKey: "stored-result"}}, false},
		{"provider success local failure", []model.VideoTask{{BillingID: charge.ID, UserID: charge.UserID, Status: "failed", ProviderStatus: "completed"}}, false},
		{"failure but output exists", []model.VideoTask{{BillingID: charge.ID, UserID: charge.UserID, Status: "failed", VideoURL: "/result"}}, false},
		{"owner mismatch", []model.VideoTask{{BillingID: charge.ID, UserID: "another", Status: "failed"}}, false},
		{"unknown", []model.VideoTask{{BillingID: charge.ID, UserID: charge.UserID, Status: "mystery"}}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := AdminVideoRefundAllowed(charge, test.tasks); got != test.allowed {
				t.Fatalf("allowed=%v want=%v", got, test.allowed)
			}
		})
	}
}

func TestAdminVideoRefundAndReadProjection(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	user := billingTestUser(t, db, 100)
	if err := db.Model(&user).Update("display_name", "").Error; err != nil {
		t.Fatal(err)
	}
	input := billingTestCharge(user.ID, 10)
	input.Type = model.AIModelTypeVideo
	charge, err := reserveBillingCharge(db, input)
	if err != nil {
		t.Fatal(err)
	}
	task := model.VideoTask{ID: uuid.NewString(), UserID: user.ID, BillingID: charge.ID, Status: "processing", ProviderStatus: "processing"}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := refundAdminBillingCharge(db, charge.ID, "unconfirmed", "later"); !errors.Is(err, ErrBillingVideoRefundUnsafe) {
		t.Fatalf("processing refund: %v", err)
	}
	billingAssertBalance(t, db, user.ID, 100, 10)
	if err := db.Model(&task).Updates(map[string]any{"status": "processing", "provider_status": "completed"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := refundAdminBillingCharge(db, charge.ID, "local storage failed", "later"); !errors.Is(err, ErrBillingVideoRefundUnsafe) {
		t.Fatalf("successful provider refund: %v", err)
	}
	if err := db.Model(&task).Updates(map[string]any{"status": "failed", "provider_status": "failed"}).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := refundAdminBillingCharge(db, charge.ID, "provider confirmed failure", "later")
		if err != nil || got.Status != model.BillingRefunded {
			t.Fatalf("refund=%+v err=%v", got, err)
		}
	}
	billingAssertBalance(t, db, user.ID, 100, 0)
	var count int64
	if err := db.Model(&model.CreditLog{}).Where("related_id = ? AND type = ?", charge.ID, model.CreditLogTypeAIRefund).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("refund logs=%d err=%v", count, err)
	}
	bills, tasks, err := billingDetailsByIDs(db, []string{charge.ID})
	if err != nil || len(bills) != 1 || len(tasks) != 1 || bills[0].UserDisplayName != user.Username || tasks[0].BillingID != charge.ID {
		t.Fatalf("projection bills=%+v tasks=%+v err=%v", bills, tasks, err)
	}
	second, err := reserveBillingCharge(db, billingTestCharge(user.ID, 5))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settleBillingCharge(db, second.ID, `{"reported":true}`, 3, "confirmed", "later"); err != nil {
		t.Fatal(err)
	}
	if _, err := refundAdminBillingCharge(db, second.ID, "late refund", "later"); !errors.Is(err, ErrBillingAlreadySettled) {
		t.Fatalf("settled refund=%v", err)
	}
	billingAssertBalance(t, db, user.ID, 97, 0)
}

func TestAdminCreditFreezeFiltersNamesAndPagination(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 100)
	if err := db.Model(&user).Update("display_name", "冻结测试昵称").Error; err != nil {
		t.Fatal(err)
	}
	charge, err := reserveBillingCharge(db, billingTestCharge(user.ID, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := refundAdminBillingCharge(db, charge.ID, "confirmed rejection", "later"); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.CreditLog{ID: uuid.NewString(), UserID: user.ID, Type: model.CreditLogTypeAdminAdjust, CreatedAt: "later"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, keyword := range []string{user.ID, user.Username, "冻结测试昵称", charge.ID} {
		items, total, err := listCreditLogs(db, model.Query{Type: "freeze", Keyword: keyword, Page: 1, PageSize: 1})
		if err != nil || total != 2 || len(items) != 1 || items[0].UserDisplayName != "冻结测试昵称" {
			t.Fatalf("keyword=%q items=%+v total=%d err=%v", keyword, items, total, err)
		}
	}
	items, total, err := listCreditLogs(db, model.Query{Type: "ai_refund", Keyword: user.Username})
	if err != nil || total != 1 || len(items) != 1 || items[0].Type != model.CreditLogTypeAIRefund {
		t.Fatalf("refund filter items=%+v total=%d err=%v", items, total, err)
	}
	items, total, err = listCreditLogs(db, model.Query{Type: "ai_settle", Keyword: user.Username})
	if err != nil || total != 1 || len(items) != 1 || items[0].Type != model.CreditLogTypeAISettle || items[0].Amount != 3 || items[0].FrozenChange != -5 {
		t.Fatalf("settlement filter items=%+v total=%d err=%v", items, total, err)
	}
	items, total, err = listCreditLogs(db, model.Query{Type: "freeze", Keyword: "admin_adjust"})
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("keyword OR escaped freeze filter: %+v total=%d err=%v", items, total, err)
	}
	for _, keyword := range []string{user.Username, "冻结测试昵称"} {
		bills, count, err := listBillingCharges(db, model.Query{Keyword: keyword}, "refunded", "")
		if err != nil || count != 1 || len(bills) != 1 {
			t.Fatalf("billing name query %q: bills=%+v count=%d err=%v", keyword, bills, count, err)
		}
	}
	if _, count, err := listBillingCharges(db, model.Query{}, "frozen", ""); err != nil || count != 0 {
		t.Fatalf("refunded charge still frozen: count=%d err=%v", count, err)
	}
}
