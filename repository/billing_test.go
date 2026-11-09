package repository

import (
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// These tests use real PostgreSQL row locks and constraints. The explicitly
// supplied test database gets a unique schema; application DB() is never called.
func billingTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("BILLING_TEST_DATABASE_DSN"))
	if dsn == "" {
		t.Skip("BILLING_TEST_DATABASE_DSN is required for PostgreSQL ledger tests")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	baseSQL := stdlib.OpenDB(*cfg)
	base, err := gorm.Open(postgres.New(postgres.Config{Conn: baseSQL}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		_ = baseSQL.Close()
		t.Fatal(err)
	}
	schema := "billing_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if err := base.Exec("CREATE SCHEMA " + quotedSchema).Error; err != nil {
		_ = baseSQL.Close()
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	testSQL := stdlib.OpenDB(*cfg)
	testSQL.SetMaxOpenConns(20)
	t.Cleanup(func() {
		_ = testSQL.Close()
		if err := base.Exec("DROP SCHEMA " + quotedSchema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
		_ = baseSQL.Close()
	})
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: testSQL}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.BillingCharge{}, &model.CreditLog{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func billingTestUser(t *testing.T, db *gorm.DB, credits int) model.User {
	t.Helper()
	id := uuid.NewString()
	user := model.User{ID: id, Username: id, AffCode: id, Credits: credits, Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	return user
}

func billingTestCharge(userID string, reserve int) model.BillingCharge {
	return model.BillingCharge{
		ID: uuid.NewString(), UserID: userID, Model: "test-model", Type: model.AIModelType("text"),
		Endpoint: "/test", ReservedCredits: reserve, PricingJSON: `{"snapshot":true}`,
		RequestJSON: `{"count":1}`, CreatedAt: "2026-10-16T00:00:00Z", UpdatedAt: "2026-10-16T00:00:00Z",
	}
}

func billingAssertBalance(t *testing.T, db *gorm.DB, id string, credits, frozen int) {
	t.Helper()
	var user model.User
	if err := db.First(&user, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if user.Credits != credits || user.FrozenCredits != frozen {
		t.Fatalf("balance = %d, frozen = %d; want %d/%d", user.Credits, user.FrozenCredits, credits, frozen)
	}
	var charges []model.BillingCharge
	if err := db.Where("user_id = ?", id).Find(&charges).Error; err != nil {
		t.Fatal(err)
	}
	totalFrozen := 0
	for _, charge := range charges {
		if !billingTerminal(charge.Status) {
			totalFrozen += charge.ReservedCredits
		}
	}
	if totalFrozen != user.FrozenCredits || !validBillingBalance(user) {
		t.Fatalf("ledger invariant: charge reservations=%d, account=%+v", totalFrozen, user)
	}
}

func TestBillingConcurrentReservationsAndDuplicateFinalization(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 100)
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := reserveBillingCharge(db, billingTestCharge(user.ID, 7))
			if err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, ErrBillingInsufficientCredits) {
				t.Errorf("reservation failed: %v", err)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 14 {
		t.Fatalf("accepted = %d, want 14", accepted.Load())
	}
	billingAssertBalance(t, db, user.ID, 100, 98)
	var charges []model.BillingCharge
	if err := db.Where("user_id = ?", user.ID).Order("id").Find(&charges).Error; err != nil {
		t.Fatal(err)
	}
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			charge, err := settleBillingCharge(db, charges[0].ID, `{"reported":true,"outputTokens":5}`, 5, "", "settled")
			if err != nil || charge.Status != model.BillingSettled {
				t.Errorf("settle: status=%s, error=%v", charge.Status, err)
			}
		}()
	}
	wg.Wait()
	billingAssertBalance(t, db, user.ID, 95, 91)
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := refundBillingCharge(db, charges[1].ID, "provider rejected", "refunded"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	// A contradictory late callback cannot refund a settled charge or debit a
	// refunded one, and terminal retries do not create more logs.
	if _, err := refundBillingCharge(db, charges[0].ID, "late rejection", "late"); err != nil {
		t.Fatal(err)
	}
	if _, err := settleBillingCharge(db, charges[1].ID, `{"reported":true}`, 99, "", "late"); err != nil {
		t.Fatal(err)
	}
	billingAssertBalance(t, db, user.ID, 95, 84)
	var settleCount, refundCount int64
	if err := db.Model(&model.CreditLog{}).Where("related_id = ? AND type = ?", charges[0].ID, model.CreditLogTypeAISettle).Count(&settleCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.CreditLog{}).Where("related_id = ? AND type = ?", charges[1].ID, model.CreditLogTypeAIRefund).Count(&refundCount).Error; err != nil {
		t.Fatal(err)
	}
	if settleCount != 1 || refundCount != 1 {
		t.Fatalf("final logs = settle:%d refund:%d; want 1 each", settleCount, refundCount)
	}
	var settlement model.CreditLog
	if err := db.Where("related_id = ? AND type = ?", charges[0].ID, model.CreditLogTypeAISettle).First(&settlement).Error; err != nil {
		t.Fatal(err)
	}
	if settlement.Amount != 5 || settlement.FrozenChange != -7 || settlement.Balance != 95 || settlement.FrozenBalance != 91 {
		t.Fatalf("settlement log = %+v", settlement)
	}
}

func TestBillingConcurrentSettlementAndRefundHaveOneTerminalWinner(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 50)
	charge, err := reserveBillingCharge(db, billingTestCharge(user.ID, 12))
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			var err error
			if i%2 == 0 {
				_, err = settleBillingCharge(db, charge.ID, `{"reported":true}`, 7, "", "settle")
			} else {
				_, err = refundBillingCharge(db, charge.ID, "confirmed rejection", "refund")
			}
			if err != nil {
				t.Error(err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if err := db.First(&charge, "id = ?", charge.ID).Error; err != nil {
		t.Fatal(err)
	}
	wantCredits := 50
	if charge.Status == model.BillingSettled {
		wantCredits = 43
	} else if charge.Status != model.BillingRefunded {
		t.Fatalf("no terminal winner: %+v", charge)
	}
	billingAssertBalance(t, db, user.ID, wantCredits, 0)
	var terminalLogs int64
	if err := db.Model(&model.CreditLog{}).Where("related_id = ? AND type IN ?", charge.ID,
		[]model.CreditLogType{model.CreditLogTypeAISettle, model.CreditLogTypeAIRefund}).Count(&terminalLogs).Error; err != nil {
		t.Fatal(err)
	}
	if terminalLogs != 1 {
		t.Fatalf("terminal logs=%d, want exactly one", terminalLogs)
	}
}

func TestBillingPendingPaymentBlocksNewRequestsAndRetainsActualUsage(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 20)
	charge, err := reserveBillingCharge(db, billingTestCharge(user.ID, 8))
	if err != nil {
		t.Fatal(err)
	}
	usage := `{"reported":true,"outputTokens":25}`
	charge, err = settleBillingCharge(db, charge.ID, usage, 25, "", "awaiting")
	if err != nil || charge.Status != model.BillingAwaitingPayment || charge.ActualCredits != 25 || charge.UsageJSON != usage {
		t.Fatalf("pending charge=%+v, err=%v", charge, err)
	}
	billingAssertBalance(t, db, user.ID, 20, 8)
	if _, err := reserveBillingCharge(db, billingTestCharge(user.ID, 0)); !errors.Is(err, ErrBillingAwaitingPayment) {
		t.Fatalf("new request error = %v, want awaiting payment", err)
	}
	charge, err = holdBillingCharge(db, charge.ID, "late timeout", "later", "")
	if err != nil || charge.Status != model.BillingAwaitingPayment || charge.UsageJSON != usage {
		t.Fatalf("late hold changed established charge: %+v, %v", charge, err)
	}
	if _, err := adjustUserCredits(db, user.ID, 7, "adjust"); !errors.Is(err, ErrBillingBalanceBelowFrozen) {
		t.Fatalf("undercutting frozen balance error = %v", err)
	}
	if _, err := adjustUserCredits(db, user.ID, 30, "topup"); err != nil {
		t.Fatal(err)
	}
	// Automatic duplicate data cannot replace an already known fee with zero.
	charge, err = settleBillingCharge(db, charge.ID, `{"reported":true}`, 0, "", "settled")
	if err != nil || charge.Status != model.BillingSettled || charge.ActualCredits != 25 || charge.UsageJSON != usage {
		t.Fatalf("retried charge=%+v, err=%v", charge, err)
	}
	billingAssertBalance(t, db, user.ID, 5, 0)
}

func TestCleanupUserFrozenBillingChargesReleasesAllReservationsAndLegacyFrozenBalance(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 100)
	first, err := reserveBillingCharge(db, billingTestCharge(user.ID, 12))
	if err != nil {
		t.Fatal(err)
	}
	second, err := reserveBillingCharge(db, billingTestCharge(user.ID, 8))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.User{}).Where("id = ?", user.ID).Update("frozen_credits", 25).Error; err != nil {
		t.Fatal(err)
	}

	charges, err := cleanupUserFrozenBillingCharges(db, user.ID, "cleanup", "admin cleanup")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{first.ID: false, second.ID: false}
	for _, charge := range charges {
		if charge.Status != model.BillingRefunded {
			t.Fatalf("charge not refunded: %+v", charge)
		}
		if _, ok := ids[charge.ID]; !ok {
			t.Fatalf("unexpected charge returned: %s", charge.ID)
		}
		ids[charge.ID] = true
	}
	if len(charges) != 2 || !ids[first.ID] || !ids[second.ID] {
		t.Fatalf("released charges = %+v", charges)
	}
	billingAssertBalance(t, db, user.ID, 100, 0)
	var refunded int64
	if err := db.Model(&model.BillingCharge{}).Where("user_id = ? AND status = ?", user.ID, model.BillingRefunded).Count(&refunded).Error; err != nil {
		t.Fatal(err)
	}
	if refunded != 2 {
		t.Fatalf("refunded charges = %d, want 2", refunded)
	}
	var logs int64
	if err := db.Model(&model.CreditLog{}).Where("user_id = ? AND type = ?", user.ID, model.CreditLogTypeManualUnfreeze).Count(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if logs != 3 {
		t.Fatalf("manual cleanup logs = %d, want 3", logs)
	}
	var orphanLog model.CreditLog
	if err := db.Where("user_id = ? AND frozen_change = ? AND related_id = ''", user.ID, -5).First(&orphanLog).Error; err != nil {
		t.Fatalf("legacy frozen balance cleanup log missing: %v", err)
	}
	if _, err := settleBillingCharge(db, first.ID, `{"late":true}`, 10, "", "late callback"); err != nil {
		t.Fatalf("late settlement after cleanup: %v", err)
	}
	billingAssertBalance(t, db, user.ID, 100, 0)
	other := billingTestUser(t, db, 20)
	otherCharge, err := reserveBillingCharge(db, billingTestCharge(other.ID, 6))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := cleanupUserFrozenBillingCharges(db, user.ID, "cleanup-again", "admin cleanup"); err != nil || len(got) != 0 {
		t.Fatalf("idempotent cleanup = %d, %v", len(got), err)
	}
	billingAssertBalance(t, db, other.ID, 20, 6)
	var otherPending int64
	if err := db.Model(&model.BillingCharge{}).Where("id = ? AND status = ?", otherCharge.ID, model.BillingReserved).Count(&otherPending).Error; err != nil {
		t.Fatal(err)
	}
	if otherPending != 1 {
		t.Fatalf("other user's charge status count = %d, want 1", otherPending)
	}
}

func TestBillingMissingUsageRemainsFrozenUntilExplicitRefund(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 15)
	charge, err := reserveBillingCharge(db, billingTestCharge(user.ID, 12))
	if err != nil {
		t.Fatal(err)
	}
	charge, err = holdBillingCharge(db, charge.ID, "missing usage", "held", `{"reported":false}`)
	if err != nil || charge.Status != model.BillingAwaitingUsage || charge.UsageJSON != `{"reported":false}` {
		t.Fatalf("held charge=%+v, err=%v", charge, err)
	}
	billingAssertBalance(t, db, user.ID, 15, 12)
	if _, err := reserveBillingCharge(db, billingTestCharge(user.ID, 4)); !errors.Is(err, ErrBillingInsufficientCredits) {
		t.Fatalf("unreported usage released funds: %v", err)
	}
	for range 3 {
		if _, err := refundBillingCharge(db, charge.ID, "admin confirmed provider rejection", "refund"); err != nil {
			t.Fatal(err)
		}
	}
	billingAssertBalance(t, db, user.ID, 15, 0)
}

func TestBillingStaleProfileSaveCannotOverwriteMoney(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 50)
	stale := user
	if _, err := reserveBillingCharge(db, billingTestCharge(user.ID, 20)); err != nil {
		t.Fatal(err)
	}
	stale.DisplayName = "new profile"
	stale.Credits = 1000
	stale.FrozenCredits = 0
	saved, err := saveUser(db, stale)
	if err != nil || saved.Credits != 50 || saved.FrozenCredits != 20 || saved.DisplayName != "new profile" {
		t.Fatalf("saved profile=%+v, error=%v", saved, err)
	}
	if _, err := adjustUserCredits(db, user.ID, 60, "adjust"); err != nil {
		t.Fatal(err)
	}
	if _, err := saveUser(db, stale); err != nil {
		t.Fatal(err)
	}
	billingAssertBalance(t, db, user.ID, 60, 20)
	newID := uuid.NewString()
	created, err := saveUser(db, model.User{ID: newID, Username: newID, AffCode: newID, Credits: 999, FrozenCredits: 10})
	if err != nil || created.Credits != 0 || created.FrozenCredits != 0 {
		t.Fatalf("new profile minted balance: %+v, error=%v", created, err)
	}
}

