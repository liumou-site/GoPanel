# 备份中心

统一管理备份账号、备份记录与定时计划；应用 / 数据库 / 目录三类目标共用同一套备份、记录、保留与恢复体系。

## 架构

```
handler/backup ── service/backup ── repository/backup{account,record,plan}
                     │
                     ├─ Storage 抽象（LOCAL / S3 兼容，minio-go）
                     ├─ task 任务中心（手工备份 / 恢复异步执行）
                     ├─ database.DumpToFile / RecoverFromFile（库引擎复用）
                     └─ Scheduler（robfig/cron，计划变更即 Reload）
```

- 模型：`backup_account` / `backup_record` / `backup_plan`（`internal/model/backup`）
- 服务：`internal/service/backup`（单文件 ≤250 行，按职责拆 `app_*` / `db_*` / `dir_*`）
- 路由：`/api/backup/*`（`internal/handler/backup`）

## 备份账号

- 内置 `localhost`（LOCAL，根目录 `data/backup`，不可删除）；新增仅允许 S3 类型
  （Endpoint / Region / Bucket / AccessKey / SecretKey / 根前缀 / path-style）。
- 凭据以 AES-256-GCM 密文入库（`secret.ContextBackupCredential` 域），接口只回掩码。
- 支持连通性测试（已保存账号回写状态；表单可先测后存）。

## 备份包格式

单层 `tar.gz`，顶层平铺：

| 目标 | 内容 |
|------|------|
| 应用 | `manifest.json` + `app/workdir.tar.gz`（compose+.env+目录内挂载）+ `mounts/<n>.tar.gz`（工作目录外 bind 挂载）+ `db/<n>.sql.gz`（关联库 dump） |
| 数据库 | `manifest.json` + `db/dump.sql.gz`（redis 为 `dump.rdb`、mongo 为 `dump.gz`） |
| 目录 | `manifest.json` + `dir/payload.tar.gz`（整目录，支持排除规则） |

- `manifest.json` 记录归属（ident / 实例 / 路径）与内容清单，恢复前强制校验。
- 应用关联库发现：解析 `.env`（或安装 Vars）的 `DB_PORT` / `DB_NAME`，按端口匹配
  本机数据库实例；匹配不到跳过并在记录 message 告警，不阻断整体备份。

## 记录与保留

- `backup_record`：目标、文件名、大小、状态、触发方式（manual / plan）、账号集合。
- 大小在备份完成时落库（本地 Stat / 远端 StatObject），列表页零外部请求。
- 删除记录同时删除本地与全部远端账号上的对象。
- 保留策略按「计划 + 目标」保留最近 N 份，超出部分逐账号清理。

## 恢复语义

- 手工备份 / 恢复走任务中心（`TypeBackup` + `OperateBackup/OperateRestore`），
  恢复任务不可强杀；计划备份在 cron goroutine 内同步执行（重试 `plan.retry` 次）。
- 应用恢复：manifest 归属校验 → 当前工作目录打回滚快照 → 停服 → 换目录 →
  还原关联库 → 启动；失败自动回滚目录并尝试重启。
- 数据库恢复：manifest 指定实例与库名，dump 导入由 `database.RecoverFromFile` 完成。
- 目录恢复：原目录先挪走（`.bak-<时间>`），解包失败自动换回；跨路径还原同样受白名单约束。

## 目录白名单（目录备份）

面板工作目录 + `/opt` + `/srv` + `/var/www` + `/home`（存在才生效）。
入参经 `Abs + EvalSymlinks` 后做前缀判断，杜绝符号链接与 `..` 逃逸。

## 计划

`backup_plan`：目标类型 + 目标集合（逗号分隔 ID，空 = 全部）+ 5 段 cron +
账号集合 + 保留份数 + 重试次数。`next_run_at` 供展示；`running` 标记防重叠，
进程内互斥为第一道闸、DB 标记为持久化兜底（面板重启时由 `Boot()` 清零）。
