# 运行日志导出

「系统设置 → 运行日志」把面板日志目录里的运行日志打包成 ZIP 下载，
用于贴工单、进聊天窗口或交给别人看现场。

## 一. 为什么要有

面板跑在用户自己的机器上，日志在宿主机 `/var/log/gopanel`（不可写时回落
`data/logs`）。出问题时让用户开终端 `scp` 是伪需求；而日志里混着主日志、
轮转历史和一串专用日志，散着给等于让人自己猜哪个有用。

## 二. 覆盖范围

| 类别 | 文件 |
| --- | --- |
| 主日志 | `gopanel.log`（JSON 行，每行一条记录） |
| 轮转历史 | `gopanel.log.<时间戳>.log`（单文件到达上限后重命名而来） |
| 专用日志 | `db-init.log` / `upgrade.log` / `install.log` / `service.log` / `ssh-guardian.log` |
| 包内说明 | `README.txt`（列出收录项、未收录原因、脱敏说明） |

**选取规则**：主日志必取，其余按修改时间倒序，最多 10 份；
总量上限 128MB，超出的更旧文件在页面上回显「未收录 + 原因」。

## 三. 接口

两个接口，均需登录（挂在 `/manager/settings` 下）：

| 接口 | 说明 |
| --- | --- |
| `GET /api/manager/settings/log_export` | 目录现状：路径、轮转上限、级别、收录清单、未收录原因 |
| `GET …/log_export/download` | 流式下载 ZIP，文件名 `gopanel-logs-<时间戳>.zip` |

打包逻辑在 `internal/service/logexport`：

- `collect.go` 扫描目录、挑文件、生成包内说明；
- `archive.go` 流式 ZIP 写出（`io.Copy` 级别，不整包进内存）；
- `redact.go` 逐行脱敏。

## 四. 两条边界

1. **单文件超 32MB 只保留尾部**：排查现场几乎总在最后，头部多是历史日常请求。
   被截断的条目名以 `.tail` 结尾，且丢弃被切开的首行（半个 JSON 比没有更误导）。
2. **逐行脱敏**：`Authorization`（保留 Bearer / Basic 前缀）、`X-API-Key`、
   `password` / `secret` / `token` / `private_key` / `cookie` 等键的值替换为 `***`。
   导出包是要发给别人的，宁可遮错不可漏。

符号链接一律跳过 —— 日志目录里若有指向面板外的链接，不应被顺手导出。

## 五. 不做的事

- 不提供「在线日志查看器」：日志是 JSON 行，检索用 `grep request_id` 更快；
- 不支持按时间范围裁剪：文件维度已经足够，加时间维度只会让「为什么少了行」更难解释。
