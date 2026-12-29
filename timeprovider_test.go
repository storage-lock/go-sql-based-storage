package sql_based_storage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/storage-lock/go-storage"
	"github.com/stretchr/testify/assert"
)

// fixedTimeProvider 返回固定时间的 TimeProvider，用于验证注入生效。
type fixedTimeProvider struct {
	value time.Time
	err   error
	calls int
}

func (p *fixedTimeProvider) GetTime(ctx context.Context) (time.Time, error) {
	p.calls++
	return p.value, p.err
}

var _ storage.TimeProvider = &fixedTimeProvider{}

// TestSqlBasedStorage_GetTime_InjectedTimeProvider 注入的外部时间源必须优先于数据库。
// sqlmock 不设任何期望：一旦 GetTime 仍然去查库，期望落空会直接失败。
func TestSqlBasedStorage_GetTime_InjectedTimeProvider(t *testing.T) {
	s, db, _ := newTestStorage(t)
	defer db.Close()

	injected := time.Date(2026, 12, 25, 10, 20, 30, 123456789, time.UTC)
	provider := &fixedTimeProvider{value: injected}
	s.options.SetTimeProvider(provider)

	got, err := s.GetTime(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 1, provider.calls)
	assert.True(t, injected.Equal(got), "注入的时间源必须被原样采用：want=%v got=%v", injected, got)
}

// TestSqlBasedStorage_GetTime_InjectedTimeProviderError 注入时间源报错时原样返回，
// 不能悄悄回退到数据库时间（回退会把"时钟不可用"掩盖成一次看起来正常的取时）。
func TestSqlBasedStorage_GetTime_InjectedTimeProviderError(t *testing.T) {
	s, db, _ := newTestStorage(t)
	defer db.Close()

	provider := &fixedTimeProvider{err: errors.New("ntp unreachable")}
	s.options.SetTimeProvider(provider)

	_, err := s.GetTime(context.Background())
	assert.EqualError(t, err, "ntp unreachable")
}

// TestSqlBasedStorage_GetTime_WithoutTimeProviderFallsBackToServerTime
// 未注入时仍查数据库服务端时间，且按 Unix 秒解释。
func TestSqlBasedStorage_GetTime_WithoutTimeProviderFallsBackToServerTime(t *testing.T) {
	s, _, mock := newTestStorage(t)

	mock.ExpectQuery("UNIX_TIMESTAMP").WillReturnRows(
		sqlmock.NewRows([]string{"now"}).AddRow(int64(1790000000)))

	got, err := s.GetTime(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, time.Unix(1790000000, 0), got)
	assert.Nil(t, s.options.TimeProvider)
}

// TestSqlBasedStorageOptions_SetTimeProvider 链式设置与 nil 复位。
func TestSqlBasedStorageOptions_SetTimeProvider(t *testing.T) {
	provider := &fixedTimeProvider{}

	opts := NewSqlBasedStorageOptions().SetTimeProvider(provider)
	assert.Same(t, provider, opts.TimeProvider)

	// 传 nil 表示回退到数据库服务端时间
	opts.SetTimeProvider(nil)
	assert.Nil(t, opts.TimeProvider)

	// 默认（未设置）就是 nil
	assert.Nil(t, NewSqlBasedStorageOptions().TimeProvider)
}
