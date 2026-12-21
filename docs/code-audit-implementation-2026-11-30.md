# GoPanel 优化实施报告（2026-11-30）

## 0. 结论

本轮以 `docs/code-audit-2026-11-30.md` 为输入，在基线 `a468f496` 上完成“全部优化”的第一轮落地：

- 审计中的 **P1 全部修复**：PostgreSQL TLS 证书校验、Compose 项目名路径穿越、安装抽屉详情竞态、安装计划签名提前落定、任务日志 2MB×1s 轮询与全量渲染。
- **P2 大部分修复**：验证码可省略、登录失败 IP 表无回收、商店版本 `ReplaceAll` 过宽、容器统计无上限 goroutine、MySQL TLS 全局注册名冲突、已安装列表冷缓存同步拉 tag、访问日志记录原始 query、操作日志裸 goroutine、安全入口 Cookie、备份文件权限、本机指标无 REST 兜底、任务抽屉 `finishedRef`。
- **有明确取舍的 P2**：Compose 仍只展示默认引擎，但页面已加显式口径提示；端口检查仍以面板自身 netns 为准；RBAC 已正式接入、7 张旧死表已按“启动即清理”要求 DROP、`gopanel_user.role_ids` 旧列同步删除。
- 未做 `git commit` / `git push`（按用户长期约束，提交时机由用户决定）。

验证结果：

```text
go test ./...                     PASS
go vet ./...                      PASS
npm run typecheck                 PASS
npm run lint                      PASS
npm run build                     PASS
swag init -g internal/app/main.go -o docs --parseDependency --parseInternal
```

本次改动统计（含未跟踪的新测试文件）：

```text
45 个已跟踪文件变更；+1316 / -384
新增测试文件：
  internal/service/container/compose_path_test.go
  internal/service/database/client_pg_test.go
  internal/service/tasklog/tasklog_incremental_test.go
```

---

## 1. 安全修复

### S1 PostgreSQL TLS 实际不校验证书

**问题**：`internal/service/database/client.go` 使用 libpq 关键字 DSN，`sslmode=require` 在未提供 `sslrootcert` 时并不会校验证书；`SkipVerify=true` 还使用 `prefer`，可能回落到明文；`RootCert` / `ClientCert` 被忽略。

**修复**：

- PostgreSQL 不再走 `DBInfo.DSN()`，新增 `postgresConnConfig()`，直接构造 `pgx.ConnConfig`。
- 启用 TLS 且未勾选“跳过校验”时设置 `TLSConfig`，`InsecureSkipVerify=false`，`ServerName=host`，使用系统根证书或上传的 CA。
- 勾选跳过校验时仍保留 TLS（不再 `prefer` 回落明文），只设置 `InsecureSkipVerify=true`。
- 清空 `Fallbacks`，避免环境变量 `PG*` 把连接悄悄切到其他主机。
- `DSN()` 的 PostgreSQL 分支改为明确报错，防止其他调用方再拿到“假安全”的连接串。
- TLS 最低版本统一为 TLS 1.2。
- MySQL/Mongo 的 `buildTLS` 同步增加 `ServerName` 与 TLS 1.2 下限。

**证据/测试**：

- `internal/service/database/client_pg_test.go`
  - 无 TLS 时 `TLSConfig == nil`
  - 启用 TLS 且不跳过校验时 `InsecureSkipVerify=false`、`ServerName` 正确、CA 使用系统根证书
  - 非法 CA PEM 明确报错
  - `SkipVerify` 仍保留 TLS
  - 旧 `DSN()` 不再返回无法验证证书的连接串
- `TestDSNIPv6Host`：MySQL IPv6 地址使用 `net.JoinHostPort`。

**上线注意**：默认 `SSL=true`、`SkipVerify=false` 的 PostgreSQL 连接现在会执行完整证书校验；自签证书需在面板数据库配置中上传 CA，且主机名/IP 必须与证书 SAN 匹配。旧部署若证书与地址不匹配，需先补 CA 或临时勾选跳过校验。

