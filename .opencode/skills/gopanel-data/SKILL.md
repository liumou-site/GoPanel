---
name: gopanel-data
description: Use this skill when an AI coding assistant (CodeBuddy / Claude / opencode / Cursor 等) needs to query a running GoPanel instance's data — via its MCP endpoint or HTTP APIs — to inspect sites, certificates, containers, hosts, or run read-only SQL against the panel database.
---

# GoPanel - AI 数据接入（MCP / API）

GoPanel 面板内置 MCP 端点与数据工具，外部 AI 工具可以查询面板全部只读数据。
所有能力都受面板内「AI 数据工具权限」开关控制（默认关闭）。

## 1. 前置条件（管理员在面板里操作）

1. **开启权限开关**：AI 助手 → 配置 → 「数据工具权限」
   - `db_query`：允许只读 SQL 查询面板数据库
   - `api_request`：允许 GET 调用面板 `/api/` 接口
   - `logs_view`：允许查看任务/应用安装日志、容器运行日志与站内通知
   - `direct_action`（高危）：AI 助手对话内给出的命令免逐条审批直接执行
     （仅对话链路生效；危险命令守卫、超时与审计照常，MCP 不受此项影响）
2. **创建 API Key**：系统设置 → API Key → 新建（必须配置来源 IP 白名单）。
   MCP 用它鉴权；密钥形如 `gpk_xxx`，只在创建时展示一次。

## 2. MCP 端点

- 地址：`http(s)://<面板地址>/api/mcp`（无状态 JSON-RPC，仅 POST）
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

调用协议（tools/call）：

```json
{"jsonrpc":"2.0","id":1,"method":"tools/call",
 "params":{"name":"db_query","arguments":{"sql":"SELECT name, domain, ssl_enabled FROM reverse_proxy"}}}
```

执行失败返回 `isError: true`，`content[0].text` 为原因（最常见：权限开关未开、IP 不在白名单）。

### 禁用范围（api_request 会直接拒绝）

`/api/auth`、`/api/setup`、`/api/ai`、`/api/mcp`、`/api/agent`、`/api/manager/file`、
`/api/manager/settings`、`/api/manager/database`、`/api/ssh`、`/api/desktop`、`/api/bastion`、
`/api/backup`，以及路径中含 `download` / `export` / `private-keys` / `local-keys` /
`terminal` / `exec` 段的接口（证书私钥、备份包、密钥列表、终端执行类出口）。

## 4. 常用只读接口

- `GET /api/dashboard/summary` — 资源统计
- `GET /api/proxy/list?page=1&size=50` — 反向代理站点
- `GET /api/certificate/list` — 托管证书（不含私钥）
- `GET /api/manager/docker/containers?all=true` — 容器列表
- `GET /api/hostnode/list` — 受管主机节点
- `GET /api/dnsaccount/list` — DNS 账号（凭据已脱敏）

完整清单见面板 Swagger：`http(s)://<面板地址>/swagger/index.html`。

## 5. 常用表（db_query）

`reverse_proxy`（站点）、`certificate`（证书）、`upstream` / `upstream_node`（上游组/后端节点）、
`host_node`（受管主机）、`dns_account`（DNS 账号，凭据列加密）、`task_kv`（KV 存储）、
`operation_log` / `login_log`（审计）。字段以 `SELECT * ... LIMIT 1` 自行探查。

## 6. 安全约定

- 一切查询都是只读的；写操作请走面板界面或让管理员执行。
- API Key 属于高权限凭据：只放进环境变量 / 密钥管理，不要写入仓库或对话内容。
- 排查线上问题时优先 `panel_overview` → 再用 `db_query` / `api_request` 钻取细节。
