# GoPanel 代码库优化与历史兼容审计报告

- 审计对象：`/vdb/git/cnb/liumou178/GoPanel`
- 审计基线：`a468f496`（`origin/master` 同为 `a468f496`）
- 审计日期：2026-11-30
- 审计性质：只读静态审计；未修改任何代码，未执行 commit / push
- 代码规模：Go 约 242,532 行；管理端 TS/TSX 约 27,975 行；`internal` 业务域 60+
- 近期基线：容器多引擎改造已提交为 `614a3623`；CNB 构建 `cnb-h7c-1k8hn59f9` 的 4 条流水线均成功

> 结论先行：没有发现可直接远程利用的 P0 漏洞，但存在若干会实际影响上线质量的 P1/P2 问题。最值得先处理的是 PostgreSQL TLS 校验失效、Compose 项目名路径穿越、商店安装抽屉的竞态与过期计划、任务日志每秒 2MB 轮询，以及 56 张表每次启动全量 AutoMigrate 和 7 张已死历史表。

---

## 1. 审计方法与边界

1. 先以 `git log` / `git status` 确认基线，确保审计基于最新 `master`，工作区仅有未跟踪的 `gui-test-screenshots/`。
2. 用宽泛关键词检索历史兼容标记：Go 侧 459 处、前端 223 处 / 134 文件。该结果是“候选面”，大量为“历史日志保留”“历史数据查询”等正常产品语义，不能直接等同于技术债。
3. 对候选点逐个读实现、调用方与测试，区分：
   - 数据库/外部契约：不能按普通旧代码删除；
   - 有意的硬切：不恢复兼容，但要补升级说明；
   - 真正死代码：无调用方、无数据依赖，可进入清理批次；
   - 误报：有 `#nosec` 理由或已有防护，不重复修。
4. 安全面重点核查 TLS、路径拼接、命令执行、归档解压、认证/验证码、锁与日志；性能面重点核查轮询、日志读写、批量 Docker API、启动迁移与 goroutine 生命周期。
5. 本轮未做运行时压测、未跑全量测试、未做真实旧库升级演练；报告中的“影响”是基于代码路径的静态判断，置信度在表中标注。

### 1.1 优先级别定义

- **P1**：应在本轮发布前修复；有明确安全/正确性影响，或会造成用户安装错误配置。
- **P2**：应进入下一迭代；影响体验、性能或可维护性，有明确复现路径。
- **P3**：加固/清理项；不阻塞发布，但应在兼容窗口内处理。

---

## 2. 结论摘要

### 2.1 最优先处理的 6 件事

1. **PostgreSQL TLS 实际没有校验证书**：`sslmode=require` 在未提供 `sslrootcert` 时会被 pgx 当作 `InsecureSkipVerify`；`SkipVerify=true` 又使用 `prefer`，可能直接回落明文。详见 S1。
2. **Compose 项目名可路径穿越**：`composeConfigPath` 在找不到容器 label 时，直接把用户传入的 `project` 拼到 `data/compose` 下，未校验 `..`；保存编排/环境变量接口可读写面板工作目录之外的同名文件。详见 S2。
3. **安装抽屉存在请求竞态**：切换应用时旧的 `getStoreAppDetail` 响应可能覆盖新应用详情，导致按旧应用的挂载/端口/选项安装。详见 U1。
4. **安装计划签名在请求成功前就写入**：预览失败后再次点击同参数预览，会直接用上一次的旧 compose 进入第二步，可能提交过期配置。详见 U2。
5. **任务日志轮询过重**：安装进度弹窗每 1 秒拉取最多 2MB 日志并整段重渲染 `<pre>`；任务抽屉每 3 秒重复拉全量尾段，且强制滚到底部。详见 U3 / PF1。
6. **迁移层没有版本化**：启动时对 56 张表逐表 `AutoMigrate`，其中 7 张是已无业务读写的 `nging_*` 历史表；既拖慢启动，也让“删除旧表”永远没有安全入口。详见 H2 / P3。

### 2.2 历史兼容结论

- **必须保留的契约**：`nging_*` 表名（尤其 `gopanel_user`、`gopanel_login_log`、`gopanel_operation_log`、`gopanel_code_verification`、`gopanel_sending_log`）、环境变量别名、安装向导 `/api/setup`、DNSPod 经典通道、`ip -j rule` 双 JSON 形态、Docker 版本门槛。
- **可以清理的死代码**：`gopanel_config`、`gopanel_task`、`gopanel_task_group`、`gopanel_task_log`、`gopanel_user_role`、`gopanel_user_role_permission`、`gopanel_user_oauth` 七张表及其模型；以及未接线的 Casbin RBAC（若产品确认长期单管理员）。
- **不能恢复的硬切**：历史 SHA256 密码、`enc:v1` 密文与明文安全码。它们是开发阶段明确决策，应补升级 runbook，而不是加回兼容分支。
- **文档纠偏**：`docs/design-spec-violations.md` 中“HostNode token 随响应输出”已不成立，当前 `View` 只返回 `has_api_key`；不要按旧报告重复改代码。

---

## 3. 问题优先级矩阵

| ID | 级别 | 域 | 问题 | 影响 | 置信度 |
|---|---|---|---|---|---|
| S1 | P1 | 安全 | PostgreSQL TLS 校验失效 / CA 被忽略 | 中间人可读数据库凭据与数据；界面“默认校验证书”不成立 | 高 |
| S2 | P1 | 安全 | Compose 项目名路径穿越 | 已登录用户可越界读 compose/.env，特定条件下越界写 | 高 |
| U1 | P1 | 交互/逻辑 | 安装详情请求竞态 | 可能按旧应用的参数安装 | 高 |
| U2 | P1 | 交互/逻辑 | 安装计划签名提前落定 | 预览失败后重试会提交旧 compose | 高 |
| PF1 | P1 | 性能 | 任务日志 2MB × 1s 轮询 + 全量渲染 | 安装弹窗卡顿、带宽放大、日志回退 | 高 |
| S3 | P2 | 安全 | 登录验证码可省略 | 验证码形同虚设，放大撞库 | 高 |
| S4 | P2 | 安全 | 登录失败 IP 表无回收 | 大量失败 IP 造成内存增长 | 高 |
| L1 | P2 | 逻辑 | 商店版本号 `ReplaceAll` 过宽 | 短版本号可能改写 URL 主机/路径 | 中高 |
| L2 | P2 | 逻辑 | Compose 仅默认引擎，无引擎维度 | 多引擎下项目不可见/操作失败 | 高 |
| PF2 | P2 | 性能 | 容器统计无并发/数量上限 | 大批量 ID 可打出大量 Docker stats 流 | 高 |
| PF3 | P2 | 性能 | 56 表每次启动 AutoMigrate | 启动变慢、DDL 竞争、旧表无法退场 | 中 |
| S5 | P2 | 安全 | MySQL TLS 全局注册名固定 | 并发不同数据库配置可能串用 CA | 中 |
| PF4 | P2 | 性能 | 已安装列表冷缓存同步拉 tag | 首屏可能被 20s 级网络请求阻塞 | 中高 |
| S6 | P2 | 安全 | 访问日志记录原始 query | WebSocket 一次性票据、路径进入日志 | 中 |
| L3 | P2 | 逻辑 | 端口占用检查只在面板 netns | 容器化面板可能漏报宿主机端口；且逐端口全量列容器 | 中 |
| PF5 | P3 | 性能 | 操作日志每次写请求裸起 goroutine | 高频写下 goroutine 无界 | 中 |
| PF6 | P3 | 性能 | 每个容器操作新建 Docker client | 连接复用不足，远程端点握手开销 | 低 |
| U3 | P2 | 交互 | 任务抽屉 `setInterval` 重叠 + 强制滚底 | 慢网下日志乱序、用户无法向上翻 | 高 |
| U4 | P3 | 交互 | 本地指标 WS 失败无 REST 兜底 | 本机仪表盘可能停在错误态 | 中 |
| L4 | P3 | 逻辑 | TaskProgress `finishedRef` 不随 taskId 重置 | 组件复用场景回调不触发 | 中 |
| S7 | P3 | 安全 | 安全入口 Cookie 无 Secure/SameSite | HTTP 场景可被窃取/跨站携带 | 中 |
| S8 | P3 | 安全 | 备份恢复按归档头设置 0777 | 可恢复出 world-writable 文件 | 低中 |
| H1 | P2 | 历史兼容 | RBAC 半成品未接线 | 单管理员下不是越权漏洞，但形成“假安全”与死依赖 | 高 |
| H2 | P2 | 历史兼容 | 7 张死表仍参与迁移 | 启动成本 + 数据保留决策长期悬空 | 高 |

