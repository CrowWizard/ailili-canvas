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
		if !strings.Contains(query, "ORDER BY") || !strings.Contains(query, "LIMIT") || !strings.Contains(query, "OFFSET") || len(args) != 13 {
			return nil, fmt.Errorf("unexpected paginated query %q args=%d", query, len(args))
		}
		if args[0].Value != "%matching-error%" || args[10].Value != "%matching-error%" || args[11].Value != int64(1) || args[12].Value != int64(1) {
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

func TestAICallLogSearchIncludesUsername(t *testing.T) {
	db := aiLogMockDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "count(*)") {
			if !strings.Contains(query, "user_display_name LIKE") || len(args) != 11 {
				t.Fatalf("search query=%q args=%d", query, len(args))
			}
			return &aiLogRows{columns: []string{"count"}, values: [][]driver.Value{{int64(0)}}}, nil
		}
		return &aiLogRows{columns: []string{"id"}, values: nil}, nil
	}, nil)
	if _, err := ListAICallLogsWithDB(db, model.Query{Keyword: "alice"}); err != nil {
		t.Fatal(err)
	}
}

func TestAICallLogListFiltersByBillingID(t *testing.T) {
	db := aiLogMockDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "count(*)") {
			if !strings.Contains(query, "billing_id =") || len(args) != 1 || args[0].Value != "bill-1" {
				return nil, fmt.Errorf("unexpected billing count query %q args=%+v", query, args)
			}
			return &aiLogRows{columns: []string{"count"}, values: [][]driver.Value{{int64(1)}}}, nil
		}
		if !strings.Contains(query, "billing_id =") || len(args) != 2 || args[0].Value != "bill-1" {
			return nil, fmt.Errorf("unexpected billing list query %q args=%+v", query, args)
		}
		return &aiLogRows{columns: []string{"id"}, values: [][]driver.Value{{"log-1"}}}, nil
	}, nil)
	result, err := ListAICallLogsWithDB(db, model.Query{BillingID: "bill-1"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Items) != 1 || result.Items[0].ID != "log-1" {
		t.Fatalf("billing filter result = %+v", result)
	}
}

func TestAICallLogsByBillingIDs(t *testing.T) {
	db := aiLogMockDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "billing_id IN") || len(args) != 1 || args[0].Value != "bill-1" {
			return nil, fmt.Errorf("unexpected billing log query %q args=%+v", query, args)
		}
		return &aiLogRows{columns: []string{"id", "billing_id"}, values: [][]driver.Value{{"log-1", "bill-1"}}}, nil
	}, nil)
	logs, err := listAICallLogsByBillingIDs(db, []string{"bill-1"})
	if err != nil || len(logs) != 1 || logs[0].ID != "log-1" || logs[0].BillingID != "bill-1" {
		t.Fatalf("logs=%+v err=%v", logs, err)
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

func TestAICallLogListFallsBackToCurrentUserNameOnlyWhenEmpty(t *testing.T) {
	for _, nickname := range []string{"", "当前昵称"} {
		t.Run(nickname, func(t *testing.T) {
			userQueries := 0
			db := aiLogMockDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
				if strings.Contains(query, "count(*)") {
					return &aiLogRows{columns: []string{"count"}, values: [][]driver.Value{{int64(2)}}}, nil
				}
				if strings.Contains(query, `FROM "users"`) {
					userQueries++
					return &aiLogRows{columns: []string{"id", "display_name", "username"}, values: [][]driver.Value{{"wpc-id", nickname, "WPC"}}}, nil
				}
				return &aiLogRows{columns: []string{"id", "user_id", "user_display_name"}, values: [][]driver.Value{{"empty-name", "wpc-id", ""}, {"saved-name", "wpc-id", "保存的昵称"}}}, nil
			}, nil)
			list, err := ListAICallLogsWithDB(db, model.Query{})
			if err != nil {
				t.Fatal(err)
			}
			want := nickname
			if want == "" {
				want = "WPC"
			}
			if len(list.Items) != 2 || list.Total != 2 || list.Items[0].UserDisplayName != want || list.Items[1].UserDisplayName != "保存的昵称" || userQueries != 1 {
				t.Fatalf("list=%+v userQueries=%d", list, userQueries)
			}
		})
	}
}

type aiLogMockDriver struct {
	query  func(string, []driver.NamedValue) (driver.Rows, error)
	result driver.Result
}

type aiLogMockConn struct{ mock aiLogMockDriver }

type aiLogRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

type aiLogResult struct{ affected int64 }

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
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func (d aiLogMockDriver) Open(string) (driver.Conn, error) { return aiLogMockConn{mock: d}, nil }
func (c aiLogMockConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("prepared statements unsupported")
}
func (c aiLogMockConn) Close() error              { return nil }
func (c aiLogMockConn) Begin() (driver.Tx, error) { return aiLogMockTx{}, nil }
func (c aiLogMockConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return aiLogMockTx{}, nil
}
func (c aiLogMockConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.mock.query(query, args)
}
func (c aiLogMockConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return c.mock.result, nil
}
func (r *aiLogRows) Columns() []string { return r.columns }
func (r *aiLogRows) Close() error      { return nil }
func (r *aiLogRows) Next(dest []driver.Value) error {
	if r.index >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}
func (r aiLogResult) LastInsertId() (int64, error) { return 0, nil }
func (r aiLogResult) RowsAffected() (int64, error) { return r.affected, nil }

type aiLogMockTx struct{}

func (aiLogMockTx) Commit() error   { return nil }
func (aiLogMockTx) Rollback() error { return nil }
