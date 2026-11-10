package service

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestBillingRequestSourceLedger(t *testing.T) {
	dsn := os.Getenv("BILLING_TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("BILLING_TEST_DATABASE_DSN is required")
	}
	if os.Getenv("CANVAS_BILLING_SOURCE_CHILD") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestBillingRequestSourceLedger$", "-test.v")
		cmd.Env = append(os.Environ(), "CANVAS_BILLING_SOURCE_CHILD=1")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("billing subprocess: %v\n%s", err, output)
		}
		t.Logf("%s", output)
		return
	}
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(ctx)
	schema := "billing_source_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := connection.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer connection.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE")
	if parsed, err := url.Parse(dsn); err == nil && (parsed.Scheme == "postgres" || parsed.Scheme == "postgresql") {
		query := parsed.Query()
		query.Set("search_path", schema)
		parsed.RawQuery = query.Encode()
		dsn = parsed.String()
	} else {
		dsn += " search_path=" + schema
	}
	isolated, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	var actualSchema string
	err = isolated.QueryRow(ctx, "SELECT current_schema()").Scan(&actualSchema)
	isolated.Close(ctx)
	if err != nil || actualSchema != schema {
		t.Fatalf("schema isolation failed: %s %v", actualSchema, err)
	}
	config.Cfg = config.Config{StorageDriver: "postgres", DatabaseDSN: dsn, DatabaseSlowQueryThresholdMS: 200}
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	user := model.User{ID: "source-owner", Username: "source-owner", AffCode: "source-owner", Credits: 1000,
		Role: model.UserRoleUser, Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	reserve := func(kind, source, unit string, credits int) *ModelBilling {
		t.Helper()
		charge := sourceTestCharge(t, kind, source, unit)
		charge.ID, charge.UserID, charge.Model = uuid.NewString(), user.ID, "source-test"
		charge.ReservedCredits = credits
		charge.CreatedAt, charge.UpdatedAt = now(), now()
		saved, err := repository.ReserveBillingCharge(charge)
		if err != nil {
			t.Fatal(err)
		}
		return &ModelBilling{Charge: saved}
	}
	balance := func(credits, frozen int) {
		t.Helper()
		got, exists, err := repository.GetUserByID(user.ID)
		if err != nil || !exists || got.Credits != credits || got.FrozenCredits != frozen {
			t.Fatalf("balance=%d/%d want=%d/%d err=%v", got.Credits, got.FrozenCredits, credits, frozen, err)
		}
	}
	video := reserve("video", "request", "second", 96)
	pending := []byte(`{"status":"processing","progress":100,"video_url":"https://example.test/v.mp4"}`)
	if err := video.SettleResponse(pending, "application/json"); err == nil {
		t.Fatal("processing should retain reservation")
	}
	balance(1000, 96)
	if err := db.Create(&model.ModelPrice{Model: "source-test", Type: model.AIModelTypeVideo, UsageSource: "result"}).Error; err != nil {
		t.Fatal(err)
	}
	completed := []byte(`{"generation":{"status":"done","resultUrl":"https://example.test/v.mp4"},"billingUsage":{"reported":false}}`)
	for range 2 {
		reloaded, err := LoadModelBilling(video.ID())
		if err != nil {
			t.Fatal(err)
		}
		if err := reloaded.SettleResponse(completed, "application/json"); err != nil {
			t.Fatal(err)
		}
	}
	balance(904, 0)
	charge, err := repository.GetBillingCharge(video.ID())
	var usage model.BillingUsage
	if err != nil || json.Unmarshal([]byte(charge.UsageJSON), &usage) != nil ||
		charge.ActualCredits != 96 || !usage.Requested || usage.Reported || usage.DurationMillis != 6000 {
		t.Fatalf("snapshot settlement=%+v usage=%+v err=%v", charge, usage, err)
	}
	result := reserve("video", "result", "second", 96)
	if err := result.SettleResponse(completed, "application/json"); err == nil {
		t.Fatal("result policy must still require usage")
	}
	balance(904, 96)
	if err := result.Refund("供应商明确失败"); err != nil {
		t.Fatal(err)
	}
	balance(904, 0)
	failed := reserve("video", "request", "second", 96)
	task := model.VideoTask{ID: uuid.NewString(), BillingID: failed.ID(), Status: "failed", Error: "供应商失败"}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	finalizeVideoTaskBilling(task)
	balance(904, 0)
	success := reserve("video", "request", "second", 96)
	task.ID, task.BillingID, task.Status, task.Error = uuid.NewString(), success.ID(), "completed", ""
	task.BillingUsageJSON = "invalid counters"
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		finalizeVideoTaskBilling(task)
	}
	balance(808, 0)
	image := reserve("image", "request", "image", 12)
	capture := NewBillingUsageCapture(model.AIModelTypeImage)
	_, _ = capture.Write([]byte("data: {\"data\":[{\"url\":\"https://example.test/a.png\"}]}\n\ndata: [DONE]\n\n"))
	if err := image.SettleCapture(capture); err != nil {
		t.Fatal(err)
	}
	balance(796, 0)
	imageCharge, err := repository.GetBillingCharge(image.ID())
	if err != nil || imageCharge.ActualCredits != 12 {
		t.Fatalf("image settlement=%+v %v", imageCharge, err)
	}
	short := reserve("video", "request", "second", 10)
	blocker := reserve("video", "request", "second", 780)
	if err := short.SettleResponse(completed, "application/json"); err == nil {
		t.Fatal("insufficient available balance should await payment")
	}
	balance(796, 790)
	awaiting, err := repository.GetBillingCharge(short.ID())
	if err != nil || awaiting.Status != model.BillingAwaitingPayment || awaiting.ActualCredits != 96 {
		t.Fatalf("awaiting payment snapshot=%+v %v", awaiting, err)
	}
	if err := blocker.Refund("供应商明确失败"); err != nil {
		t.Fatal(err)
	}
	if err := short.Settle(model.BillingUsage{}); err != nil {
		t.Fatal(err)
	}
	balance(700, 0)
	settled, err := repository.GetBillingCharge(short.ID())
	if err != nil || settled.UsageJSON != awaiting.UsageJSON {
		t.Fatal("retry replaced confirmed usage snapshot", err)
	}
}
