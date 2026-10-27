package repository

import (
	"fmt"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestListUserCreditLogsScopesAndPaginates(t *testing.T) {
	db := billingTestDB(t)
	owner := billingTestUser(t, db, 100)
	other := billingTestUser(t, db, 200)
	logs := []model.CreditLog{
		{ID: "owner-old", UserID: owner.ID, Amount: 5, Balance: 105, CreatedAt: "2026-01-01T00:00:00Z"},
		{ID: "owner-new", UserID: owner.ID, Amount: -2, Balance: 103, CreatedAt: "2026-01-03T00:00:00Z"},
		{ID: "owner-mid", UserID: owner.ID, Amount: 1, Balance: 104, CreatedAt: "2026-01-02T00:00:00Z"},
		{ID: "other-only", UserID: other.ID, Amount: 99, Balance: 299, CreatedAt: "2026-01-04T00:00:00Z"},
	}
	if err := db.Create(&logs).Error; err != nil {
		t.Fatal(err)
	}

	items, total, err := listUserCreditLogs(db, owner.ID, model.Query{Page: 2, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(items) != 1 || items[0].ID != "owner-old" {
		t.Fatalf("page 2 = %v, total %d; want owner-old only, total 3", items, total)
	}
	items, total, err = listUserCreditLogs(db, owner.ID, model.Query{Page: 1, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(items) != 2 || items[0].ID != "owner-new" || items[1].ID != "owner-mid" {
		t.Fatalf("page 1 = %v, total %d; want newest owner entries, total 3", items, total)
	}
	for _, item := range items {
		if item.UserID != owner.ID {
			t.Fatalf("returned foreign account log %q", fmt.Sprint(item.ID))
		}
	}
}
