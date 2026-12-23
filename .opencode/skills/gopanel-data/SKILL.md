---
name: gopanel-data
description: Use this skill when an AI coding assistant (CodeBuddy / Claude / opencode / Cursor 等) needs to inspect or manage a running GoPanel instance — via its MCP endpoint or HTTP APIs — to read sites, certificates, containers, hosts, run read-only SQL, or manage containers, apps, sites, certificates, DNS, policies and tasks.
---

# GoPanel - AI 接入（MCP / API）

GoPanel 面板内置 MCP 端点（Streamable HTTP，无状态 JSON-RPC 2.0），外部 AI 工具可以查询面板数据，并在管理员授权后调用业务管理接口。
查询类能力受「AI 数据工具权限」开关控制（默认关闭）；写管理能力受「允许 MCP 管理面板」开关 + API Key 业务权限双重控制（默认关闭）。

## 1. 前置条件（管理员在面板里操作）

1. **开启权限开关**：AI 助手 → 助手权限
   - `db_query`：允许只读 SQL 查询面板数据库
   - `api_request`：允许 GET 调用面板 `/api/` 接口
   - `logs_view`：允许查看任务/应用安装日志、容器运行日志与站内通知
   - `direct_action`（高危）：AI 助手对话内给出的命令免逐条审批直接执行（仅对话链路生效；危险命令守卫、超时与审计照常，MCP 不受此项影响）
   - `mcp_manage`（高危）：允许通过 MCP 的 `panel_api` 工具调用业务管理接口（写操作）
2. **创建 API Key**：系统设置 → API Key → 新建（必须配置来源 IP 白名单）。MCP 用 `X-API-Key: gpk_xxx`（或 `Authorization: Bearer gpk_xxx`）鉴权。
   - 调用 MCP 端点需要 `mcp:read`
   - 通过 MCP 管理需要 `mcp:write`，以及目标业务资源的 `read` / `write` 权限（例如容器 `manager/container:write`、应用商店 `store:write`、反向代理 `proxy:write`）

## 2. MCP 端点

- 地址：`http(s)://<面板地址>/api/mcp`（无状态 JSON-RPC，POST；GET 返回 405，不提供 SSE）
- 协议：兼容 `2024-11-05` / `2025-03-26` / `2025-06-18`（initialize 按客户端请求协商），支持单请求、JSON-RPC 批量请求与通知
- 鉴权：请求头 `X-API-Key: gpk_xxx`（或 `Authorization: Bearer gpk_xxx`）
- 若面板启用了「安全入口」，还需追加请求头 `EntranceCode: <base64(入口路径)>`

客户端配置示例（通用 streamable-http / JSON-RPC）：

```json
{
  "mcpServers": {
    "gopanel": {
      "url": "http://127.0.0.1:12395/api/mcp",
      "headers": { "X-API-Key": "gpk_xxx" }
    }
  }
}
```

## 3. MCP 工具

| 工具 | 说明 | 开关 |
| --- | --- | --- |
| `panel_overview` | 面板只读概览：资源统计、负载/磁盘水位、证书到期、节点离线、容器异常、站点清单 | 常开 |
| `db_query` | 只读 SQL（仅 SELECT/WITH/EXPLAIN，自动补 LIMIT 200，行/字节双上限） | db_query |
| `api_request` | GET 调用面板 `/api/` 接口（带查询串，如 `/api/proxy/list?page=1&size=20`） | api_request |
| `app_logs` | 后台任务与应用安装日志：task_id 留空列最近任务，填写返回该任务日志尾部 | logs_view |
| `container_logs` | 容器运行日志尾部（container 必填，tail/since 可选） | logs_view |
| `notifications` | 站内通知（level/unread_only/limit 可选） | logs_view |
| `panel_api` | 管理调用面板业务接口：`method` + `path` + 可选 JSON `body` | mcp_manage + mcp:write |

### 3.1 panel_api 管理调用