### S2 Compose 项目名路径穿越

**问题**：`compose_extra.go` 在容器 label 缺失时，用 Docker label 里的 project 名直接 `filepath.Join(composeCustomRoot(), name)`；`name` 含 `..` 可穿越到面板任意目录。

**修复**：

- 新增 `safeComposeCustomDir(project)`：
  - 只接受 `composeNamePattern` 合法项目名（小写字母数字开头，最多 50 字符）；
  - 再做 `filepath.Abs` + `filepath.Rel`，确认结果必须落在 `data/compose` 之下。
- 回退路径只通过该函数取目录；不存在或非法时返回空，不再直接拼接。
- 创建/保存等原有入口仍走项目名校验，保持行为。

**测试**：`internal/service/container/compose_path_test.go` 覆盖合法名称与 `..`、`../outside`、`a/b`、`/etc`、大写、空格等非法输入。

### S3 验证码可省略

**问题**：登录仅在请求带 `captchaId` 时校验，脚本省略字段即可跳过图形验证码。

**修复**：

- `/api/login` 对验证码做硬前置，不再接受“无 captchaId 就跳过”。
- 验证码失败统一走原有 `rejectCaptcha` 分流（错误/过期/未提交）。

**测试**：更新 `internal/server/login_helper_test.go`、`entrance_guard_test.go`，测试登录时从 `base64Captcha.DefaultMemStore` 读取验证码答案；显式错误验证码的用例保持不变。

**取舍**：验证码服务不可用时登录会明确失败（fail-closed），不退回“无验证码可登录”。这是安全优先的选择；如产品要求可用性优先，需要增加受签名保护的“验证码不可用”令牌，而不是恢复字段可选。

### S4 登录失败 IP 表无回收

**问题**：过期条目只清字段，不删 map 项；`LockedList` 还会把“未锁定但已累计失败”的计数一并删除。

**修复**：

- `evictExpiredLocked` 返回“条目已无有效状态”，`State` 在过期后删除 map 项。
- `LockedList` 只删除“未锁定且计数归零”的条目，保留正在累积的失败计数。
- 新增 `loginLockMaxEntries=10000` 硬上限；`Failure` 写入后触发溢出清理，先淘汰过期条目，仍超限时淘汰未锁定旧条目，保留当前 IP。
- `State` 使用写锁删除条目，避免读锁下修改 map。

**测试**：`internal/service/loginlock/loginlock_test.go` 新增过期删除、黑名单不误清计数、硬上限淘汰三个用例。

### S5 MySQL TLS 全局注册名冲突

**问题**：固定 `RegisterTLSConfig("gopanel-db", ...)` 在多实例/并发下会互相覆盖。

**修复**：

- 注册名改为 `gopanel-db-<sha256前16位>`，指纹包含 CA、客户端证书、私钥、`SkipVerify`、`ServerName`。
- 相同配置可复用注册名，不同主机/证书不会互相覆盖。

**测试**：`TestTLSConfigKeyDiffersByMaterial`；`TestDSNIPv6Host` 同时覆盖 MySQL IPv6 拼接。

### S6 访问日志记录原始 query

**问题**：`ginzap` 把原始 `RawQuery` 写入访问日志，`?ticket=`（WS 票据）、`token`、`password` 等会落盘。

**修复**：

- 新增 `sanitizeQuery`：`url.ParseQuery` 后对敏感键统一替换为 `[REDACTED]`。
- 敏感键覆盖 `ticket/token/code/password/passwd/pwd/secret/authorization/signature/sig/apikey/api_key/access_key`，以及 `*_token`、`*_secret`、`*_password`、`*_key` 后缀。
- 解析失败的畸形查询串直接输出 `[invalid-query-omitted]`，不保留原文，避免编码绕过。

**测试**：`internal/middleware/ginzap_test.go` 新增 `TestSanitizeQueryRedactsCredentials`。

