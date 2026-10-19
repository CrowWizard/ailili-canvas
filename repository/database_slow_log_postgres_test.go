package repository

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Opt-in smoke test: the operator must provide a pre-created independent DB and
// schema, both named slow_log_smoke_*. Never calls application DB() or migrates.
func TestDatabaseSlowLogPostgresSleep(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_SLOW_LOG_TEST_DSN"))
	if dsn == "" {
		t.Skip("DATABASE_SLOW_LOG_TEST_DSN with isolated slow_log_smoke_* database/schema is required")
	}
	connectionConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid DATABASE_SLOW_LOG_TEST_DSN")
	}
	sqlDB := stdlib.OpenDB(*connectionConfig)
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var databaseName, schemaName string
	if err := sqlDB.QueryRowContext(ctx, "SELECT current_database(), current_schema()").Scan(&databaseName, &schemaName); err != nil {
		t.Fatal("cannot verify slow-log smoke database/schema")
	}
	if !strings.HasPrefix(databaseName, "slow_log_smoke_") || !strings.HasPrefix(schemaName, "slow_log_smoke_") {
		t.Fatal("refusing smoke query outside independent slow_log_smoke_* database and schema")
	}
	aiDir := filepath.Join(t.TempDir(), "logs", "ai-calls")
	databaseLog, err := newDatabaseLogger(config.Config{AILogDir: aiDir, DatabaseSlowQueryThresholdMS: 200})
	if err != nil {
		t.Fatal(err)
	}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: databaseLog})
	if err != nil {
		t.Fatal("cannot open isolated slow-log smoke connection")
	}
	const secret = "sk-slow-log-smoke-private-value"
	ctx = context.WithValue(ctx, "request_id", "slow-log-smoke-request")
	if err := db.WithContext(ctx).Exec("SELECT pg_sleep(?) WHERE ?::text <> ''", 0.25, secret).Error; err != nil {
		t.Fatal("pg_sleep smoke injection failed")
	}
	name := filepath.Join(filepath.Dir(aiDir), "database-slow", "database-slow-"+time.Now().UTC().Format("2006-01-02")+".jsonl")
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if record["request_id"] != "slow-log-smoke-request" || record["threshold_ms"] != float64(200) || record["duration_ms"].(float64) < 200 || !strings.Contains(record["sql_template"].(string), "pg_sleep") {
		t.Fatalf("unexpected pg_sleep slow record: %v", record)
	}
	if strings.Contains(string(data), secret) {
		t.Fatal("bound private value leaked from real PostgreSQL query")
	}
}
