package repository

import (
    "encoding/json"
    "errors"
    "sync"
    "testing"

    "github.com/CrowWizard/canvas/model"
    "github.com/google/uuid"
    "gorm.io/gorm"
)

func showcasePurchaseDB(t *testing.T) *gorm.DB {
    t.Helper()
    db := billingTestDB(t)
    if err := db.AutoMigrate(&model.ShowcaseWork{}, &model.ShowcaseClone{}, &model.CanvasProject{},
        &model.Flow{}, &model.FlowVersion{}, &model.StorageObjectRef{},
        &model.ImageGenerationLog{}, &model.VideoGenerationLog{}); err != nil { t.Fatal(err) }
    return db
}

func showcasePurchaseWork(t *testing.T, db *gorm.DB, owner string, price int) model.ShowcaseWork {
    t.Helper()
    work := model.ShowcaseWork{ID: uuid.NewString(), OwnerUserID: owner, Price: price}
    if err := db.Create(&work).Error; err != nil { t.Fatal(err) }
    return work
}

func showcasePurchase(t *testing.T, db *gorm.DB, workID, userID string) (string, error) {
    t.Helper()
    project := model.CanvasProject{ID: uuid.NewString(), UserID: userID, CreatedAt: promotionTestAt}
    flow := model.Flow{ID: uuid.NewString(), UserID: userID, ProjectID: project.ID, Revision: 1}
    return createShowcasePurchase(db, workID, project, flow, nil, nil, nil)
}

func TestShowcasePurchaseConcurrentOnce(t *testing.T) {
    db := showcasePurchaseDB(t)
    buyer, author := billingTestUser(t, db, 100), billingTestUser(t, db, 5)
    db.Model(&model.User{}).Where("id IN ?", []string{buyer.ID, author.ID}).Update("role", model.UserRoleUser)
    work := showcasePurchaseWork(t, db, author.ID, 12)
    var wg sync.WaitGroup
    ids := make(chan string, 8)
    failures := make(chan error, 8)
    for i := 0; i < 8; i++ {
        wg.Add(1)
        go func() { defer wg.Done(); id, err := showcasePurchase(t, db, work.ID, buyer.ID); ids <- id; failures <- err }()
    }
    wg.Wait()
    close(ids); close(failures)
    for err := range failures { if err != nil { t.Fatal(err) } }
    first := ""
    for id := range ids { if first == "" { first = id }; if id != first { t.Fatal("duplicate clone") } }
    promotionAssertBalance(t, db, buyer.ID, 88, 0)
    promotionAssertBalance(t, db, author.ID, 17, 0)
    promotionAssertCount(t, db, &model.ShowcaseClone{}, "user_id = ?", []any{buyer.ID}, 1)
    promotionAssertCount(t, db, &model.CanvasProject{}, "user_id = ?", []any{buyer.ID}, 1)
    promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ?", []any{work.ID}, 2)
}

func TestShowcasePurchaseFrozenBalanceAndLedgerRollback(t *testing.T) {
    db := showcasePurchaseDB(t)
    buyer, author := billingTestUser(t, db, 20), billingTestUser(t, db, 5)
    db.Model(&model.User{}).Where("id IN ?", []string{buyer.ID, author.ID}).Update("role", model.UserRoleUser)
    work := showcasePurchaseWork(t, db, author.ID, 12)
    db.Model(&buyer).Update("frozen_credits", 10)
    if _, err := showcasePurchase(t, db, work.ID, buyer.ID); !errors.Is(err, ErrBillingInsufficientCredits) {
        t.Fatalf("want insufficient available credits, got %v", err)
    }
    db.Model(&buyer).Update("frozen_credits", 0)
    promotionRejectLogs(t, db, "showcase_income")
    if _, err := showcasePurchase(t, db, work.ID, buyer.ID); err == nil { t.Fatal("ledger failure accepted") }
    promotionAssertBalance(t, db, buyer.ID, 20, 0)
    promotionAssertBalance(t, db, author.ID, 5, 0)
    promotionAssertCount(t, db, &model.ShowcaseClone{}, "user_id = ?", []any{buyer.ID}, 0)
    promotionAssertCount(t, db, &model.CanvasProject{}, "user_id = ?", []any{buyer.ID}, 0)
    promotionAssertCount(t, db, &model.CreditLog{}, "related_id = ?", []any{work.ID}, 0)
}

func TestShowcasePurchaseFreeSelfAndDeletedClone(t *testing.T) {
    db := showcasePurchaseDB(t)
    author := billingTestUser(t, db, 0)
    db.Model(&author).Update("role", model.UserRoleUser)
    work := showcasePurchaseWork(t, db, author.ID, 12)
    id, err := showcasePurchase(t, db, work.ID, author.ID)
    if err != nil { t.Fatal(err) }
    if err := db.Model(&model.CanvasProject{}).Where("id = ?", id).Update("deleted_at", promotionTestAt).Error; err != nil { t.Fatal(err) }
    again, err := showcasePurchase(t, db, work.ID, author.ID)
    if err != nil || again != id { t.Fatalf("deleted clone must not charge again: %s %v", again, err) }
    buyer := billingTestUser(t, db, 0)
    db.Model(&buyer).Update("role", model.UserRoleUser)
    free := showcasePurchaseWork(t, db, author.ID, 0)
    if _, err := showcasePurchase(t, db, free.ID, buyer.ID); err != nil { t.Fatal(err) }
    promotionAssertBalance(t, db, author.ID, 0, 0)
    promotionAssertCount(t, db, &model.CreditLog{}, "user_id = ?", []any{author.ID}, 0)
}

func TestShowcasePurchaseWorkbenchDestination(t *testing.T) {
    db := showcasePurchaseDB(t)
    for _, kind := range []string{"image", "video"} {
        buyer, author := billingTestUser(t, db, 100), billingTestUser(t, db, 0)
        db.Model(&model.User{}).Where("id IN ?", []string{buyer.ID, author.ID}).Update("role", model.UserRoleUser)
        work := showcasePurchaseWork(t, db, author.ID, 12)
        if err := db.Model(&work).Update("type", kind).Error; err != nil { t.Fatal(err) }
        id := uuid.NewString()
        project := model.CanvasProject{ID: id, UserID: buyer.ID, CreatedAt: promotionTestAt}
        payload := json.RawMessage(`{"id":"` + id + `","status":"成功"}`)
        confirmed, err := createShowcasePurchase(db, work.ID, project, model.Flow{}, nil, nil, nil, payload)
        if err != nil || confirmed != id { t.Fatalf("history clone failed: %s %v", confirmed, err) }
        project.ID = uuid.NewString()
        again, err := createShowcasePurchase(db, work.ID, project, model.Flow{}, nil, nil, nil, payload)
        if err != nil || again != id { t.Fatalf("repeat clone changed destination: %s %v", again, err) }
        var clone model.ShowcaseClone
        if err := db.First(&clone, "user_id = ? AND work_id = ?", buyer.ID, work.ID).Error; err != nil {
            t.Fatal(err)
        }
        if clone.LogID != id || clone.ProjectID != "" { t.Fatal("media clone created canvas destination") }
        promotionAssertCount(t, db, &model.CanvasProject{}, "user_id = ?", []any{buyer.ID}, 0)
        var logModel any = &model.ImageGenerationLog{}
        if kind == "video" { logModel = &model.VideoGenerationLog{} }
        promotionAssertCount(t, db, logModel, "user_id = ?", []any{buyer.ID}, 1)
        promotionAssertBalance(t, db, buyer.ID, 88, 0)
        promotionAssertBalance(t, db, author.ID, 12, 0)
    }
}