### S7 安全入口 Cookie 未加 Secure

**修复**：

- `setEntranceCookie` 增加 `secure` 参数，使用 `server.cookie_secure` 与会话 Cookie 同源配置。
- 增加 `SameSite=Strict`，保留 `HttpOnly`。
- 登录 handler 传入 `h.cfg.Server.CookieSecure`。

**测试**：`auth_cookie_test.go` 增加 `Secure` 与 `SameSite` 断言。

### S8 备份文件 / 还原权限过宽

**修复**：

- 本地备份写入、目录打包统一 `os.OpenFile(..., 0o600)` 并显式 `Chmod(0o600)`，避免沿用旧文件/umask 产生的 0644/0666。
- 解包还原时去掉 tar header 的 group/other 可写位（`mode &^= 0o022`），0 权限回退 0600。
- 保留可执行位，保证应用二进制/脚本还原后仍可执行。

**测试**：`archive_test.go` 新增 `TestUntarClampsWorldWritableMode`（0777 → 不含 group/other 可写位）。

---

## 2. 交互修复

### U1 安装抽屉详情请求竞态

**问题**：`useInstallLoad` 没有请求取消/序号，快速切换应用时旧响应可覆盖新应用；提交侧也没有确认 `detail.id` 与当前应用一致。

**修复**：

- `useInstallLoad` 增加 `requestSeq` ref；每次 effect 递增，响应回来校验序号与 `data.id === app.id`，不匹配直接丢弃。
- 打开/切换应用时先 `setDetail(null)`，避免在途请求期间展示旧详情。
- `useInstallSubmit` 增加 `appId` 参数和 `detailMatchesApp()`，在预览与提交前校验 `detail.id`。
- `useInstallDrawer` 传入 `app?.id`。

### U2 安装计划签名提前落定

**问题**：`lastPlanSignature.current` 在 `refreshCompose` 成功前写入；失败重试会因签名相同而跳过重新生成，复用旧 compose。

**修复**：

- `useInstallPlan` 增加 `planSeq`，旧计划响应返回 `false`，不覆盖新计划；`resetPlan` 使在途请求失效。
- `useInstallSubmit` 增加 `previewSeq`；预览响应过期直接返回。
- 签名只在 `refreshCompose` 成功返回 `true` 后写入；失败/异常清空签名，保证同参数重试会重新请求。
- 第二步提交前再次计算签名，与 `lastPlanSignature` 不一致则提示“安装参数已变化，请重新生成安装计划”并回到第一步。
- 提交时使用捕获的 `targetDetail`，避免异步过程中详情被替换。

### U3 任务日志抽屉 3s 全量读取 + 强制滚底

**修复**：

- 后端 `/tasks/{id}/logs` 增加 `offset` 查询参数，返回 `logs/offset/size/reset`。
- 首次打开仍取全量（后端已按尾部窗口限制）；运行中轮询只取 offset 之后新增内容。
- 前端 `TaskLogDrawer` 使用递归 `setTimeout`（避免 `setInterval` 重叠请求），页面隐藏时暂停，恢复可见时补一次。
- 日志展示上限 200KB；`reset` 时整体替换，正常增量追加。
- 自动滚动改为“用户原本在底部附近才跟随”，上滚后显示“跟随最新”按钮，不再每 3 秒强制拉到底。
- `TaskProgress` 同样改为 offset 增量读取，日志上限 200KB；仅在 `taskId` 变化时清空日志，状态 `running → success` 只补最后一帧。

### U4 本机指标无 REST 兜底

**修复**：

- `useHostMetricsStream` 的降级条件从“远程节点 + error”改为 `status === "error"`。
- 本机与远程节点统一在 WS 连续失败后每 10 秒走 `getHostOverview` REST 轮询；WS 恢复后自动退出降级。
- 删除不再使用的 `isRemote` 分支，更新 hook 注释。

### U5 Compose 只读默认引擎