---

## 4. 安全 findings

### S1（P1）PostgreSQL TLS 校验失效，`RootCert` 未生效

**证据**

- `internal/service/database/client.go:95-112`：PostgreSQL 分支只拼 DSN：
  - `SSL && SkipVerify` → `sslmode=prefer`
  - `SSL && !SkipVerify` → `sslmode=require`
  - 没有把 `RootCert` 写入 `sslrootcert`，也没有设置 `ServerName`。
- pgx v5 的 `configTLS` 语义（本机模块源码 `pgconn/config.go:984-1040`）：
  - `require` 在没有 `sslrootcert` 时设置 `InsecureSkipVerify = true`；
  - `prefer` 同样不校验证书，并允许回落到非 TLS 连接。
- 代码注释 `buildTLS` 写着“默认校验证书”，但 PostgreSQL 路径根本没有调用 `buildTLS`。

**影响**

- 用户勾选“启用 SSL”、不勾“跳过校验”时，连接仍可能被中间人解密；这与 UI 的安全预期相反。
- 勾选“跳过校验”时使用 `prefer`，服务端不支持 TLS 会直接明文传输数据库密码与查询。
- 自定义 CA 完全不起作用，私有 CA 部署只能“碰巧”连上，无法真正校验。

**建议**

- 不要继续用字符串 DSN 拼 PostgreSQL TLS。用 `pgx.ParseConfig` 构造配置，显式设置 `TLSConfig`：
  - `SSL && SkipVerify`：TLS 必须启用、跳过链校验（`InsecureSkipVerify=true`），但禁止回落明文；语义上等价于“加密但不验证”。
  - `SSL && !SkipVerify`：使用系统根或用户 CA 做 `verify-full`；IP 直连证书不匹配时提供 `verify-ca` 选项，并在 UI 说明差异。
  - `RootCert` 非空：加入 `RootCAs`，不要忽略。
- 移除 `prefer` 在“发送凭据”的路径；如确需允许明文，单独做显式开关并在界面红色提示。
- 加测试：自签证书 + 默认校验必须失败；导入 CA 后必须成功；`SkipVerify` 只跳过链校验但仍走 TLS。

**风险/回滚**

- 修复后，过去“因为不校验才连上”的自签部署会开始报错。这是安全语义修正，不是回归；需要发布说明和“导入 CA / 显式跳过校验”的迁移指引。可在首个版本保留 `SkipVerify` 开关作为逃生门。

---

### S2（P1）Compose 项目名路径穿越

**证据**

- `internal/service/container/compose_extra.go:35-58`：
  - 先按容器 label 精确匹配 `project`；
  - 找不到时执行 `composeCustomFile(composeCustomDir(project))`；
  - `composeCustomDir` 在 `compose_create.go:42-45` 直接 `filepath.Join(composeCustomRoot(), name)`，没有 `..`、分隔符、绝对路径校验。
- 同一路径被以下接口复用：
  - `SaveComposeFile` / `SaveComposeFileTask`（`compose_extra.go:63-97`）
  - `ComposeEnv` 读取/保存 `.env`（`compose_extra.go:115-141`）
  - `ComposeDirHost` 目录浏览（`compose_dir_locate.go:13-18`）
  - `ComposeAccessPorts` 探测端口（`compose_ports.go:48-62`）
- 新建接口 `ComposeCreate` 有 `composeNamePattern` 校验，但上述查询/保存接口没有。

**影响**

- 已登录用户可传 `project=../../..`，让 `composeConfigPath` 落到面板工作目录之外；只要目标目录存在 `docker-compose.yml` / `compose.yaml` 等四个文件名之一，就能：
  - 读取该 compose 与同目录 `.env`；
  - 覆盖该 compose（YAML 合法性通过即可）；
  - 覆盖/新建该目录 `.env`；
  - 把目录浏览抽屉跳到该目录。
- 面板通常以 root 运行，影响从“面板管理员”扩大到“root 可写文件”。由于面板管理员本身已能安装容器，严重度不打到 P0，但这是明确的越界写入口，必须修。

**建议**