func TestBillingLogFailureRollsBackEveryMonetaryMutation(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 100)
	charge := billingTestCharge(user.ID, 40)
	if err := db.Exec("ALTER TABLE credit_logs ADD CONSTRAINT reject_test_event CHECK (type <> 'ai_freeze')").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := reserveBillingCharge(db, charge); err == nil {
		t.Fatal("reservation succeeded although freeze log failed")
	}
	billingAssertBalance(t, db, user.ID, 100, 0)
	if err := db.Exec("ALTER TABLE credit_logs DROP CONSTRAINT reject_test_event").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := reserveBillingCharge(db, charge); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("ALTER TABLE credit_logs ADD CONSTRAINT reject_test_event CHECK (type <> 'ai_settle')").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := settleBillingCharge(db, charge.ID, `{"reported":true}`, 30, "", "settle"); err == nil {
		t.Fatal("settlement succeeded although debit log failed")
	}
	billingAssertBalance(t, db, user.ID, 100, 40)
	var current model.BillingCharge
	if err := db.First(&current, "id = ?", charge.ID).Error; err != nil || current.Status != model.BillingReserved || current.UsageJSON != "" {
		t.Fatalf("failed settlement changed charge: %+v, %v", current, err)
	}
	if err := db.Exec("ALTER TABLE credit_logs DROP CONSTRAINT reject_test_event").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("ALTER TABLE credit_logs ADD CONSTRAINT reject_test_event CHECK (type <> 'ai_refund')").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := refundBillingCharge(db, charge.ID, "rejected", "refund"); err == nil {
		t.Fatal("refund succeeded although refund log failed")
	}
	billingAssertBalance(t, db, user.ID, 100, 40)
	if err := db.Exec("ALTER TABLE credit_logs DROP CONSTRAINT reject_test_event").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("ALTER TABLE credit_logs ADD CONSTRAINT reject_test_event CHECK (type <> 'admin_adjust')").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := adjustUserCredits(db, user.ID, 200, "adjust"); err == nil {
		t.Fatal("adjustment succeeded although adjustment log failed")
	}
	billingAssertBalance(t, db, user.ID, 100, 40)
	var logs int64
	if err := db.Model(&model.CreditLog{}).Where("user_id = ?", user.ID).Count(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if logs != 1 {
		t.Fatalf("failed transactions leaked logs: got %d, want reservation only", logs)
	}
}