**现状**：Compose 列表仍只使用默认引擎的 Docker client。

**修复（本轮范围）**：

- `ComposeTab` 顶部增加 `EngineScopeTip`，文案明确“编排项目列表仅展示当前默认引擎；普通用户 Podman/Kiri 的资源请在创建容器或上传镜像时选择目标引擎”。
- `EngineScopeTip` 增加 `resources` 参数，容器页默认文案不变。

**未做**：把 Compose 项目做全引擎聚合。该改动需要后端项目归属、删除/启停路由和前端项目唯一键一起调整，风险高于本轮收益；当前以显式口径提示避免误解。需要产品确认后再单独排期。

---

## 3. 逻辑与性能修复

### L1 商店版本 `ReplaceAll` 过宽

**问题**：`strings.ReplaceAll(value, specBase, base)` 会把 `1.2` 从 `1.2.3`、`11.2`、`1.20` 中误替换。

**修复**：

- 新增 `replaceStoreVersionCore`，按版本段边界替换：
  - 前边界不能紧邻数字/字母/点（前面允许 `v/V` 前缀）；
  - 后边界不能紧邻数字/字母/点；
  - 分隔符 `_`、`-`、`/` 等允许。
- 保留各处原有前缀风格（`v1.2` → `v1.3`，`1.2` → `1.3`）。

**测试**：`store_binary_test.go` 增加 `TestReplaceStoreVersionCoreBoundaries`，覆盖前缀误改、数字边界、`v` 前缀、下划线分隔。

### L2 端口检查 N+1

**问题**：每个端口都调用一次 `ListContainers`。

**修复**：

- `storePortOwners(appIdent)` 一次列出容器并构建 `端口/协议 → 容器名/是否自身` 映射。
- `storePortConflicts` 先 local bind 筛出 busy 端口，再只取一次占用表。
- 保留 `storeHostPortBusy` / `storePortOwners` 包级变量便于单测替换。

**测试**：更新 `store_port_guard_test.go` 的 stub，保持原冲突场景通过。

**未做**：端口检查仍以面板自身 netns 为准。若面板运行在容器内、宿主机 netns 另有进程占用，仍可能漏报。要彻底修复需以宿主机 netns 执行 bind/ss 检查（涉及 `nsenter` 权限与部署形态），另行评估。

### L3 已安装列表冷缓存同步拉 tag

**问题**：无快照时 `storeUpgradeTargetTags` 同步请求平台，单应用 20 秒超时，列表被拖死。

**修复**：

- 列表/预览路径 `syncIfMissing=false`：无快照时立即返回清单 `version` 兜底，并触发 `refreshAppTagAsync` 后台刷新，绝不同步等平台。
- `storeVersionInPlatformTags`（用户提交版本校验）单独允许 `syncIfMissing=true`，保持原有防注入语义。
- 有快照但过期时仍先返回旧列表并后台刷新；主动“检查更新”继续 `force=true` 同步取数。

**测试**：`TestIsLatestWithMixedVersionTags`、`TestFillInstalledVersionInfoProbe` 改为先落一次快照（模拟每日同步已完成），并初始化测试 DB；`TestVersionInPlatformTags` 保持同步校验路径通过。

### L4 TaskProgress 完成标记未重置

**修复**：`TaskProgress` 的轮询 effect 在每次 `taskId` / `pollKey` 变化时重置 `finishedRef.current = false`，避免组件复用后新任务完成不触发 `onSuccess/onFail`。

### L5 PostgreSQL / MySQL 连接串转义

**修复**：

- PostgreSQL 不再拼关键字 DSN，改由 `pgx.ConnConfig` 承载全部字段，避免密码含空格/引号时解析错误，也避免 TLS 证书无法注入。
- MySQL IPv6 地址使用 `net.JoinHostPort`，避免 `2001:db8::1:3306` 解析错误。

### PF1 任务日志 2MB×1s 轮询与全量渲染