- 在 `composeConfigPath` 的 fallback 前加白名单校验：项目名必须匹配已有的 `composeNamePattern`；不匹配且没有 label 精确命中时，返回“未找到”，不要拼路径。
- 外部 Compose 项目（大小写/点号可能不符合面板命名）只允许通过 label 精确命中，不允许走磁盘 fallback。
- 所有 handler 统一做一次 `validateComposeProjectRef`，拒绝 `..`、`/`、`\`、绝对路径、URL 编码后的分隔符；不要只依赖前端。
- 加测试：`../x`、`..%2Fx`、`/tmp/x`、`foo/../../bar` 均返回 not found / bad request；正常 `foo` 与 label 项目仍可用。

---

### S3（P2）登录验证码可被省略，形同虚设

**证据**

- `internal/handler/auth/auth_login.go:69-76`：只有 `req.CaptchaID != ""` 才校验；为空直接跳过。
- 前端验证码接口失败时也确实不提交该字段，这是被注释承认的“既有行为”。

**影响**

- 任意脚本只要不传 `captchaId` 就能绕过验证码，自动化撞库只剩“按 IP 失败 3 次锁定”一层。
- 对 IPv6 / 代理池 / 分布式来源，IP 锁定可被稀释；验证码本应承担的自动化阻断失效。

**建议**

- 验证码服务可用时强制要求 `captchaId + code`；缺失直接返回参数错误，不要静默放行。
- 验证码服务自身不可用时，返回明确的 503 “验证码暂不可用，请稍后重试”，而不是降级为“无需验证码”。
- 验证码绑定 IP + User-Agent 摘要，减少被搬运；登录失败计数同时按账号维度做温和限速（例如账号维度指数退避），避免只靠 IP。
- 前端删除“验证码失败就不传”的兜底，改为展示可重试错误。

**风险**

- 若线上验证码服务偶发不可用，严格模式会短暂阻断登录；用 503 + 明确提示换可用性，比静默绕过更安全。

---

### S4（P2）登录失败 IP 表无回收，存在内存增长面

**证据**

- `internal/service/loginlock/login_lock.go:80-110`：`entries map[string]*LoginLockState` 为进程内单例。
- `Failure` 在 `201-205` 对每个新 IP 创建 entry；`State` 的 `evictExpiredLocked` 只清计数/锁定时间，不删除 map 项（`167-181`）。
- `LockedList` 只在被调用时删除“未锁定”的项（`login_lock_registry.go:47-56`）；普通登录流程不会周期调用它。

**影响**

- 攻击者从大量 IPv6 地址各失败一次，即可让 map 持续增长；每个 entry 虽小，但无上限，长期运行的面板存在内存 DoS 面。
- 这也让“登录失败锁定”状态查询随 IP 数量变慢（持锁遍历）。

**建议**

- 在 `Failure` / `State` 中，当 `Failures == 0` 且 `LockedUntil` 为零时直接 `delete`；或加固定周期的 sweeper。
- 给 map 设上限（如 10,000）并按 LRU/TTL 淘汰；超过上限时优先淘汰最久未失败项。
- 加单测：10 万个不同 IP 各失败一次后，map 大小不超过上限；过期后条目被删除。

---

### S5（P2）MySQL TLS 全局注册名固定，多个数据库可能串用 CA

**证据**

- `internal/service/database/client.go:82-90`：每个 MySQL TLS 连接都 `mysql.RegisterTLSConfig("gopanel-db", tlsCfg)`，然后 DSN 引用同名配置。
- `go-sql-driver/mysql` 的 registry 是进程级全局 map；后注册会覆盖前一个同名配置。

**影响**

- 面板同时管理多个 MySQL/MariaDB 实例，且各自使用不同 CA/客户端证书时，并发 `OpenSQL` 可能拿到另一个实例最后注册的 TLS 配置，造成证书校验失败或把客户端证书发给错误服务端。
- 连接是懒建立的，注册与真正拨号之间存在窗口，问题不易稳定复现，但属于真实共享状态缺陷。

**建议**

- 用配置指纹（CA/客户端证书/主机/跳过校验的 hash）生成唯一 `tlsConfigKey`；每次注册后把 key 写进 DSN。
- 或者用 `mysql.NewConfig` + `mysql.NewConnector` 直接持有 `TLSConfig`，避免全局 registry（需确认驱动版本支持）。
- 给“多实例并发 OpenSQL”加单测/集成测试，验证各自使用自己的 CA。

---

### S6（P2）访问日志记录原始 query，WebSocket 票据会落盘

**证据**

- `internal/middleware/ginzap.go:39-54`：`query := c.Request.URL.RawQuery`，非空即原样写入 `query` 字段。
- 前端 `hostMetricsStreamUrl` / `panelRuntimeStreamUrl` 把一次性 `ticket` 放在 `?ticket=`（`frontend/management/src/api/system.ts:61-71`）。

**影响**

- 票据虽为一次性、约 60 秒有效，但日志聚合/转发链路中的读取者可在有效窗口内抢用；至少会把访问路径、配置文件名等敏感元数据长期留存。
- 若日志被外送或按低权限展示，属于不必要的凭据暴露面。

**建议**

- 访问日志对 query 做参数级脱敏：`ticket`、`token`、`key`、`password`、`secret`、`code` 等值替换为 `***`，其余保留。
- 更彻底的做法是 WebSocket 票据改走 `Sec-WebSocket-Protocol` 或首帧消息，不放 URL；但这会牵动代理兼容，优先级低于脱敏。
- 加测试：访问带 `?ticket=abc` 的路径后，日志字段不包含 `abc`。

---

### S7（P3）安全入口 Cookie 缺少 Secure / SameSite

**证据**

- `internal/handler/auth/auth_cookie.go:15-20`：`c.SetCookie(..., false, true)`，`secure=false`，未设置 SameSite。

**影响**

- 安全入口路径本身是“隐藏入口”凭据；在 HTTP 或混合内容场景可被同网段嗅探；SameSite 缺省虽多为 Lax，但不应依赖浏览器默认。
- 与 `server.cookie_secure` 的会话 Cookie 策略不一致。

**建议**

- 根据 `server.tls_enable` / `X-Forwarded-Proto` 设置 `Secure`；至少提供配置联动，而不是硬编码 false。
- 显式 `SameSite=Lax`；安全入口 Cookie 不需要跨站发送。
- 若反向代理终止 TLS，确保可信代理配置正确，避免误判。

---

### S8（P3）备份恢复按归档头恢复 0777 权限

**证据**

- `internal/service/backup/archive.go:162-167`：`os.FileMode(hdr.Mode & 0o777)`。
- 路径穿越已有 `pathguard.NoSymlinkEscape`，硬链接跳过，这部分防护是有效的。

**影响**

- 恶意或错误制作的备份可恢复出 world-writable 的配置/密钥文件，给同机低权限用户篡改机会。
- `& 0o777` 去掉了 setuid/setgid/sticky，因此不是直接提权，但仍是不必要的权限放大。

**建议**

- 恢复时把权限夹到安全范围：普通文件 `0600` 或 `0644` 上限，目录 `0750`；如需保留执行位，仅允许 `0755`，并去掉 group/other 写位。
- 在恢复报告中列出被夹紧的权限，便于排查。

---

### S9 已核查、不建议误改的点

- **CORS 通配符 + credentials**：`normalizeCORS` 在 `allowAny` 时把 `AllowCredentials` 置 false，不存在 `Access-Control-Allow-Origin: *` 与 credentials 同时生效的问题。
- **备份路径穿越**：`extractEntry` 前有 `pathguard.NoSymlinkEscape`，符号链接后续条目也会被校验；S8 只是权限过宽，不是 Zip Slip。
- **宿主机终端**：`exec.Command(shell)` 的 `shell` 来自进程环境 `SHELL` 或固定候选 `/bin/bash`、`/bin/sh`，不是请求参数，也没有 `sh -c` 拼接，未发现命令注入。
- **Compose 端口 TLS 探测**：`InsecureSkipVerify` 带 `#nosec G402`，host 固定 `127.0.0.1`，只做握手/HEAD，不发送业务数据；不是远程 SSRF。
- **上游探活 TLS**：`internal/service/upstream/health.go` 的跳过校验带 `#nosec G402`，注释说明探活不是安全边界；保留合理。
- **HostNode 令牌泄露**：旧报告所述问题已修复；`Service.List/Get` 返回 `View`，只含 `has_api_key`，`Access` 只在网关内部使用。`docs/design-spec-violations.md` 该条已过时。
- **密码哈希**：`CheckPassword` 只接受 bcrypt，历史 SHA256 一律 false，是明确硬切；有 `gopanel -rp` 重置路径，见 H4。

---

## 5. 交互与前端逻辑

### U1（P1）安装抽屉：详情请求竞态，可能按旧应用安装

**证据**

- `frontend/management/src/hooks/useInstallLoad.ts:56-92`：`useEffect` 直接 `getStoreAppDetail(app.id).then(...)`，没有取消标记、请求序号或 AbortController。
- `useInstallDrawer` 以 `[open, app]` 触发；`app` 变化后旧请求仍可能晚到。
- 旧响应会覆盖 `detail`、`installType`、`channel`、`version`、表单默认值、挂载/端口/数据库默认值。

**影响**

- 用户快速关闭 A 应用并打开 B 应用，或商店列表刷新导致 `app` 对象变化时，B 的抽屉可能短暂显示 A 的详情；若用户此时继续操作，可能按 A 的镜像/端口/挂载生成安装计划。
- 这类“错装应用”比普通展示错乱严重，属于 P1 正确性问题。

