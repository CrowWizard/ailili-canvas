package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm/logger"
)

func TestDatabaseSlowLogThreshold(t *testing.T) {
	for _, elapsed := range []time.Duration{200*time.Millisecond - time.Nanosecond, 200 * time.Millisecond, 200*time.Millisecond + time.Nanosecond} {
		t.Run(elapsed.String(), func(t *testing.T) {
			var output bytes.Buffer
			l := &databaseLogger{Interface: logger.Discard, level: logger.Error, threshold: 200 * time.Millisecond, handler: slog.NewJSONHandler(&output, nil)}
			calls := 0
			ctx := context.WithValue(context.Background(), "request_id", "slow-request-1")
			l.trace(ctx, time.Now(), elapsed, func() (string, int64) {
				calls++
				return "SELECT id FROM users WHERE api_key = $1", 3
			}, nil)
			if elapsed < l.threshold {
				if output.Len() != 0 || calls != 0 {
					t.Fatalf("fast query emitted output or evaluated SQL: bytes=%d calls=%d", output.Len(), calls)
				}
				return
			}
			var record map[string]any
			if err := json.Unmarshal(output.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if calls != 1 || record["request_id"] != "slow-request-1" || record["rows"] != float64(3) || record["threshold_ms"] != float64(200) {
				t.Fatalf("unexpected slow record: calls=%d record=%v", calls, record)
			}
			if !strings.Contains(record["source"].(string), "database_slow_log_test.go:") {
				t.Fatalf("source did not identify the caller: %v", record["source"])
			}
		})
	}
}

func TestDatabaseSlowLogRemovesSensitiveValues(t *testing.T) {
	const secret = "sk-private-api-key"
	const jwt = "eyJhbGciOiJIUzI1NiJ9.private.signature"
	var slow, general bytes.Buffer
	l := &databaseLogger{
		Interface: logger.New(log.New(&general, "", 0), logger.Config{LogLevel: logger.Error}),
		level: logger.Error, threshold: time.Millisecond, handler: slog.NewJSONHandler(&slow, nil),
	}
	sql, params := l.ParamsFilter(context.Background(), "UPDATE settings SET value = $1 WHERE id = $2", secret, jwt)
	if params != nil || sql != "UPDATE settings SET value = $1 WHERE id = $2" {
		t.Fatalf("bound parameters were retained: %q, %v", sql, params)
	}
	raw := `SELECT '` + secret + `', $$` + jwt + `$$, '{"apiKey":"` + secret + `","largePayload":"private-json"}'::jsonb /* ` + secret + ` */ -- ` + jwt
	l.trace(context.Background(), time.Now(), time.Millisecond, func() (string, int64) { return raw, 1 }, &pgconn.PgError{Code: "23505", Message: secret, Detail: jwt})
	for _, output := range []string{slow.String(), general.String()} {
		for _, value := range []string{secret, jwt, "private-json"} {
			if strings.Contains(output, value) {
				t.Fatalf("sensitive value leaked into log: %q", value)
			}
		}
	}
	if !strings.Contains(slow.String(), "SQLSTATE 23505") || !strings.Contains(general.String(), "SQLSTATE 23505") {
		t.Fatal("database errors were lost from slow or general logs")
	}
}

func TestDatabaseSQLTemplateRejectsUnsafeInput(t *testing.T) {
	for _, raw := range []string{"SELECT 'unterminated-private-value", "SELECT '" + strings.Repeat("private-value", 6000) + "'"} {
		template := databaseSQLTemplate(raw)
		if !strings.HasPrefix(template, "[SQL omitted:") || strings.Contains(template, "private-value") {
			t.Fatalf("unsafe input was retained: %q", template)
		}
	}
	for _, raw := range []string{`SELECT E'secret-string', U&'secret-unicode', B'101010', X'deadbeef', 123456789, 3.141592653`, `SELECT $tag$secret-dollar-string$tag$ /* secret-comment */`} {
		template := databaseSQLTemplate(raw)
		for _, value := range []string{"secret-", "101010", "deadbeef", "123456789", "3.141592653"} {
			if strings.Contains(template, value) {
				t.Fatalf("literal remained in template: %q", template)
			}
		}
	}
}

func TestDatabaseSlowWriterPermissionsConcurrencyAndRetention(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "database-slow")
	writer := &databaseSlowWriter{dir: dir}
	if _, err := writer.Write(nil); err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().Truncate(24 * time.Hour)
	name := filepath.Join(dir, "database-slow-"+day.Format("2006-01-02")+".jsonl")
	var wg sync.WaitGroup
	for index := range 20 {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			if _, err := writer.Write([]byte(fmt.Sprintf("{\"index\":%d}\n", index))); err != nil {
				t.Error(err)
			}
		}(index)
	}
	wg.Wait()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	count := 0
	for {
		var record map[string]int
		if err := decoder.Decode(&record); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 20 {
		t.Fatalf("concurrent records lost: %d", count)
	}
	for path, mode := range map[string]os.FileMode{dir: 0700, name: 0600} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("incorrect permissions for %s: %v, %v", path, info, err)
		}
	}
	old := filepath.Join(dir, "database-slow-"+day.AddDate(0, 0, -14).Format("2006-01-02")+".jsonl")
	kept := filepath.Join(dir, "database-slow-"+day.AddDate(0, 0, -13).Format("2006-01-02")+".jsonl")
	unrelated := filepath.Join(dir, "ai-calls-2000-01-01.log")
	for _, path := range []string{old, kept, unrelated} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.prune(day); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired daily log retained: %v", err)
	}
	for _, path := range []string{kept, unrelated} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("retained file removed: %v", err)
		}
	}
}