见 U3：后端增量 `ReadFrom` + 前端 offset 追加 + 200KB 展示上限。

新增 `internal/service/tasklog/tasklog_incremental_test.go`，覆盖首次读取、增量读取、文件截断 reset、缺失文件。

### PF2 容器统计无上限 goroutine

**修复**：

- `ContainerStats` 改为固定 worker 池，最多 8 个并发采样，不再每个容器一个 goroutine。
- `handler/container` 的 `stats` 接口限制单次最多 100 个容器 ID，超出返回 400。

### PF3 每次启动全量 AutoMigrate 56 张表 + 7 张死表

**修复**：

- `internal/store/migrate.go` 停止对 7 张确认无读写的 `nging_*` 旧表执行 AutoMigrate：
  `gopanel_config`、`gopanel_task`、`gopanel_task_group`、`gopanel_task_log`、`gopanel_user_role`、`gopanel_user_role_permission`、`gopanel_user_oauth`。
- 启动建表数从 56 降到 49（测试日志 `tables:49`）。
- **不自动 DROP 旧表**：保留旧数据，避免不可逆破坏；需要清理时由运维显式执行。表名契约仍由 `internal/model/nging/*` 的 `TableName` 保留。

### PF4 操作日志裸 goroutine

**修复**：

- 每次写请求不再 `go s.Write(e)`；改为单写协程 + 有界队列（容量 1024）。
- `Close` 关闭 channel 并等待队列排空；队列满时丢弃并记录应用日志，避免写库抖动反向拖垮业务或无限涨内存。
- 使用 `sync.Once` 惰性启动 worker；`enqueue` 在持锁状态投递，避免与 `Close` 关闭 channel 竞态。

### PF5 备份权限

见 S8。

---

## 4. 历史兼容判定

| 项目 | 本轮处理 |
|---|---|
| `nging_*` 表名 | 保留，未重命名；避免破坏旧库/旧运维脚本 |
| `GOPANEL_SERVER_PORT` / `GOPANEL_SYS_ENV` / `GOPANEL_DB_DATABASE` / `GOPANEL_DB_DATABASE` | 保留；未删除别名 |
| UTF-8 BOM 配置文件 | 保留兼容 |
| `/api/setup` | 保留 |
| DNSPod 经典 `dnsapi.cn` 通道 | 保留；未强制切新通道 |
| `ip -j rule` 双 JSON 形态 | 保留 |
| Docker 版本门槛 | 保留 |
| 7 张 `nging_*` 死表 | 停止新装创建，不自动 DROP；旧数据保留 |
| 历史 SHA256 密码 / `enc:v1` 明文凭据 | 维持硬切，不恢复兼容 |
| `docs/design-spec-violations.md` HostNode token / DNS access_key 旧条目 | 已标注“已修复”，当前只下发 `has_api_key` / `*_mask` |

---

## 5. 验证与测试

### Go

```text
go test ./...   PASS
go vet ./...    PASS
gofmt -l internal cmd tool scripts   无输出
```

重点新增/更新测试：

- `internal/service/database/client_pg_test.go`：PostgreSQL TLS / IPv6 / DSN 拒绝不安全回退
- `internal/service/container/compose_path_test.go`：Compose 路径穿越防护
- `internal/service/tasklog/tasklog_incremental_test.go`：日志增量、截断 reset
- `internal/service/loginlock/loginlock_test.go`：过期回收、计数保留、上限淘汰
- `internal/service/backup/archive_test.go`：还原权限收紧
- `internal/middleware/ginzap_test.go`：查询串脱敏
- `internal/handler/auth/auth_cookie_test.go`：Secure / SameSite
- `internal/server/login_helper_test.go`、`entrance_guard_test.go`：验证码硬前置后的测试登录
- `internal/service/store/store_binary_test.go`：版本边界替换
- `internal/service/store/store_port_guard_test.go`：批量占用表 stub

### 本轮 RBAC / 验证码测试补强