**建议**

- 在 effect 内维护 `requestSeq`（或 `AbortController`）：响应回来时若 `seq !== currentSeq` 直接丢弃；`app` 变化时先清空 detail 并取消在途请求。
- 提交/预览按钮在 `detail` 与当前 `app.id` 不匹配时禁用。
- 加前端测试：两个 deferred promise 乱序 resolve，断言最终 detail 属于后打开的应用。

---

### U2（P1）安装预览：签名在成功前落定，失败重试会用旧计划

**证据**

- `frontend/management/src/hooks/useInstallSubmit.ts:122-158`：
  - `lastPlanSignature.current = signature` 在 `await refreshCompose(...)` 之前；
  - `refreshCompose` 抛错时只弹错误，签名不回滚；
  - 下一次同参数点击命中 `generated && signature === lastPlanSignature.current`，直接 `setStep(STEP_COMPOSE)`。

**影响**

- 假设之前已成功生成过一版 compose；用户改了参数后预览失败，再次点击同参数预览时，`generated` 仍是旧版，但签名已相等，于是跳过刷新，直接进入第二步。用户看到的/提交的是旧参数对应的编排。
- 这是“网络失败后重试”就能触发的真实路径，不是极端竞态。

**建议**

- 只在 `refreshCompose` 成功后写 `lastPlanSignature.current`；失败时清空签名（或回滚到上一次成功签名）。
- 给 `refreshCompose` 加请求序号，防止连续点击/参数快速变化时旧响应覆盖新计划。
- 第二步提交前再次比对当前表单签名与 `generated` 的签名，不一致则强制回预览。
- 加测试：第一次成功、第二次失败、第三次同参数重试必须重新请求，不能复用旧 `generated`。

---

### U3（P2）任务日志抽屉：重叠轮询、强制滚底、初始请求竞态

**证据**

- `frontend/management/src/views/Tasks/TaskLogDrawer.tsx:46-56`：打开时并发拉详情与日志，无取消；快速切换任务时旧响应可覆盖新任务。
- `60-76`：`setInterval(async () => { await Promise.all(...) }, 3000)`，没有 in-flight 保护；慢网下上一轮未完成会继续发下一轮，响应可能乱序，日志会“回退”。
- `78-83`：每次 `logText` 变化都把 `scrollTop = scrollHeight`，用户向上翻看历史会被强行拉回底部。

**建议**

- 用递归 `setTimeout` + `inFlight` 标志（或 AbortController），上一轮结束后再排下一轮；给任务 ID 加请求序号，旧响应丢弃。
- 自动滚动只在“用户原本就在底部附近（如距底 < 40px）”时执行；提供“跟随最新”开关，用户上滚即暂停跟随。
- 页面 `visibilitychange` 隐藏时暂停轮询，恢复时补一次。
- 与 P1 的增量日志接口一起改，避免每 3 秒重复传输 2MB。

---

### U4（P3）本地指标 WS 失败时没有 REST 兜底

**证据**

- `useHostMetricsStream.ts:231-254`：只有 `status === "error" && isRemote` 才进入 REST 降级；本机节点失败后保持 `error`。
- `HostDataContext` 只用 `getHostOverview` 加载环境信息，不持续拉指标。

**影响**

- 本机仪表盘在 WS 连续失败 3 次后停在错误态/旧数据；远程节点反而有降级数据，行为不一致。
- 用户会以为面板指标坏了，而实际只是 WS 被代理断开。

**建议**

- 本机也允许同样的 REST 降级（带会话 Cookie），或至少显示“实时连接失败，数据可能过期”并提供手动重连。
- 统一两个 hook 的降级策略，减少“远程/本地两套口径”。

---

### U5（P2）Compose 页面没有引擎维度，多引擎下只显示默认引擎

**证据**

- `internal/service/container/compose.go:38-51`：`ListComposeProjects` 用 `s.Client()`（默认引擎）列出容器，再按 label 聚合。
- `compose_extra.go` 的 `composeConfigPath`、`ComposeAction`、`ComposeLogs` 同样走默认引擎。
- 容器页有 `EngineScopeTip`，编排页没有对应提示或选择器。

**影响**

- 多引擎纳管时，非默认引擎上的 Compose 项目不会出现在列表；用户从容器页看到该项目（容器列表是聚合的），切到编排页却找不到，或操作报“未找到”。
- 这不是单纯的 UI 缺失，而是列表/操作口径分叉。

**建议**

- 短期：在编排页加与容器页一致的 `EngineScopeTip`，明确“编排项目当前只读取默认引擎”；没有默认引擎时禁用并提示去设置。
- 中期：聚合所有引擎的 Compose 项目，列表增加 `engine` / `endpoint` 字段，按 `(endpoint, project)` 唯一键操作；项目名跨引擎可能重名。
- 加测试：两个 fake engine 各有一个同名/不同名项目，列表与操作路由正确。

---

## 6. 逻辑与正确性

### L1（P2）商店版本号 `ReplaceAll` 过宽，可能改写 URL 的非版本部分

**证据**

- `internal/service/store/store_binary_version_resolve.go:31-37`：
  - `specBase := strings.TrimPrefix(specVersion, "v")`
  - `value = strings.ReplaceAll(value, specBase, base)`
  - 只检查 `base` 是否版本形，没有检查 `specBase` 的形态/边界。

**影响**

- 若应用清单版本是短值（如 `1`、`1.0`），`ReplaceAll` 会替换 URL 中所有出现处：主机名、用户名、仓库路径、查询参数都可能被改坏。
- 即使版本是 `0.1.7`，也可能误伤路径中恰好包含该子串的非版本段。该函数直接影响二进制应用下载地址，错误会表现为 404 或下载到错误文件。

**建议**

- 只对版本形路径段替换：用正则边界（前后不是字母/数字/点）或 `net/url` 解析后按 `/` 分段匹配；`specBase` 必须匹配 `^\d+(\.\d+)*`。
- 保留 `${VERSION}` / `${STORE_APP_VERSION}` 占位符路径的替换，这条是显式契约，不会误伤。
- 加测试：`specVersion=1`、URL 含 `host1.example`/`repo1` 时不得改写；正常 `0.1.7` 下载路径仍能替换。

---

### L2（P2）端口占用检查：netns 与 N+1 查询

**证据**

- `internal/service/store/store_port_guard.go:32-48`：在面板进程内 bind `0.0.0.0:<port>` 判断占用。
- `52-66`：每个冲突端口都调用一次 `containersvc.Svc.ListContainers("", true, "")`，遍历全部容器端口。
- 若面板以容器方式部署（bridge 网络），它看到的 netns 不是宿主机；宿主机端口可能完全检测不到。

**影响**

- 容器化面板会误判“端口可用”，安装阶段才失败，用户已经拉完镜像/写入半成品。
- 多个冲突端口时重复全量列容器，安装预览变慢；容器多时是 O(端口数 × 容器数) 的 Docker API 调用。
- bind 后立即 close 存在 TOCTOU 窗口，最终仍要依赖 compose 启动错误兜底。

**建议**

- 端口检查优先用 Docker 的端口绑定/宿主网络信息，或通过宿主侧 `ss`/`netstat` 读取；面板在容器内时显式提示“无法检测宿主机端口”。
- 在一次检查中只列一次容器，建立 `port -> owner` 索引；冲突端口多时避免 N 次全量列表。
- 把 TOCTOU 视为已知限制，安装任务启动失败时给出“端口被占用”的可操作错误，而不是只回显 Docker 原始错误。

