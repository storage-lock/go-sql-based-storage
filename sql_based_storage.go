package sql_based_storage

import (
	"context"
	"errors"
	"fmt"
	"github.com/golang-infrastructure/go-iterator"
	"github.com/storage-lock/go-storage"
	storage_lock "github.com/storage-lock/go-storage-lock"
	"time"
)

// SqlBasedStorage 基于SQL实现的Storage的抽象实现
type SqlBasedStorage struct {
	options *SqlBasedStorageOptions
}

var _ storage.Storage = &SqlBasedStorage{}
var _ storage.HealthCheckable = &SqlBasedStorage{}

func NewSqlBasedStorage(options *SqlBasedStorageOptions) (*SqlBasedStorage, error) {

	// 参数检查
	if err := options.Check(); err != nil {
		return nil, err
	}

	return &SqlBasedStorage{
		options: options,
	}, nil
}

const StorageName = "sql-based-storage"

func (x *SqlBasedStorage) GetName() string {
	return StorageName
}

// Capabilities 声明 SQL 存储支持的能力
// SQL 数据库通过主键唯一约束和 WHERE 条件更新天然支持 CAS，
// 通过数据库服务器时间（如 UNIX_TIMESTAMP(NOW())）提供相对可靠的时间源
func (x *SqlBasedStorage) Capabilities() []storage.StorageCapability {
	return []storage.StorageCapability{
		storage.CapabilityCAS,
		storage.CapabilityReliableTime,
		storage.CapabilityWatch,
	}
}

func (x *SqlBasedStorage) Init(ctx context.Context) (returnError error) {

	db, err := x.options.ConnectionManager.Take(ctx)
	if err != nil {
		return err
	}
	defer func() {
		err := x.options.ConnectionManager.Return(ctx, db)
		if returnError == nil {
			returnError = err
		}
	}()

	// 创建存储锁信息需要的表。
	// 优先走方言的可选脚本钩子：有些方言没有 `CREATE TABLE IF NOT EXISTS`（Firebird 5 实测
	// 会报 `Token unknown ... IF`），单条语句无法幂等建表，只能靠脚本（如 EXECUTE BLOCK）。
	// 未实现该钩子的方言返回 ok=false，继续走原来的单语句路径，行为不变。
	if scriptProvider, ok := x.options.SqlProvider.(CreateTableScriptProvider); ok {
		if script, params, ok := scriptProvider.CreateTableIfNotExistsScript(ctx, x.options.TableFullName); ok && script != "" {
			_, err = db.ExecContext(ctx, script, params...)
			if err != nil {
				return err
			}
			return nil
		}
	}

	sql, params := x.options.SqlProvider.CreateTableSql(ctx, x.options.TableFullName)
	_, err = db.ExecContext(ctx, sql, params...)
	if err != nil {
		return err
	}
	return nil
}

// CreateTableScriptProvider 是可选接口：方言可以用一个脚本（而不是单条 CREATE TABLE）
// 完成「表不存在才建」的幂等建表。SqlBasedStorage.Init 会通过类型断言探测它，
// 未实现的方言不受影响。为什么用类型断言而不是把方法写进 SqlProvider 接口：
// SqlProvider 是公开接口，加方法会让所有基于 Go 接口赋值的外部方言提供者编译失败（破坏性变更）。
type CreateTableScriptProvider interface {
	CreateTableIfNotExistsScript(ctx context.Context, tableFullName string) (script string, params []any, ok bool)
}

func (x *SqlBasedStorage) UpdateWithVersion(ctx context.Context, lockId string, exceptedVersion, newVersion storage.Version, lockInformation *storage.LockInformation) (returnError error) {

	db, err := x.options.ConnectionManager.Take(ctx)
	if err != nil {
		return err
	}
	defer func() {
		err := x.options.ConnectionManager.Return(ctx, db)
		if returnError == nil {
			returnError = err
		}
	}()

	sql, params := x.options.SqlProvider.UpdateWithVersionSql(ctx, x.options.TableFullName, lockId, exceptedVersion, newVersion, lockInformation)
	execContext, err := db.ExecContext(ctx, sql, params...)
	if err != nil {
		return err
	}
	affected, err := execContext.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return storage_lock.ErrVersionMiss
	}
	return nil
}

