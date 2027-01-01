package sql_based_storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/storage-lock/go-storage"
)

// Health 是 v0.4.0 新接线的能力（P1-4）：借一次连接做 PingContext。
// 嵌入 SqlBasedStorage 的方言（mysql/postgresql 等）自动获得该能力。

func TestSqlBasedStorage_Health(t *testing.T) {
	// 连接管理器交回 nil 时不能让 Health panic（零值 &sql.DB{} 的 PingContext
	// 会直接空指针 panic，探针会把整个进程打挂）。
	s, err := NewSqlBasedStorage(NewSqlBasedStorageOptions().
		SetConnectionManager(&nilDBManager{}).
		SetSqlProvider(NewSql92Provider()).
		SetTableFullName("storage_lock_health_probe"))
	if err != nil {
		t.Fatalf("创建 sql based storage 失败: %v", err)
	}
	if err := s.Health(context.Background()); err == nil {
		t.Fatal("连接管理器交回 nil db 时 Health 应返回错误而不是 panic")
	} else if !strings.Contains(err.Error(), "nil db") {
		t.Fatalf("错误应指明 nil db，实际 %q", err.Error())
	}
}

func TestSqlBasedStorage_Health_NilOptions(t *testing.T) {
	s := &SqlBasedStorage{}
	// 0.2.0 构建的 sql-based 还没有 Health 方法；这里守住"零值不能 panic"。
	if err := s.Health(context.Background()); err == nil {
		t.Fatal("options 为 nil 时 Health 应返回错误")
	}
}

// TestSqlBasedStorage_Health_NilReceiver 守住一个真实高危缺陷：方言仓（postgresql /
// sqlserver / oracle / db2 ...）嵌入的是 *SqlBasedStorage，零值方言的嵌入指针是 nil。
// 此时调用 Health 的接收者本身就是 nil，v0.1.5 的实现会在 `x.options` 上解引用并
// SIGSEGV——探针请求直接把进程打挂。这里断言返回错误而不是崩溃。
func TestSqlBasedStorage_Health_NilReceiver(t *testing.T) {
	var s *SqlBasedStorage
	// 必须是真的 nil 指针接收者，不能是 &SqlBasedStorage{}
	err := s.Health(context.Background())
	if err == nil {
		t.Fatal("nil 接收者上调用 Health 应返回错误")
	}
}

func TestSqlBasedStorage_Health_TakeError(t *testing.T) {
	s, err := NewSqlBasedStorage(NewSqlBasedStorageOptions().
		SetConnectionManager(&healthTakeErrManager{}).
		SetSqlProvider(NewSql92Provider()).
		SetTableFullName("storage_lock_health_probe"))
	if err != nil {
		t.Fatalf("创建 sql based storage 失败: %v", err)
	}
	if err := s.Health(context.Background()); err == nil {
		t.Fatal("Take 失败时 Health 应把错误透出")
	} else if !strings.Contains(err.Error(), "probe") {
		t.Fatalf("应透出底层错误，实际 %q", err.Error())
	}
}

// healthTakeErrManager 每次 Take 都失败，用来验证 Health 的错误传播。
type healthTakeErrManager struct{}

func (m *healthTakeErrManager) Name() string { return "health-take-err-manager" }
func (m *healthTakeErrManager) Take(context.Context) (*sql.DB, error) {
	return nil, errors.New("probe take failed")
}
func (m *healthTakeErrManager) Return(context.Context, *sql.DB) error { return nil }
func (m *healthTakeErrManager) Shutdown(context.Context) error        { return nil }

var _ storage.ConnectionManager[*sql.DB] = &healthTakeErrManager{}

// nilDBManager 模拟违背契约的连接管理器：Take 成功但交回 nil。
type nilDBManager struct{}

func (m *nilDBManager) Name() string                          { return "nil-db-manager" }
func (m *nilDBManager) Take(context.Context) (*sql.DB, error) { return nil, nil }
func (m *nilDBManager) Return(context.Context, *sql.DB) error { return nil }
func (m *nilDBManager) Shutdown(context.Context) error        { return nil }

var _ storage.ConnectionManager[*sql.DB] = &nilDBManager{}