---

### L3（P2）已安装列表冷缓存同步拉 tag，首屏可能被网络阻塞

**证据**

- `internal/service/store/store_upgrade_target.go:33-48`：无快照或快照无 tag 时，同步调用 `storeVersionTagFetcher`；失败才回退。
- `store_repo_tags.go:31-32`：单次 tag 拉取超时 20 秒。
- `store_installed_service.go:30-47` 在列表请求内逐个已安装应用补版本信息；`fillInstalledTargetMeta` 虽有 4 并发上限，但整体仍等待完成。

**影响**

- 首次升级到带“快照”功能的版本、或每日同步失败时，打开已安装列表可能等待多个 20 秒请求；用户看到的是“列表转圈”，而不是旧数据先出。
- 商店页是高频入口，列表请求应保持只读快路径。

**建议**

- 列表路径永不发起同步远程请求：无快照直接返回清单版本/空升级标记，并触发后台刷新；只有用户点“检查更新”才同步等待。
- 给 `storeVersionTagFetcher` 的调用加单飞（singleflight），避免同一应用并发重复拉取。
- 加测试：fetcher 阻塞 20 秒时，ListInstalled 必须在毫秒级返回旧数据。

---

### L4（P3）TaskProgress `finishedRef` 不随 `taskId` 重置

**证据**

- `frontend/management/src/components/TaskProgress.tsx:92`：`finishedRef` 是组件级 ref。
- `99-142` 的 effect 依赖 `[taskId, pollKey]`，但进入 effect 时没有重置 `finishedRef.current = false`；`fire` 在 `102-112` 直接因 ref 为 true 而返回。

**影响**

- 若同一个 `TaskProgress` 实例被复用，`taskId` 从任务 A 切到任务 B，B 的 `onSuccess/onFail` 永远不会触发；安装/备份等流程可能卡在“执行中”。
- 当前多数调用方会重新挂载组件，所以是潜在问题，不是稳定复现。

**建议**

- 在 effect 起始处重置 `finishedRef.current = false`；或把已完成状态改为 `completedTaskId`，只有同一 taskId 才去重。
- 加一个组件测试：同一实例切换 taskId，第二个任务结束仍触发回调。

---

### L5（P3）PostgreSQL DSN 未转义 / IPv6 地址拼接

**证据**

- `internal/service/database/client.go:111-112` 用 `fmt.Sprintf("password=%s ...", i.Password)`，未对空格、单引号、反斜杠做 libpq 关键字值转义。
- MySQL 的 `cfg.Addr = fmt.Sprintf("%s:%d", i.Address, port)` 未对 IPv6 加方括号。

**影响**

- 密码包含空格/引号时 PostgreSQL 连接串解析失败；IPv6 字面量在 MySQL DSN 中会拼成非法地址。
- 属于功能兼容问题，不是注入（值仍由驱动解析），但会让用户看到“连接失败”而无法定位。

**建议**

- PostgreSQL 改用 `pgx.ParseConfig` / URL 形式并对值做转义；MySQL 用 `net.JoinHostPort`。
- 加表驱动测试：密码含空格/引号、IPv6 地址。

---

## 7. 性能 findings

### PF1（P1）任务日志：2MB 尾段 × 1 秒轮询 + 全量 `<pre>` 渲染

**证据**

- `internal/service/tasklog/tasklog.go:47-48`：单次读取上限 `2 << 20`（2MB）。
- `internal/service/tasklog/tasklog.go:167-170`：`limit <= 0` 时默认取文件末尾 2MB。
- `frontend/management/src/components/TaskProgress.tsx:33-36`：状态 2 秒、日志 1 秒轮询；`144-174` 每次都 `setLogs(resp.logs)`，并渲染整段 `<pre>`。
- `views/Tasks/TaskLogDrawer.tsx:60-76`：3 秒轮询同样拉全量尾段。

**影响**

- 安装/镜像拉取日志较大时，单个进度弹窗在最坏情况下约 2MB/s 的下载 + JSON 解析 + React 全量重渲染；开两个窗口翻倍。
- 日志越大，`scrollHeight` 计算与 `<pre>` 布局越慢，用户输入/滚动会明显卡顿。
- 这是“功能正确但体验不可用”的性能债，优先级高于普通列表优化。

**建议**

- 后端增加增量读接口：`GET /task/logs?id=&offset=&limit=`，返回 `{chunk, next_offset, eof}`；前端首次取尾部 64KB，之后按 offset 追加，单次上限 64KB。
- 保留现有“取尾部 2MB”行为作为兼容默认（不传 offset 时），避免旧前端一次性破坏。
- 前端日志区限制显示行数（如 5,000 行）并提供“加载更早”；使用虚拟滚动或按行分块渲染，不要每次重建整段文本。
- 轮询间隔按状态分级：运行中 2-3 秒、空闲/隐藏暂停；日志读取失败指数退避。
- 验收指标：1MB 日志下，轮询 payload 从 2MB 降到 ≤64KB；打开抽屉首帧 <200ms；连续 5 分钟无持续内存增长。

---

### PF2（P2）容器统计：按 ID 无上限起 goroutine，Docker stats 流可被放大

**证据**

- `internal/handler/container/extra.go:36-42`：`ids` 来自 query，只检查非空，没有数量上限。
- `internal/service/container/stats.go:40-61`：`for i, id := range ids` 每个 ID 一个 goroutine；每个 `ContainerStats` 带 `IncludePreviousSample`（守护进程采两针，约 1 秒）。
- 没有信号量/缓存。

**影响**

- 一个已登录请求可传数千个 ID，瞬间建立数千个 Docker stats 流与 goroutine；Docker daemon 和面板都可能被拖慢。
- 即使正常页面，容器多时也会瞬时打满 Docker API 并发。

**建议**

- handler 限制 `len(ids) <= 100`（或 200），超出返回 400；前端分批请求。
- 服务端用固定 worker pool（如 8/16）限制并发，而不是一容器一 goroutine。
- 加 2 秒短缓存（按容器 ID），同一页面重复刷新不重复采样；缓存需按 endpoint 分区。
- 加测试：1000 个 ID 被拒绝/只处理上限；并发峰值不超过配置。

---

### PF3（P2）启动迁移：56 张表全量 AutoMigrate + 7 张死表

**证据**

- `internal/store/migrate.go:58-129`：`migrateModels` 返回 56 个模型，启动时逐表 `AutoMigrate`（`AutoMigrate` 调用点共 7 处，主路径在此）。
- `migrate.go:115-128` 仍包含：
  - `gopanel_user_role`、`gopanel_user_role_permission`、`gopanel_user_oauth`
  - `gopanel_config`
  - `gopanel_task`、`gopanel_task_group`、`gopanel_task_log`
- 这些模型除 `migrate.go` 与 `model/nging/table_name_test.go` 外，未发现业务读写引用（见 H2）。
- 设计文档 `docs/remove-webcore-refactor-plan.md:95,134` 曾规划 `golang-migrate`，当前代码没有该依赖。

**影响**

- 每次启动对 56 张表做 schema 探测/DDL 检查；SQLite 下逐表 PRAGMA/ALTER 更明显，MySQL 下是几十次元数据查询。未实测耗时，但表数会随业务继续增长。
- 多实例/滚动启动时，多个进程同时 AutoMigrate 存在 DDL 竞争风险；GORM AutoMigrate 不是为并发迁移设计的。
- 死表永远被“维护”，无法安全退场；新装用户也会创建 7 张永远不用的表。