func (x *SqlBasedStorage) CreateWithVersion(ctx context.Context, lockId string, version storage.Version, lockInformation *storage.LockInformation) (returnError error) {

	db, err := x.options.ConnectionManager.Take(ctx)
	if err != nil {
		return err
	}
	defer func() {
		err := x.options.ConnectionManager.Return(ctx, db)
		if returnError == nil {
			returnError = err
		}
	}()

	sql, params := x.options.SqlProvider.CreateWithVersionSql(ctx, x.options.TableFullName, lockId, version, lockInformation)
	execContext, err := db.ExecContext(ctx, sql, params...)
	if err != nil {
		return err
	}
	affected, err := execContext.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		// 按 Storage 契约（go-storage/storage.go 的 CreateWithVersion 定义），
		// "记录已存在"必须返回 ErrLockAlreadyExists，而不是 ErrVersionMiss。
		// 裸 INSERT 撞唯一键通常直接报驱动错误（由各方言子类按错误消息识别）；
		// 沿用 MERGE 之类"已存在就跳过"写法的 provider（如 snowflake）会以 0 行为信号，
		// 这里统一按"已存在"映射。核心层 Lock/TryLock 把二者都当作可重试的抢占失败。
		return storage_lock.ErrLockAlreadyExists
	}
	return nil
}

func (x *SqlBasedStorage) DeleteWithVersion(ctx context.Context, lockId string, exceptedVersion storage.Version, lockInformation *storage.LockInformation) (returnError error) {

	db, err := x.options.ConnectionManager.Take(ctx)
	if err != nil {
		return err
	}
	defer func() {
		err := x.options.ConnectionManager.Return(ctx, db)
		if returnError == nil {
			returnError = err
		}
	}()

	sql, params := x.options.SqlProvider.DeleteWithVersionSql(ctx, x.options.TableFullName, lockId, exceptedVersion, lockInformation)
	execContext, err := db.ExecContext(ctx, sql, params...)
	if err != nil {
		return err
	}
	affected, err := execContext.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return storage_lock.ErrVersionMiss
	}
	return nil
}

func (x *SqlBasedStorage) Get(ctx context.Context, lockId string) (lockInformationJsonString string, returnError error) {

	db, err := x.options.ConnectionManager.Take(ctx)
	if err != nil {
		return "", err
	}
	defer func() {
		err := x.options.ConnectionManager.Return(ctx, db)
		if returnError == nil {
			returnError = err
		}
	}()

	sql, params := x.options.SqlProvider.FindLockInformationJsonStringByIdSql(ctx, x.options.TableFullName, lockId)
	rs, err := db.QueryContext(ctx, sql, params...)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = rs.Close()
	}()
	if !rs.Next() {
		return "", storage_lock.ErrLockNotFound
	}
	err = rs.Scan(&lockInformationJsonString)
	if err != nil {
		return "", err
	}
	return lockInformationJsonString, nil
}