func TestClaimUsageReportDeliveryIsExclusive(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.UsageReportDelivery{}); err != nil {
		t.Fatal(err)
	}
	const workers = 16
	var wg sync.WaitGroup
	var mu sync.Mutex
	claims := 0
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			claimed, err := claimUsageReportDelivery(db, model.UsageReportDelivery{ID: uuid.NewString(), Kind: "daily", Period: "2025-01-03"}, "2025-01-03T00:00:00Z", "2025-01-02T23:58:00Z")
			if err != nil {
				errs <- err
				return
			}
			if claimed {
				mu.Lock()
				claims++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if claims != 1 {
		t.Fatalf("successful claims = %d, want 1", claims)
	}
}

func TestUsageReportDeliveryFailureCanBeReclaimed(t *testing.T) {
	db := billingTestDB(t)
	if err := db.AutoMigrate(&model.UsageReportDelivery{}); err != nil {
		t.Fatal(err)
	}
	first := model.UsageReportDelivery{ID: uuid.NewString(), Kind: "daily", Period: "2025-01-04"}
	claimed, err := claimUsageReportDelivery(db, first, "2025-01-04T00:00:00Z", "2025-01-03T23:58:00Z")
	if err != nil || !claimed {
		t.Fatalf("initial claim = %v, %v", claimed, err)
	}
	if err := db.Model(&model.UsageReportDelivery{}).Where("kind = ? AND period = ?", "daily", "2025-01-04").Updates(map[string]any{"claimed_at": "", "last_error": "HTTP 500"}).Error; err != nil {
		t.Fatal(err)
	}
	claimed, err = claimUsageReportDelivery(db, model.UsageReportDelivery{ID: uuid.NewString(), Kind: "daily", Period: "2025-01-04"}, "2025-01-04T00:01:00Z", "2025-01-03T23:59:00Z")
	if err != nil || !claimed {
		t.Fatalf("retry claim = %v, %v", claimed, err)
	}
}

