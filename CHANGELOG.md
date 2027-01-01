# Changelog

## v0.1.6
_发布日期：2027-01-01_

- fix: `Health` 对零值接收者（nil `*SqlBasedStorage`）加守卫。嵌入本基类的 SQL 方言
  （sqlserver / oracle / db2 / sqldb / access / sybase / teradata / snowflake / firebird /
  percona / oceanbase）在零值（未初始化）时嵌入指针为 nil，探针调用 `Health` 会直接
  解引用 `x.options` 触发 SIGSEGV——把服务进程打挂比返回「不健康」严重得多。
  现在返回 `sql based storage not initialized (connection manager is nil)`。

## v0.1.5
_发布日期：2027-01-01_

- feat: 实现可选接口 `storage.HealthCheckable`（`Health(ctx) error`），供 HTTP 服务的
  `/health` 做真实存储级探活（P1-4）。对连接管理器借到的连接执行 `PingContext`，mysql/postgresql 等嵌入本基类的方言自动获得该能力；连接管理器交回 nil 时返回错误而不是 panic。

## v0.1.4
_发布日期：2027-01-01_

- feat: 新增可选接口 `CreateTableScriptProvider`，让「没有 CREATE TABLE IF NOT EXISTS」的方言
  （实测 Firebird 5）用脚本（EXECUTE BLOCK）完成幂等建表；`Init` 用类型断言探测，未实现的
  方言仍走原单语句路径，不破坏现有方言提供者（SqlProvider 公开接口未改动）

## v0.1.3
_发布日期：2026-12-30_

- build: 依赖对齐到 go-storage v0.2.0 / go-storage-lock v0.3.8

## v0.0.3
_发布日期：2026-10-24_

- build: require published go-events v0.0.5

## v0.0.2
_发布日期：2026-10-12_

- 该版本仅重新打标签，无新增提交

## v0.0.1
_发布日期：2026-10-12_

- build: 依赖改为已发布版本，移除本地 replace

## v0.1.2
_发布日期：2026-12-30_

### 测试

- 临时探针 zz_* 转正为正式回归测试