**建议**

- 第一步（低风险）：从 `migrateModels` 移除 7 个死模型，**不 drop 旧表**；新装不再创建，老库保留。更新 `table_name_test` 与迁移清单测试。
- 第二步：引入版本化迁移（`golang-migrate` 或自管 `schema_migrations` 表），启动只跑未应用版本；把“删旧表/归档旧数据”做成显式迁移，默认不自动 drop。
- 第三步：提供 `gopanel db prune-legacy --dry-run/--confirm` 或安装包升级脚本，先备份、统计行数，再按用户确认删除。
- 验收：冷启动迁移耗时记录前后对比；空库与旧库各跑一次；并发启动仅一个实例执行迁移。

---

### PF5（P3）操作日志每次写请求裸起 goroutine

**证据**

- `internal/service/operationlog/log_write.go:121-136`：`Record` 每次 `go func(){ Write(e) }()`，只受 `wg` 生命周期约束，没有队列/并发上限。

**影响**

- 高频写接口（批量操作、任务轮询中的写事件）会短时间创建大量 goroutine 与 DB 写入；数据库慢时堆积，停机 `wg.Wait` 也会被拖长。
- 目前只对已登录管理员开放，风险有限，但和“审计日志不能丢”的目标相冲突：无界并发可能把 DB 打慢。

**建议**

- 改成固定 worker + 有界 channel（如 1024）；队列满时按策略丢弃低价值日志并计数告警，或同步降级写一条“日志丢弃”审计。
- 保留 `Close` 时 drain 队列的语义；测试覆盖队列满、停机、DB 错误。

---

### PF6（P3）每个容器操作新建 Docker client，未复用连接

**证据**

- `internal/service/container/client.go` 的 `Client()`/`newClientAt` 每次调用创建 `client.NewClientWithOpts`；业务层普遍 `defer cli.Close()`。
- 单次请求内多次操作会重复创建 transport；Unix socket 虽便宜，但多引擎/远程 TLS 下握手成本明显。

**影响**

- 列表、详情、统计等高频路径反复建连；多引擎远程端点更明显。
- 不是当前最短板，但属于可观测的连接层浪费。

**建议**

- 按 `endpoint + TLS 配置指纹` 缓存可并发的 `*client.Client`，在引擎切换/端点变更时关闭失效项；业务层不再 `Close` 共享 client。
- 先做基准：单次容器列表/统计的建连耗时占比；若 <5% 则不必改，避免引入生命周期复杂度。

---

## 8. 历史兼容实现盘点与清理方案

### 8.1 分类原则

- **契约型兼容**：数据库表名/列名、外部 API 形态、安装入口、环境变量名。删除会破坏存量数据或部署脚本，不能按“旧代码”处理。
- **产品型兼容**：历史日志保留、旧数据查询、滚动 tag。属于产品语义，不是技术债。
- **硬切型兼容**：密码哈希、密文格式。已经明确不兼容，正确动作是补升级路径与文档，不是恢复旧分支。
- **死代码型兼容**：无调用方、无数据依赖的模型/表/半成品。可以清理，但要先确认没有外部脚本直接读表。
- **误导型命名**：文件名/注释带 `legacy` 但实际仍是现网通道（DNSPod 经典 API）。应改名，不是删除。

### 8.2 逐项判定

| 项 | 现状/证据 | 判定 | 处置 |
|---|---|---|---|
| `nging_*` 表名 | `model/nging/*.go` 的 `TableName`；`table_name_test.go` 逐个钉住 | **数据库契约，保留** | 不改表名；可在文档中说明“nging 是历史前缀，不是待删代码” |
| `gopanel_config` | 仅 `migrate.go:123` 引用，无业务读写 | **死表** | 从新装迁移移除；旧库保留/后续显式 prune |
| `gopanel_task` / `gopanel_task_group` / `gopanel_task_log` | 仅 `migrate.go:126-128` 引用；新任务用 `taskdata.Task` + 文件日志 | **死表** | 同上；旧任务历史如要保留，先导出/归档再删 |
| `gopanel_user_role` / `gopanel_user_role_permission` / `gopanel_user_oauth` | 仅迁移与未接线 RBAC 引用 | **条件死表** | 若确认长期单管理员：删模型/迁移/casbin；若要做多用户：先接线 RBAC 再保留 |
| `internal/auth/rbac.go` | 文件头明确“尚未接入路由中间件”；全仓无 Enforcer 调用；`Info` 固定返回 `roles:["all"]` | **半成品/假安全** | 产品决策：单管理员则删除；多用户则实现 Authz 中间件 + 路由权限表 + 测试 |
| `GOPANEL_SERVER_PORT` / `GOPANEL_SYS_ENV` | `config/env.go:16-23`；`bindings.go:31-32` 别名优先 | **部署契约，保留** | 至少保留到下一个 major；启动日志可提示“别名已弃用，推荐 GOPANEL_SERVER_PORT/GOPANEL_SYS_ENV” |
| `GOPANEL_DB_DATABASE` / `GOPANEL_DB_DATABASE` | `env.go:36-39`；`bindings.go:47-48` 按 DB 类型决定优先级 | **部署契约，保留** | 同上；补接线契约测试，避免优先级回退 |
| UTF-8 BOM 兼容 | `config/load.go:80-81` | **低成本兼容，保留** | 不清理；Windows 编辑器/脚本仍可能写入 |
| 历史 SHA256 密码 | `auth/password.go:23-30` 非 bcrypt 一律 false；有 `gopanel -rp` | **硬切，保留** | 不恢复旧哈希；升级 runbook 写明“老账号需重置一次”，并保留 CLI 测试 |
| `enc:v2` 密文 / 无明文兜底 | `secret/codec.go:8`；`docs/bastion-optimization-plan.md:166` | **硬切，保留** | 不恢复 v1/明文；升级说明要求重新保存凭据；如线上有存量，提供一次性重加密工具而不是运行期兼容 |
| 安装向导 `/api/setup` | `handler/setup/setup.go:7-10` 记录历史裸 `/setup` 导致 404；当前统一 `/api/setup` | **已修正的破坏性变更** | 不恢复裸 `/setup`；在升级说明注明旧脚本需改路径。若确需兼容，只能加“经过入口守卫”的 308，不能绕过 `/api` |
| `Progress` 恒完成态 | `setup.go:151-160` | **前端轮询契约，保留** | 不改；如未来异步安装，保持字段形态并扩展状态 |
| DNSPod 经典通道 | `provider_dnspod_legacy.go:1-6` 明确 `dnsapi.cn` 登录令牌，非“旧版 API” | **现网通道，保留但改名** | 文件/符号改为 `classic`/`token`；不要按 `legacy` 关键词删除 |
| `ip -j rule` 单层/分组 JSON | `service/route/collect.go` 双形态解析 | **外部命令兼容，保留** | 加 fixture 测试；不要假设单一 iproute2 版本 |
| networkd-dispatcher 配置目录 | `route/persist.go` 兼容目录 | **系统兼容，保留** | 保留并提供“未安装时降级”提示 |
| Docker 最低版本门槛 | `daemon_config_version.go` / `docker_version.go` | **运行时兼容，保留** | 定期随 Docker release 更新版本表；未知版本走“功能可用但提示”的策略 |
| 前端旧 `engine` 缺省 Docker | `ContainersColumns.tsx` 对缺失 engine 回退 Docker | **可退场的旧数据兜底** | 后端列表已始终写 `Engine`（`multi_endpoint.go:161`）；观察一个版本无旧缓存后删除回退，改为显式“未知引擎” |
| `legacyCopy` | `utils/clipboard.ts` 浏览器降级 | **兼容，保留** | 非安全路径；HTTP/旧浏览器仍需要 |
| WS→REST 兜底 | `useHostMetricsStream` / `usePanelRuntimeStream` | **兼容，保留但统一** | 保留；修 U4 的本机缺口，避免两套口径 |
| 商店版本 tag 规则 | `${VERSION}` / `${STORE_APP_VERSION}`、release download tag、v 前缀 | **产品契约，保留** | 保留占位符与 tag 原文；修 L1 的 `ReplaceAll` 边界；补多形态 URL 测试 |
| 文档 `design-spec-violations` | 仍写 HostNode `Token` 随响应输出；当前代码已 `View` 脱敏 | **过时文档** | 标记该条已修复；新增审计结论，避免后续重复改 |
| 文档 `remove-webcore-refactor-plan` | 规划 `golang-migrate`，当前只有 AutoMigrate | **设计口径未落地** | 要么按文档推进版本化迁移，要么更新文档标注“暂用 AutoMigrate”；不要让文档与实现长期分叉 |