func TestManualUnfreezeRequiresOneHourAndPreservesTotalBalance(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 100)
	old := time.Now().Add(-61 * time.Minute).UTC().Format(time.RFC3339Nano)
	charge := billingTestCharge(user.ID, 20)
	charge, err := reserveBillingCharge(db, charge)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.BillingCharge{}).Where("id = ?", charge.ID).Update("created_at", old).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := manualUnfreezeBillingCharge(db, charge.ID, time.Now().UTC().Format(time.RFC3339Nano), "核对确认失败"); err != nil {
		t.Fatal(err)
	}
	billingAssertBalance(t, db, user.ID, 100, 0)
	var log model.CreditLog
	if err := db.Where("related_id = ? AND type = ?", charge.ID, model.CreditLogTypeManualUnfreeze).First(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.Amount != 0 || log.FrozenChange != -20 || log.Balance != 100 {
		t.Fatalf("unexpected manual unfreeze log: %+v", log)
	}
	if _, err := manualUnfreezeBillingCharge(db, charge.ID, time.Now().UTC().Format(time.RFC3339Nano), "重复操作"); !errors.Is(err, ErrBillingAlreadySettled) {
		t.Fatalf("repeat unfreeze error = %v", err)
	}
}

func TestManualUnfreezeRejectsYoungCharge(t *testing.T) {
	db := billingTestDB(t)
	user := billingTestUser(t, db, 100)
	charge, err := reserveBillingCharge(db, billingTestCharge(user.ID, 20))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.BillingCharge{}).Where("id = ?", charge.ID).Update("created_at", time.Now().UTC().Format(time.RFC3339Nano)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := manualUnfreezeBillingCharge(db, charge.ID, time.Now().UTC().Format(time.RFC3339Nano), "test"); !errors.Is(err, ErrBillingTooYoung) {
		t.Fatalf("young charge error = %v", err)
	}
	billingAssertBalance(t, db, user.ID, 100, 20)
}