```json
{"jsonrpc":"2.0","id":1,"method":"tools/call",
 "params":{"name":"panel_api","arguments":{
   "method":"POST",
   "path":"/api/store/apps/1379/apply",
   "body":{"execute":true,"auto_start":true,"values":{"HTTP_PORT":"12337"}}
 }}}
```

- 支持方法：`GET` / `POST` / `PUT` / `DELETE` / `PATCH`
- 可用业务域（还需 API Key 具备对应资源权限）：
  - 容器与编排：`/api/manager/container/...`
  - 应用商店：`/api/store/apps`、`/api/store/installed`、`/api/store/apps/{id}/apply`、`/api/store/installed/{id}/uninstall` 等
  - 反向代理/上游/证书/DNS：`/api/proxy/...`、`/api/upstream/...`、`/api/certificate/...`、`/api/dnsaccount/...`
  - 安全与网络：`/api/firewall/...`、`/api/port/...`、`/api/route/...`、`/api/waf/...`、`/api/virus/...`
  - 任务与计划任务：`/api/tasks/...`、`/api/cron/...`
  - 数据库管理：`/api/manager/database/...`；服务管理：`/api/manager/services/...`、`/api/manager/systemd/...`
- 写操作可能创建后台任务，返回 `task_id` 后可用 `GET /api/tasks/{id}` 查询进度与日志；响应上限 64KB，请求体上限 128KB。
- `panel_api` 返回 `isError: true` 表示执行失败或下游 HTTP 4xx/5xx；`content[0].text` 是包含 `status` / `body` / `elapsed_ms` 的 JSON。

### 3.2 禁用范围

`panel_api` 白名单之外的接口一律拒绝；即使落在允许业务域内，路径段包含 `download` / `export` / `private-key` / `local-key` / `terminal` / `exec` 子串也会拒绝（含 `container_export`、`container_file_download` 等）。
文件管理、系统设置、API Key、用户/RBAC、备份升级、节点接入、SSH/堡垒机/桌面等接口不在 MCP 可管理范围。

### 3.3 调用协议示例（只读工具）

```json
{"jsonrpc":"2.0","id":1,"method":"tools/call",
 "params":{"name":"db_query","arguments":{"sql":"SELECT name, domain, ssl_enabled FROM reverse_proxy"}}}
```

执行失败返回 `isError: true`，`content[0].text` 为原因（最常见：权限开关未开、IP 不在白名单、缺少 `mcp:write` 或目标资源权限）。

## 4. 常用只读接口

- `GET /api/dashboard/summary` — 资源统计
- `GET /api/proxy/list?page=1&size=50` — 反向代理站点
- `GET /api/certificate/list` — 托管证书（不含私钥）
- `GET /api/manager/container/containers?all=true` — 容器列表
- `GET /api/hostnode/list` — 受管主机节点
- `GET /api/dnsaccount/list` — DNS 账号（凭据已脱敏）
- `GET /api/store/installed` — 已安装应用

完整清单见面板 Swagger：`http(s)://<面板地址>/swagger/index.html`。

## 5. 常用表（db_query）

`reverse_proxy`（站点）、`certificate`（证书）、`upstream` / `upstream_node`（上游组/后端节点）、
`host_node`（受管主机）、`dns_account`（DNS 账号，凭据列加密）、`task_kv`（KV 存储）、
`operation_log` / `login_log`（审计）。字段以 `SELECT * ... LIMIT 1` 自行探查。

## 6. 安全约定

- 查询工具只读；写操作必须由管理员显式开启 `mcp_manage`，并给 API Key 授予 `mcp:write` 与最小必要的业务资源权限。
- API Key 属于高权限凭据：只放进环境变量 / 密钥管理，不要写入仓库或对话内容。
- 排查线上问题时优先 `panel_overview` → 再用 `db_query` / `api_request` 钻取细节；管理写操作前先 GET 确认对象与参数，执行后通过任务中心接口核对结果。