// GetTime 获取Storage实例的时间
func (x *SqlBasedStorage) GetTime(ctx context.Context) (now time.Time, returnError error) {

	// 注入了外部时间源（NTP 等）时以它为准，不再查数据库：
	// 见 SqlBasedStorageOptions.TimeProvider 的说明。
	if x.options != nil && x.options.TimeProvider != nil {
		return x.options.TimeProvider.GetTime(ctx)
	}

	db, err := x.options.ConnectionManager.Take(ctx)
	if err != nil {
		return time.Time{}, err
	}
	defer func() {
		err := x.options.ConnectionManager.Return(ctx, db)
		if returnError == nil {
			returnError = err
		}
	}()

	var zero time.Time
	// 时间来源：默认由 SqlProvider.NowTimestampSql 查出数据库服务端当前时间的 Unix 秒数
	// （见 Sql92Provider 及各方言 provider）。它有两个固有局限：① 粒度是秒；
	// ② 多数方言的表达式把服务端"本地时间"按 UTC 偏移换算，服务端时区配错会整体偏移。
	// 需要亚秒精度或跨时区统一口径时，用 options.SetTimeProvider 注入外部时间源，走上面的分支。
	sql, params := x.options.SqlProvider.NowTimestampSql(ctx, x.options.TableFullName)
	// 漏洞修复：原用 db.Query，ctx 取消/超时不传播到查询，与同文件其它方法（ExecContext/QueryContext）
	// 不一致。看门狗续租路径若对 GetTime 设了 ctx 超时，Query 不响应会导致续租流程卡在存储层，
	// 间接威胁锁可用性。改为 QueryContext 让 ctx 生效。
	rs, err := db.QueryContext(ctx, sql, params...)
	if err != nil {
		return zero, err
	}
	defer func() {
		err := rs.Close()
		if returnError == nil {
			returnError = err
		}
	}()
	if !rs.Next() {
		return zero, errors.New("rs server time failed")
	}
	var databaseTimestamp uint64
	err = rs.Scan(&databaseTimestamp)
	if err != nil {
		return zero, err
	}

	// 时区口径：NowTimestampSql 返回的是 Unix 秒数，本身与时区无关；只有各方言里
	// "本地时间 - 1970-01-01" 这类日期算术（如 Oracle/DB2/火鸟）依赖服务端会话时区，
	// 服务端时区设定与竞争节点所在时区不一致时会整体偏移。正确口径是让数据库服务端
	// 的会话时区固定（如 MySQL 设 time_zone='+00:00'、Oracle 设 DBTIMEZONE='UTC'），
	// 或直接用 options.SetTimeProvider 注入 NTP 时间源。
	return time.Unix(int64(databaseTimestamp), 0), nil
}

// Close 释放Storage占用的资源
func (x *SqlBasedStorage) Close(ctx context.Context) error {
	// 没有Storage级别的资源好回收的，连接啥的都归ConnectionManager管，没自己啥事
	return nil
}

// List 列出当前存储的所有的锁
func (x *SqlBasedStorage) List(ctx context.Context) (iterator iterator.Iterator[*storage.LockInformation], returnError error) {

	db, err := x.options.ConnectionManager.Take(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		err := x.options.ConnectionManager.Return(ctx, db)
		if returnError == nil {
			returnError = err
		}
	}()

	sql, params := x.options.SqlProvider.ListLockInformationJsonStringSql(ctx, x.options.TableFullName)
	rows, err := db.QueryContext(ctx, sql, params...)
	if err != nil {
		return nil, err
	}
	return storage.NewSqlRowsIterator(rows), nil
}

func (x *SqlBasedStorage) Watch(ctx context.Context, lockId string) (<-chan *storage.LockInformation, error) {
	return storage.NewPollingLockWatcher(x, 500*time.Millisecond).Watch(ctx, lockId)
}

// Health 实现 storage.HealthCheckable：从连接管理器借一次连接做 PingContext，
// 验证数据库服务端可达。嵌入 SqlBasedStorage 的方言（mysql/postgresql 等）自动获得此能力。
func (x *SqlBasedStorage) Health(ctx context.Context) (returnError error) {
	// 方言（postgresql / sqlserver / oracle / db2 ...）嵌入的是 *SqlBasedStorage，
	// 零值方言的嵌入指针是 nil。此时 x 自身为 nil，`x.options` 直接解引用会
	// SIGSEGV——探针请求把进程打挂，比探测失败严重得多。这里必须挡在最前面。
	if x == nil || x.options == nil || x.options.ConnectionManager == nil {
		return fmt.Errorf("sql based storage not initialized (connection manager is nil)")
	}
	db, err := x.options.ConnectionManager.Take(ctx)
	if err != nil {
		return err
	}
	if db == nil {
		// 连接管理器交回 nil 是它自己的契约违背，这里必须转成错误，
		// 而不是让 db.PingContext 在探针请求里 panic（探针会被打挂整个进程）。
		return fmt.Errorf("sql based storage: connection manager returned nil db")
	}
	defer func() {
		if returnErr := x.options.ConnectionManager.Return(ctx, db); returnErr != nil && returnError == nil {
			returnError = returnErr
		}
	}()
	return db.PingContext(ctx)
}
