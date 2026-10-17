package repository

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestReconciledUnsubmittedVideoCanBeDeletedWithoutLosingBilling(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	user := billingTestUser(t, db, 100)
	charge, err := reserveBillingCharge(db, billingTestCharge(user.ID, 10))
	if err != nil {
		t.Fatal(err)
	}
	task := model.VideoTask{ID: uuid.NewString(), UserID: user.ID, Status: "processing", BillingID: charge.ID}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if err := deleteUserVideoTask(db, user.ID, task.ID); err == nil {
		t.Fatal("unresolved reservation could lose its only task record")
	}
	if _, err := refundBillingCharge(db, charge.ID, "provider confirmed no accepted task", charge.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if err := deleteUserVideoTask(db, user.ID, task.ID); err != nil {
		t.Fatalf("reconciled unsubmitted task cannot be cleared: %v", err)
	}
	if err := db.First(&model.VideoTask{}, "id = ?", task.ID).Error; err != gorm.ErrRecordNotFound {
		t.Fatalf("task not removed: %v", err)
	}
	var preserved model.BillingCharge
	if err := db.First(&preserved, "id = ?", charge.ID).Error; err != nil || preserved.Status != model.BillingRefunded {
		t.Fatalf("billing history lost or changed: %+v %v", preserved, err)
	}
	billingAssertBalance(t, db, user.ID, 100, 0)
}

func TestVideoWithLiveProviderIDCannotBeDeletedByRefundAlone(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	user := billingTestUser(t, db, 100)
	charge, err := reserveBillingCharge(db, billingTestCharge(user.ID, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := refundBillingCharge(db, charge.ID, "operator review", charge.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	task := model.VideoTask{ID: uuid.NewString(), UserID: user.ID, Status: "processing", BillingID: charge.ID, UpstreamTaskID: "provider-still-running"}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if err := deleteUserVideoTask(db, user.ID, task.ID); err == nil {
		t.Fatal("task with a live provider identifier was deleted")
	}
	if err := db.First(&model.VideoTask{}, "id = ?", task.ID).Error; err != nil {
		t.Fatal("live task was removed", err)
	}
}

func TestManuallySettledUnsubmittedVideoDeletionDoesNotRefundPaidCredits(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.VideoTask{}); err != nil {
		t.Fatal(err)
	}
	user := billingTestUser(t, db, 100)
	charge, err := reserveBillingCharge(db, billingTestCharge(user.ID, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settleBillingCharge(db, charge.ID, `{"reported":true}`, 3, "confirmed actual provider usage", charge.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	task := model.VideoTask{ID: uuid.NewString(), UserID: user.ID, Status: "processing", BillingID: charge.ID}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if err := deleteUserVideoTask(db, user.ID, task.ID); err != nil {
		t.Fatal(err)
	}
	billingAssertBalance(t, db, user.ID, 97, 0)
	var preserved model.BillingCharge
	if err := db.First(&preserved, "id = ?", charge.ID).Error; err != nil || preserved.Status != model.BillingSettled || preserved.ActualCredits != 3 {
		t.Fatalf("paid invoice was lost or refunded: %+v %v", preserved, err)
	}
}
