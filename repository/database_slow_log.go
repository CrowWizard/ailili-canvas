package repository

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/jackc/pgx/v5/pgconn"
	pgquery "github.com/pganalyze/pg_query_go/v6"
	pglexer "github.com/wasilibs/go-pgquery"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// databaseLogger keeps slow queries out of AI logs and preserves GORM's general
// error output. ParamsFilter prevents GORM from interpolating bound values.
// PostgreSQL's lexer also removes literals and comments from raw SQL.
type databaseLogger struct {
	logger.Interface
	level     logger.LogLevel
	threshold time.Duration
	handler   slog.Handler
}

var _ logger.Interface = (*databaseLogger)(nil)
var _ gorm.ParamsFilter = (*databaseLogger)(nil)

func newDatabaseLogger(cfg config.Config) (*databaseLogger, error) {
	if err := cfg.ValidateDatabaseSlowLog(); err != nil {
		return nil, err
	}
	aiDir := strings.TrimSpace(cfg.AILogDir)
	if aiDir == "" {
		aiDir = filepath.Join("data", "logs", "ai-calls")
	}
	writer := &databaseSlowWriter{dir: filepath.Join(filepath.Dir(aiDir), "database-slow")}
	// Fail startup explicitly if persistent logging cannot be opened.
	if _, err := writer.Write(nil); err != nil {
		return nil, fmt.Errorf("initialize database slow log: %w", err)
	}
	return &databaseLogger{
		Interface: logger.Default.LogMode(logger.Error),
		level:     logger.Error,
		threshold: time.Duration(cfg.DatabaseSlowQueryThresholdMS) * time.Millisecond,
		handler:   slog.NewJSONHandler(writer, nil),
	}, nil
}

func (l *databaseLogger) LogMode(level logger.LogLevel) logger.Interface {
	copy := *l
	copy.Interface = l.Interface.LogMode(level)
	copy.level = level
	return &copy
}

func (l *databaseLogger) ParamsFilter(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}

func (l *databaseLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), queryErr error) {
	l.trace(ctx, begin, time.Since(begin), fc, queryErr)
}

func (l *databaseLogger) trace(ctx context.Context, begin time.Time, elapsed time.Duration, fc func() (string, int64), queryErr error) {
	if queryErr == nil && elapsed < l.threshold && l.level < logger.Info {
		return
	}
	if elapsed < l.threshold {
		l.Interface.Trace(ctx, begin, func() (string, int64) {
			_, rows := fc()
			return "[SQL omitted: below slow query threshold]", rows
		}, databaseSafeError(queryErr))
		return
	}
	// The lexer runs only after this query has crossed the slow threshold.
	raw, rows := fc()
	sql := databaseSQLTemplate(raw)
	l.Interface.Trace(ctx, begin, func() (string, int64) { return sql, rows }, databaseSafeError(queryErr))
	record := slog.NewRecord(time.Now().UTC(), slog.LevelWarn, "slow database query", 0)
	record.Add("duration_ms", float64(elapsed)/float64(time.Millisecond),
		"threshold_ms", float64(l.threshold)/float64(time.Millisecond),
		"rows", rows, "source", databaseQuerySource(), "sql_template", sql,
		"failed", queryErr != nil)
	if requestID, ok := ctx.Value("request_id").(string); ok && requestID != "" {
		record.Add("request_id", requestID)
	} else if requestID, ok := ctx.Value("requestId").(string); ok && requestID != "" {
		record.Add("request_id", requestID)
	}
	if queryErr != nil {
		record.Add("error", databaseSafeError(queryErr).Error())
	}
	if err := l.handler.Handle(ctx, record); err != nil {
		// GORM's logger interface cannot return errors. Report a failed append
		// through the existing general log instead of silently losing records.
		log.Printf("database slow log write failed: %v", err)
	}
}

func databaseSafeError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return gorm.ErrRecordNotFound
	}
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) {
		// PostgreSQL Message/Detail can contain submitted credentials or JSON.
		return fmt.Errorf("database query failed (SQLSTATE %s)", postgresError.Code)
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return fmt.Errorf("database query failed (%T)", err)
}

func databaseQuerySource() string {
	var callers [32]uintptr
	frames := runtime.CallersFrames(callers[:runtime.Callers(2, callers[:])])
	for {
		frame, more := frames.Next()
		if !strings.HasSuffix(frame.File, "/repository/database_slow_log.go") && !strings.HasPrefix(frame.Function, "gorm.io/") {
			return fmt.Sprintf("%s:%d", frame.File, frame.Line)
		}
		if !more {
			return ""
		}
	}
}

func databaseSQLTemplate(sql string) string {
	// Bound total log work and record size, including oversized inline JSON.
	if len(sql) > 64*1024 {
		return "[SQL omitted: exceeds template size limit]"
	}
	scan, err := pglexer.Scan(sql)
	if err != nil {
		// Lexer errors may quote the offending input; never print them or raw SQL.
		return "[SQL omitted: PostgreSQL lexer rejected input]"
	}
	var template strings.Builder
	for _, token := range scan.Tokens {
		switch token.Token {
		case pgquery.Token_SQL_COMMENT, pgquery.Token_C_COMMENT:
			continue
		}
		if template.Len() != 0 {
			template.WriteByte(' ')
		}
		switch token.Token {
		case pgquery.Token_SCONST, pgquery.Token_USCONST, pgquery.Token_BCONST,
			pgquery.Token_XCONST, pgquery.Token_ICONST, pgquery.Token_FCONST:
			template.WriteByte('?')
		default:
			template.WriteString(sql[token.Start:token.End])
		}
	}
	return template.String()
}

// Each append opens the current UTC day's file, so rotation has no long-lived
// descriptors or shutdown hooks. The mutex and O_APPEND keep records intact.
type databaseSlowWriter struct {
	mu             sync.Mutex
	dir            string
	lastCleanupDay time.Time
}

func (w *databaseSlowWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := os.MkdirAll(w.dir, 0700); err != nil {
		return 0, err
	}
	if err := os.Chmod(w.dir, 0700); err != nil {
		return 0, err
	}
	day := time.Now().UTC().Truncate(24 * time.Hour)
	if !day.Equal(w.lastCleanupDay) {
		if err := w.prune(day); err != nil {
			return 0, fmt.Errorf("prune database slow logs: %w", err)
		}
		w.lastCleanupDay = day
	}
	name := filepath.Join(w.dir, "database-slow-"+day.Format("2006-01-02")+".jsonl")
	file, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	if err := file.Chmod(0600); err != nil {
		return 0, errors.Join(err, file.Close())
	}
	n, writeErr := file.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	return n, errors.Join(writeErr, file.Sync(), file.Close())
}

// Keep the current UTC day plus the preceding 13 days. Only this logger's
// exact daily filenames are eligible for removal; cleanup runs on append.
func (w *databaseSlowWriter) prune(day time.Time) error {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return err
	}
	cutoff := day.AddDate(0, 0, -13)
	for _, entry := range entries {
		name := entry.Name()
		date, err := time.Parse("database-slow-2006-01-02.jsonl", name)
		if entry.IsDir() || err != nil || !date.Before(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(w.dir, name)); err != nil {
			return err
		}
	}
	return nil
}
