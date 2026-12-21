# 操作日志

「系统管理 → 操作日志」回答一个审计问题：**谁、在什么时候、从哪个 IP、
对面板做了什么、结果如何**。与「登录日志」（只回答谁登录了）分工不同。

## 一. 记录哪些事件

| 分类 | 触发点 | 动作标识 |
| --- | --- | --- |
| `write` 操作记录 | 面板写接口（POST/PUT/PATCH/DELETE）由中间件自动采集 | `create` / `update` / `delete` |
| `login` 登录事件 | 登录成功、登录失败（含验证码/账号/禁用原因）、登出 | `login` / `login_fail` / `logout` |
| `block` 访问拦截 | IP 锁定、安全入口、未登录/会话失效、IP 白名单、Host 白名单 | `block_lock` / `block_entry` / `block_auth` / `block_other` |

动作由方法与路径模板推断（`service/operationlog/action.go`）：
`DELETE` 或路径含 `delete` → 删除；含 `update/enable/disable/start/stop/restart/reload` → 修改；
含 `add/create/upload/import` → 新增；其余 POST 归为「新增/执行」。

**不采集**：登录链路（由 handler 精确记录，避免重复）、`/api/progress`、
`/api/system/*`（高频轮询）、WS 票据接口。

## 二. 三条硬约束

1. **不记内容**。只落路径（路由模板，如 `/api/proxy/:id`）、账号、IP、UA、
   状态码、耗时与结论。请求体/响应体里常有口令、私钥与 API Key，落库等于
   把凭据又抄了一份到表里。
2. **异步落库**。采集点只打包 `Entry`，写库在独立 goroutine；
   库未就绪或写失败只打应用日志，业务请求不受影响。
3. **只读 + 清理**。没有新增/修改接口；唯一写动作是按保留天数清理，
   且清理本身也记一条审计（否则「谁清了日志」无从追溯）。

## 三. 数据与接口

表 `gopanel_operation_log`（`internal/model/nging/operation.go`），
按 `created` 倒序分页，常用过滤列建了索引。

| 接口 | 说明 |
| --- | --- |
| `GET /api/operation-log` | 列表：`category` / `action` / `username` / `ip` / `path` / `success` / `day` / `page` / `size` |
| `GET /api/operation-log/meta` | 分类与动作的取值 + 中文名（前端筛选控件） |
| `DELETE /api/operation-log` | 清理：`{"keepDays":30}` 保留最近 30 天；`{"all":true}` 清空 |

分层：`internal/model/operationlog`（契约）→ `internal/repository/operationlog`
（查询/写入/按时间删除）→ `internal/service/operationlog`（字段补齐、动作推断、
异步写入）→ `internal/handler/operationlog`（REST）。

## 四. 与登录日志的关系

| | 登录日志 `gopanel_login_log` | 操作日志 `gopanel_operation_log` |
| --- | --- | --- |
| 回答 | 谁登录了 | 谁做了什么 / 谁被拦了 |
| 写入 | webcore 登录链 / 仓储 | 中间件 + 登录 handler |
| 前端 | 尚无独立页面 | 系统管理 → 操作日志 |

排查异常登录时先看操作日志的 `block` 分类（连成串的锁定拦截说明爆破仍在继续），
再看 `login` 分类确认是否成功进入。
