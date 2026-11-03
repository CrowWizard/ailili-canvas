package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAICallLogListUsesDatabasePaginationAndKeyword(t *testing.T) {
	db := aiLogMockDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "count(*)") {
			return &aiLogRows{columns: []string{"count"}, values: [][]driver.Value{{int64(3)}}}, nil
		}
		if !strings.Contains(query, "ORDER BY") || !strings.Contains(query, "LIMIT") || !strings.Contains(query, "OFFSET") || len(args) != 12 {
			return nil, fmt.Errorf("unexpected paginated query %q args=%d", query, len(args))
		}
		if args[0].Value != "%matching-error%" || args[9].Value != "%matching-error%" || args[10].Value != int64(1) || args[11].Value != int64(1) {
			return nil, fmt.Errorf("unexpected query arguments: %+v", args)
		}
		return &aiLogRows{columns: []string{"id"}, values: [][]driver.Value{{"log-0"}}}, nil
	}, nil)
	result, err := ListAICallLogsWithDB(db, model.Query{Keyword: "matching-error", Page: 2, PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 3 || len(result.Items) != 1 || result.Items[0].ID != "log-0" {
		t.Fatalf("page result = %+v", result)
	}
}

func TestAICallLogDeleteOlderThanDeletesRowsByTimestamp(t *testing.T) {
	db := aiLogMockDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "DELETE FROM") || !strings.Contains(query, "created_at <") || len(args) != 1 {
			return nil, fmt.Errorf("unexpected delete query %q args=%d", query, len(args))
		}
		return nil, nil
	}, aiLogResult{affected: 1})
	deleted, err := DeleteAICallLogsOlderThanWithDB(db, 7)
	if err != nil || deleted != 1 {
		t.Fatalf("deleted=%d err=%v", deleted, err)
	}
}

type aiLogMockDriver struct {
	query func(string, []driver.NamedValue) (driver.Rows, error)
	result driver.Result
}

type aiLogMockConn struct { mock aiLogMockDriver }

type aiLogRows struct { columns []string; values [][]driver.Value; index int }

type aiLogResult struct { affected int64 }

var aiLogMockDriverMu sync.Mutex
var aiLogMockDriverID atomic.Uint64

func aiLogMockDB(t *testing.T, query func(string, []driver.NamedValue) (driver.Rows, error), result driver.Result) *gorm.DB {
	t.Helper()
	name := fmt.Sprintf("ai-log-mock-%d", aiLogMockDriverID.Add(1))
	var mock aiLogMockDriver
	mock.query = query
	mock.result = result
	aiLogMockDriverMu.Lock()
	sql.Register(name, mock)
	aiLogMockDriverMu.Unlock()
	connection, err := sql.Open(name, "")
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { _ = connection.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil { t.Fatal(err) }
	return db
}

func (d aiLogMockDriver) Open(string) (driver.Conn, error) { return aiLogMockConn{mock: d}, nil }
func (c aiLogMockConn) Prepare(string) (driver.Stmt, error) { return nil, fmt.Errorf("prepared statements unsupported") }
func (c aiLogMockConn) Close() error { return nil }
func (c aiLogMockConn) Begin() (driver.Tx, error) { return aiLogMockTx{}, nil }
func (c aiLogMockConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) { return aiLogMockTx{}, nil }
func (c aiLogMockConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) { return c.mock.query(query, args) }
func (c aiLogMockConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) { return c.mock.result, nil }
func (r *aiLogRows) Columns() []string { return r.columns }
func (r *aiLogRows) Close() error { return nil }
func (r *aiLogRows) Next(dest []driver.Value) error {
	if r.index >= len(r.values) { return io.EOF }
	copy(dest, r.values[r.index])
	r.index++
	return nil
}
func (r aiLogResult) LastInsertId() (int64, error) { return 0, nil }
func (r aiLogResult) RowsAffected() (int64, error) { return r.affected, nil }
type aiLogMockTx struct{}
func (aiLogMockTx) Commit() error { return nil }
func (aiLogMockTx) Rollback() error { return nil }