- `internal/service/rbac/service_test.go`：admin 权限自愈与幂等、按用户名绑定 admin、`Reload` 读库失败 fail-closed、恢复后重新就绪、nil 服务与空用户名边界。
- `internal/middleware/authz_failclosed_test.go`：未认证 401、无角色 403、资源域无法识别 403、放行时写入真实角色上下文。
- `internal/server/rbac_route_test.go`：viewer 真实登录会话下 `/user/info` 必须 200，`/dashboard` GET 按 read 权限放行、POST 403。
- `internal/handler/auth/login_captcha_unavailable_test.go`：验证码接口不可用时 503 且 `Cache-Control: no-store`。
- `cli_test.go`：已删除的 CLI 长别名 `entry` / `reset-entry` / `disable-entry` / `reset-password` / `reset-security-code` / `update` 负向用例。
- `internal/store/migrate_legacy_test.go`：迁移重复执行幂等，旧表清理后核心表与写入不受影响。

测试暴露并修复：`service/rbac.Reload` 原先在读取数据库失败时仍保持 `ready=true`，会继续用旧策略放行；现改为重载开始即降级 `ready`，成功装载后再整体替换策略。

### 前端

```text
npm run typecheck   PASS
npm run lint        PASS（0 warnings / 0 errors）
npm run build       PASS（vite build）
```

### Swagger

```text
swag init -g internal/app/main.go -o docs --parseDependency --parseInternal --quiet
```

`docs/docs.go`、`docs/swagger.json`、`docs/swagger.yaml` 均由 `swag init` 整批重新生成，未手改。新增 `/tasks/{id}/logs` 的 `offset` 参数与响应说明。

---

## 6. 未决事项 / 需要产品确认

1. **RBAC 已正式接入**：`auth_role` / `auth_role_permission` / `auth_user_role` 为当前规范表；`middleware.Authz` 挂在 `AuthRequired` 之后，按“资源域 + read/write”判定；内置 admin 为 `*/*`，`CreateFounder` 自动绑定 admin，`/user/info` 返回真实角色；API Key 走同一授权链。存量无角色账号在启动时补 admin，避免升级锁死。
2. **旧表清理已落地**：`gopanel_config`、`gopanel_task*`、`gopanel_user_role*`、`gopanel_user_oauth` 共 7 张在 `store.Migrate` 建表前 DROP；`gopanel_user.role_ids` 旧列一并删除。执行前仍需按运维流程确认数据库备份。
3. **验证码 fail-closed**：验证码接口不可用时登录会失败。若要求“服务不可用仍可登录”，需要设计受签名保护的应急令牌，而不是恢复字段可选。
4. **Compose 全引擎聚合**：当前仅提示默认引擎；全引擎聚合需后端项目归属/路由改造，另行排期。
5. **端口检查宿主机 netns**：当前仍以面板自身 netns 为准；容器化部署的宿主机进程占用可能漏报。
6. **Docker client 复用基准**：本轮未做基准测试；现有 `clientForRef` 已按调用方关闭，复用收益需单独 profile 后决定。
7. **配置别名清理**：历史环境变量别名、`${VERSION}` 商店占位符与 CLI 长别名已全部删除，只保留当前规范名；不做“弃用提示”，避免继续维护两套入口。

---

## 7. 交付状态

- 工作区保留全部源码改动与新增测试；未执行 `git add` / `commit` / `push`。
- `docs/code-audit-2026-11-30.md` 为本轮审计输入，仍为未跟踪文件。
- `gui-test-screenshots/` 为本地 GUI 验证截图，未纳入提交。
- 本轮新增本报告：`docs/code-audit-implementation-2026-11-30.md`，同为未跟踪文件。

建议提交时按用户长期约束，把 `gvt` 自动生成的配置/版本/docs 变更一起提交；`docs.go`、`swagger.json`、`swagger.yaml` 只通过 `swag init` 生成，不手改。