### 8.3 死表清理的安全做法

1. **先停止新装创建，不删旧数据**：从 `migrateModels` 移除 7 个死模型；旧库表保留。风险最低，立刻减少 7 张表的启动探测。
2. **做一次数据盘点**：只读统计七张表的行数、最后更新时间；确认没有外部脚本/旧版本面板仍读写。
3. **提供显式 prune**：`--dry-run` 输出表名/行数/备份路径；`--confirm` 前先 `VACUUM INTO` 或数据库备份。默认不自动执行。
4. **保留一个版本的只读兼容**：如果旧版本面板可能回滚，先不要 drop；等回滚窗口过去再删。
5. **更新测试**：`table_name_test.go` 只保留仍存在的契约表；新增“迁移清单不包含死表”的断言。

### 8.4 RBAC 决策建议

- **若产品定位仍是单管理员信任域**：删除 `internal/auth/rbac.go`、casbin 依赖、三个角色模型/表、路由注释中的“含 RBAC”表述；`Info` 的 `roles:["all"]` 保留或改为显式 `single_admin`。这能消除“看起来有权限系统、实际没有”的假安全。
- **若下一个版本要做多用户**：先实现 `Authz` 中间件与路由权限映射，给所有 `/api` 路由标注资源/动作，补越权测试；在完成前不要开放多账号创建入口。现有 `role_ids` 字段可保留作为迁移基础。
- 不论选哪条，**不要保留半成品**：当前状态既没有安全收益，又让审计/维护者误判。

---

## 9. 建议的清理与修复批次

### 批次 0：文档与测试基线（无行为变更，S）

- 更新 `docs/design-spec-violations.md`：标记 HostNode token 已修复；删除/归档过时条目。
- 更新 `docs/remove-webcore-refactor-plan.md`：写明当前迁移实现与后续版本化迁移计划，避免“文档说 golang-migrate、代码是 AutoMigrate”。
- 为 S1/S2/U1/U2 先写失败测试（安全路径穿越、TLS 自签、安装请求乱序、预览失败重试）。
- 产出：审计条目到测试用例的映射表。

### 批次 1：安全快修（M）

- S1 PostgreSQL TLS：改用 `pgx.ParseConfig`，补 CA/verify 语义与测试。
- S2 Compose 项目名校验：fallback 前白名单；所有 compose handler 统一 validator。
- S3 验证码强制：可用时必需；不可用时 503，不静默放行。
- S4 登录锁表回收：删除零失败项 + 上限/TTL。
- S6 日志 query 脱敏；S7 安全入口 Cookie Secure/SameSite。
- 验收：安全测试全绿；旧自签部署有明确迁移提示。

### 批次 2：安装交互正确性（M）

- U1 详情请求序号/AbortController；提交前校验 `detail.app.id`。
- U2 计划签名只在成功后落定；提交前二次签名比对；`refreshCompose` 加请求序号。
- U3 任务抽屉：递归轮询、in-flight 保护、滚动跟随开关、初始请求取消。
- 验收：前端组件测试覆盖乱序/失败重试；手工快速切换应用 20 次无错装。

### 批次 3：任务日志与批量性能（M/L）

- PF1 增量日志 API + 前端追加渲染 + 行数上限/虚拟滚动 + 可见性暂停。
- PF2 容器统计：ID 上限 + worker pool + 2s 缓存（按 endpoint）。
- PF5 操作日志有界队列。
- PF6 Docker client 复用先做基准，确认收益再实施。
- 验收：1MB 日志轮询 payload ≤64KB；1000 ID 请求被拒绝；goroutine 峰值可观测。

### 批次 4：历史兼容清理（M，需产品确认）

- H2 从新装迁移移除 7 张死表；旧库保留；提供 dry-run prune。
- H1 RBAC：删除或接线，二选一；同步移除/保留 casbin 依赖。
- H3 配置别名：保留，但加弃用提示和迁移文档；下一个 major 再评估删除。
- H4/H5 硬切：补升级 runbook，不恢复兼容。
- H6 DNSPod 文件改名 `classic`，保留实现。
- 验收：空库迁移表数从 56 降到 49；旧库升级不丢数据；回滚一个版本仍可读。

### 批次 5：结构升级（L）

- 版本化迁移框架；启动不再全量 AutoMigrate。
- Compose 多引擎聚合与 `(endpoint, project)` 路由。
- 商店列表彻底只读快路径 + 后台刷新。
- 统一 WebSocket/REST 降级策略。
- 验收：冷启动迁移耗时、Compose 多引擎用例、列表 p95。

---

## 10. 验证计划

### 10.1 后端单测 / 集成

```bash
# 建议按受影响包分批跑，避免一次性全量耗时
go test ./internal/service/database ./internal/service/container ./internal/service/store \
        ./internal/service/tasklog ./internal/service/loginlock ./internal/handler/auth \
        ./internal/handler/container ./internal/store
go vet ./...
```

重点用例：

- TLS：自签证书 + 默认校验必须失败；导入 CA 成功；`SkipVerify` 仍强制 TLS；`RootCert` 生效。
- Compose：`../`、`..%2F`、`/tmp`、`foo/../../bar` 全部拒绝；label 项目正常。
- 登录：省略 `captchaId` 返回 400；验证码服务不可用返回 503；10 万 IP 后锁表有上限。
- 商店：`specVersion=1` 不改写主机/仓库；预览失败后同参数重试重新请求。
- 任务日志：offset/limit 增量正确、尾部兼容、超限截断；1MB 日志 payload 上限。
- 容器统计：1000 ID 拒绝/上限；并发峰值受控。
- 迁移：空库仅创建 49 张表；旧库含 7 张死表仍可启动；迁移版本表只应用一次。

### 10.2 前端

```bash
cd frontend/management
npm run typecheck
npm run lint
npm run build
```

手工场景：