func TestDatabaseSlowLogInitialOpenFailure(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "database-slow"), []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := newDatabaseLogger(config.Config{AILogDir: filepath.Join(base, "ai-calls"), DatabaseSlowQueryThresholdMS: 200}); err == nil {
		t.Fatal("unusable slow log path did not fail initialization")
	}
}

func TestDatabaseSlowLogWriteFailureIsReported(t *testing.T) {
	var general bytes.Buffer
	previousOutput := log.Writer()
	log.SetOutput(&general)
	t.Cleanup(func() { log.SetOutput(previousOutput) })
	l := &databaseLogger{Interface: logger.Discard, level: logger.Error, threshold: time.Millisecond, handler: slog.NewJSONHandler(databaseFailingWriter{}, nil)}
	l.trace(context.Background(), time.Now(), time.Millisecond, func() (string, int64) { return "SELECT 1", 1 }, nil)
	if !strings.Contains(general.String(), "database slow log write failed") {
		t.Fatal("failed append was silently discarded")
	}
}

type databaseFailingWriter struct{}

func (databaseFailingWriter) Write([]byte) (int, error) {
	return 0, errors.New("injected disk failure")
}

func TestDatabaseFastFailureKeepsGeneralErrorWithoutSlowRecord(t *testing.T) {
	var slow, general bytes.Buffer
	l := &databaseLogger{
		Interface: logger.New(log.New(&general, "", 0), logger.Config{LogLevel: logger.Error}),
		level: logger.Error, threshold: 200 * time.Millisecond, handler: slog.NewJSONHandler(&slow, nil),
	}
	l.trace(context.Background(), time.Now(), time.Millisecond, func() (string, int64) {
		return "SELECT 'private-fast-error-value", 0
	}, errors.New("private-driver-error-value"))
	if slow.Len() != 0 || !strings.Contains(general.String(), "database query failed") {
		t.Fatal("fast query error was lost or written into the slow file")
	}
	if strings.Contains(general.String(), "private-fast-error-value") || strings.Contains(general.String(), "private-driver-error-value") {
		t.Fatal("fast query failure leaked SQL or driver input")
	}
}
