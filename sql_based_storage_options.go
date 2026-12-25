package sql_based_storage

import (
	"database/sql"
	"github.com/storage-lock/go-storage"
)

type SqlBasedStorageOptions struct {

	// 用于提供SQL
	SqlProvider SqlProvider

	// 用于管理连接
	ConnectionManager storage.ConnectionManager[*sql.DB]

	// 存储锁的表的名称
	TableFullName string

	// TimeProvider 可选的时间源。
	//
	// SQL 基类默认用数据库服务端时间（SqlProvider.NowTimestampSql，一般是秒级 Unix
	// 时间戳）。以下场景应注入外部时间源（如 go-ntp-time-provider）：
	//   - 数据库服务端与各竞争节点时区不一致：NowTimestampSql 返回的是服务端本地时间
	//     换算的 Unix 秒数，服务端时区配置错误会整体偏移；
	//   - 需要亚秒精度：多数方言只能拿到秒级时间，续租/过期判断的时间粒度较粗；
	//   - 多套 SQL 存储混用时需要统一时间口径。
	// 注入后 GetTime 直接走 TimeProvider，不再查询数据库。
	TimeProvider storage.TimeProvider
}

func NewSqlBasedStorageOptions() *SqlBasedStorageOptions {
	return &SqlBasedStorageOptions{
		SqlProvider:   NewSql92Provider(),
		TableFullName: storage.DefaultStorageTableName,
	}
}

func (x *SqlBasedStorageOptions) SetSqlProvider(sqlProvider SqlProvider) *SqlBasedStorageOptions {
	x.SqlProvider = sqlProvider
	return x
}

func (x *SqlBasedStorageOptions) SetConnectionManager(connectionManager storage.ConnectionManager[*sql.DB]) *SqlBasedStorageOptions {
	x.ConnectionManager = connectionManager
	return x
}

func (x *SqlBasedStorageOptions) SetTableFullName(tableFullName string) *SqlBasedStorageOptions {
	x.TableFullName = tableFullName
	return x
}

// SetTimeProvider 注入外部时间源，见字段 TimeProvider 的说明。
// 传 nil 表示回退到数据库服务端时间。
func (x *SqlBasedStorageOptions) SetTimeProvider(timeProvider storage.TimeProvider) *SqlBasedStorageOptions {
	x.TimeProvider = timeProvider
	return x
}

func (x *SqlBasedStorageOptions) Check() error {

	if x.SqlProvider == nil {
		return ErrSqlProviderCanNotNil
	}

	if x.ConnectionManager == nil {
		return ErrConnectionManagerCanNotNil
	}

	if x.TableFullName == "" {
		return ErrTableFullNameCanNotEmpty
	}

	return nil
}