- 快速打开 A 应用→关闭→打开 B 应用，确认详情/端口/挂载全部属于 B。
- 预览失败（断网/后端 500）后重试同参数，确认重新生成而非直接进第二步。
- 任务日志向上滚动时不被拉回底部；切换任务不串日志；隐藏页面后不再高频请求。
- 多引擎：默认引擎/非默认引擎的 Compose 项目列表与操作口径一致，或有明确提示。

### 10.3 性能与安全验收指标

- 任务日志：1MB 日志下首帧 <200ms；轮询 payload ≤64KB；5 分钟内存无持续增长。
- 容器统计：1000 ID 请求 400；服务端并发 ≤16；Docker stats 流不出现数量级放大。
- 启动：记录 AutoMigrate 前后耗时；空库/旧库各 3 次取中位数。
- 安全：`?ticket=` 不出现在访问日志；安全入口 Cookie 在 HTTPS 下带 Secure；PostgreSQL 自签默认校验失败。

### 10.4 兼容矩阵

| 场景 | 预期 |
|---|---|
| 旧库（含 7 张死表）启动 | 正常启动，不删表；新装不创建死表 |
| 旧环境变量 `GOPANEL_SERVER_PORT` / `GOPANEL_SYS_ENV` / `GOPANEL_DB_DATABASE` | 仍生效；日志提示别名弃用 |
| 旧 SHA256 密码账号 | 不能登录；`gopanel -rp` 可重置；文档可查 |
| 旧 `enc:v1`/明文凭据 | 解密失败；提示重新保存；不静默使用 |
| 旧脚本访问 `/setup` | 404；升级说明给出 `/api/setup`；不绕过入口守卫 |
| 旧前端缓存缺 `engine` | 显示“未知引擎”或兼容 Docker；不误路由操作 |
| DNSPod 经典账号 | 仍可签发/清理 TXT；文件改名不影响行为 |

---

## 11. 待产品决策 / 本轮未做

1. **RBAC**：删除半成品还是正式接线？这决定 3 张角色表与 casbin 依赖的去留。
2. **死表数据**：`gopanel_task*` 是否保留旧任务历史？若要保留，先导出归档，不能直接 drop。
3. **PostgreSQL TLS 默认**：默认 `verify-full` 会让部分自签/IP 直连用户升级后失败；是否提供 `verify-ca` 选项、是否保留“显式跳过校验”逃生门，需要产品确认。
4. **验证码可用性**：强制验证码后，验证码服务故障会阻断登录；是否接受 503 短暂不可用，还是做本地备用挑战。
5. **Compose 多引擎**：是产品上只支持默认引擎（加提示），还是要全引擎聚合（改列表/操作键）？
6. **`/setup` 旧路径**：是否有外部脚本仍依赖；若无，保持破坏性变更并写升级说明。
7. 本轮未执行真实旧库升级、未跑 CNB 流水线、未做浏览器端手工回归；上述验收需在修复批次中补齐。

---

## 12. 附：证据索引

### 安全

- `internal/service/database/client.go:95-112`：PostgreSQL TLS DSN
- `internal/service/database/client.go:118-136`：MySQL TLS 构造
- `internal/service/database/client.go:87-90`：固定 `gopanel-db` 注册名
- `internal/service/container/compose_extra.go:35-58`：compose 路径 fallback
- `internal/service/container/compose_create.go:42-45`：`filepath.Join` 未校验
- `internal/service/container/compose_extra.go:63-97` / `115-141`：保存 compose / .env
- `internal/handler/auth/auth_login.go:69-76`：验证码可选
- `internal/service/loginlock/login_lock.go:167-205`：IP 状态 map
- `internal/service/loginlock/login_lock_registry.go:47-56`：仅锁定列表时删除
- `internal/middleware/ginzap.go:39-54`：原始 query 日志
- `internal/handler/auth/auth_cookie.go:15-20`：安全入口 Cookie
- `internal/service/backup/archive.go:162-167`：恢复权限
- `internal/service/container/compose_ports.go:214-227`：本地 TLS 探测（有 #nosec）
- `internal/service/upstream/health.go:122`：探活跳过校验（有 #nosec）
- `internal/service/ssh/hostterm.go:55-62,136-148`：shell 来源与启动

### 交互 / 逻辑

- `frontend/management/src/hooks/useInstallLoad.ts:56-92`：详情请求无取消
- `frontend/management/src/hooks/useInstallSubmit.ts:122-158`：签名提前落定
- `frontend/management/src/views/Tasks/TaskLogDrawer.tsx:46-83`：初始化、setInterval、强制滚底
- `frontend/management/src/components/TaskProgress.tsx:33-36,92,99-174`：1s 日志轮询、finishedRef、自动滚底
- `frontend/management/src/hooks/useHostMetricsStream.ts:231-254`：仅远程降级
- `internal/service/container/compose.go:38-51`：Compose 只用默认引擎
- `internal/service/store/store_binary_version_resolve.go:31-37`：版本 ReplaceAll
- `internal/service/store/store_port_guard.go:32-66`：端口 bind + 全量列容器
- `internal/service/store/store_upgrade_target.go:33-48`：冷缓存同步拉 tag
- `internal/service/store/store_repo_tags.go:31-32`：20s tag 超时

### 性能 / 迁移

- `internal/service/tasklog/tasklog.go:47-48,167-170`：2MB 尾读
- `internal/service/container/stats.go:40-61`：每 ID 一 goroutine
- `internal/handler/container/extra.go:36-42`：ID 无上限
- `internal/store/migrate.go:58-129`：56 表迁移
- `internal/service/operationlog/log_write.go:121-136`：异步裸 goroutine
- `internal/service/container/client.go`：每次新建 client（P5）

### 历史兼容

- `internal/config/env.go:16-39`、`internal/config/bindings.go:29-49`：环境变量别名
- `internal/config/load.go:80-81`：BOM
- `internal/auth/password.go:23-30`：历史哈希硬切
- `internal/secret/codec.go:8`：无旧密文兼容
- `internal/handler/setup/setup.go:7-10,151-160`：安装入口与进度契约
- `internal/service/ssl/acme/provider_dnspod_legacy.go:1-6`：DNSPod 经典通道
- `internal/model/nging/table_name_test.go`：表名契约
- `internal/auth/rbac.go:1-13`：RBAC 未接线
- `docs/design-spec-violations.md:80,305`：HostNode token 旧条目（已过时）
- `docs/remove-webcore-refactor-plan.md:95,134`：golang-migrate 规划未落地

---

## 13. 审计结论

GoPanel 当前代码库的“主路径”是完整的：多引擎容器纳管、商店安装、任务化执行、备份恢复、路由/证书等域都有明确的边界与测试意识；不少看似危险的点（CORS、备份解压、宿主机终端、探活 TLS）已经有合理防护或 `#nosec` 说明。

真正需要优先处理的不是“大面积重写”，而是几个**窄而深**的问题：

- 数据库 TLS 的安全语义必须修正，否则“启用 SSL”是假安全；
- Compose 项目名必须在服务端收口，不能把用户输入直接拼路径；
- 安装链路要把“请求竞态”和“计划签名”当成状态机问题修，而不是靠按钮 loading；
- 任务日志要从“每秒全量拉 2MB”改成增量流，否则安装体验会随日志增长迅速劣化；
- 历史兼容要分层：表名/环境变量/经典 API 是契约，死表/RBAC 半成品才是清理对象。

本报告只做审计与方案评估，未改代码、未提交。建议按第 9 节的批次推进，先做批次 0/1，再根据产品决策处理 RBAC 与死表。
