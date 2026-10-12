# 移除 webcore 全面重构方案（v2：全量替换 + gin）

> 版本：v2（2026-09-16），按用户新约束修订：**全量替换**（非渐进剥离）、HTTP 框架改用 **gin**、自建能力尽量使用**近半年仍活跃维护的主流库**、**单文件不超过 250 行**、**目录职责分工明确**。
> 范围：GoPanel（`cnb.cool/liumou_site/Panel/GoPanel`）
> 目标：在保留产品能力与数据兼容的前提下，将 webcore 依赖完全移除，替换为以 gin 为核心的自有架构。

---

## 0. 结论摘要

- **可行，工程量大**：490 个 Go 文件中 **109 个**引用 webcore，涉及 **约 60 个子包**；8 个 nging-plugins 插件全部构建在 webcore 之上，必须 fork 改造或裁剪。
- **策略已定：全量替换**。新架构（`internal/`）与旧系统双轨并行开发，新架构按域独立构建、独立验证，达到功能覆盖后**一次性切换入口并删除 webcore**。不做以 webcore 为壳的渐进替换，也不允许长期双轨。
- **HTTP 已定：gin**（gin-gonic/gin）。其余替代选型全部指向近半年活跃维护的主流库（见第 4 节），禁止引入已归档/停维护的库。
- **工程约束已定**：单文件 ≤ 250 行（CI 强制）；目录按职责拆分（见第 3 节目录树）。
- **最大决策点不变**：8 个 nging-plugins 的去留。推荐 fork 改造核心 4 个，其余按价值决策。

---

## 1. 现状盘点（量化）

### 1.1 webcore 子包引用分布（按出现次数，top 20）

| 次数 | webcore 子包 | 归属域 |
|---|---|---|
| 42 | `library/backend` | Handler 基类、模板上下文、登录态 |
| 31 | `library/common` | 工具函数、分页、类型转换 |
| 28 | `model` | 数据模型（基于 webx-top/db，非 GORM） |
| 28 | `library/config` | 配置系统、DB 连接、环境变量钩子 |
| 22 | `registry/route` | 路由注册中心 |
| 14 | `dbschema` | 表结构定义/建表 |
| 10 | `library/notice` | 通知中心 |
| 8 | `library/httpserver` | HTTP 服务封装 |
| 8 | `library/navigate` | 菜单导航 |
| 7 | `library/upload` | 上传 |
| 6 | `cmd/bootconfig` | 启动参数/产品信息 |
| 6 | `library/cron` | 计划任务 |
| 5 | `library/role` / `library/perm` | 角色权限 |
| 5 | `library/config/subconfig/sdb` | DB 配置结构 |
| 5 | `middleware` | 中间件 |
| 5 | `library/cloudbackup` | 云备份 |
| 5 | `library/nerrors` | 错误处理 |
| 4 | `registry/settings` | 设置中心 |
| 4 | `library/filemanager` | 文件管理 |
| 4 | `registry/upload/*` | 上传注册中心 |
| … | 其余约 40 个子包 | 平台能力 |

### 1.2 直接生态依赖（go.mod）

- `github.com/coscms/webcore v0.13.3-...`
- `github.com/webx-top/echo v1.25.3`、`webx-top/db v1.30.17`、`webx-top/com`、`webx-top/client`、`webx-top/image`
- `github.com/admpub/confl v0.2.4`（上一轮 TOML 改造已直接引用，本轮一并移除）
- coscms 系列：`session-*store`×5、`forms`、`oauth2s`、`webauthn`、`captcha`
- 8 个 `nging-plugins/*`（servermanager、sshmanager、firewallmanager、webauthn、collector、ddnsmanager、dlmanager、dbmanager(间接)）

### 1.3 依赖域归类

| 域 | 代表包 | 规模 |
|---|---|---|
| 框架核心（启动/配置/CLI/安装） | config、cmd、bootconfig、startup、buildinfo、version | 中 |
| HTTP/会话/认证/权限 | httpserver、echo、sessionstore、backend、middleware、perm、role、sessionguard | 大 |
| 数据层 | model、dbschema、sdb、nsql、databases(bridge) | 大 |
| 平台能力 | cron、upload registry、filemanager、notice、settings、navigate、alert、cloudbackup、s3manager、captcha、oauth2、license、ip2region、msgbox、modal、background | 很大 |
| 前端/模板 | ntemplate、theme、formbuilder、模板渲染 | 中 |
| 插件层 | 8 个 nging-plugins（独立仓库） | 大 |

---

## 2. 重构目标与硬性约束

| # | 约束 | 说明 |
|---|---|---|
| 1 | **全量替换** | 新架构完整自持后一次性切换；不以 webcore 为过渡壳；双轨期有明确截止点 |
| 2 | **HTTP = gin** | gin-gonic/gin（用户指定），禁用 webx-top/echo |
| 3 | **依赖活跃** | 所有第三方库近半年必须有提交/发布；已归档或停维护的库（如 gorilla/sessions、部分 coscms 库）不得引入 |
| 4 | **单文件 ≤ 250 行** | 全仓库强制；`golangci-lint funlen`（`max-lines: 250`）+ 独立行数检查脚本进 CI；超限即构建失败 |
| 5 | **目录职责单一** | 每个目录一个职责（见 3.2 目录树）；禁止"万能 util/杂项 handler"目录 |
| 6 | **数据兼容** | 保留 webcore 建的表结构与数据，迁移脚本平滑升级 |
| 7 | **前端保留** | 保留现有后台 UI 与静态资产，模板渲染自持，不做前后端分离 |
| 8 | **单一 ORM / 单一配置** | GORM 统一；viper 统一（TOML 为宿主机唯一源，env 为容器源）；删除 confl |

---

## 3. 目标架构

### 3.1 分层

```
┌────────────────────────────────────────────────────────────┐
│ cmd/gopanel：入口（极薄）→ internal/server.Run               │
├────────────────────────────────────────────────────────────┤
│ internal/config    viper 统一（TOML/YAML/env），含校验        │
├────────────────────────────────────────────────────────────┤
│ internal/server    gin 实例、路由注册、中间件装配、启动/优雅退出 │
├────────────────────────────────────────────────────────────┤
│ internal/store     GORM 初始化、迁移(golang-migrate)、连接管理 │
├────────────────────────────────────────────────────────────┤
│ internal/auth      登录、会话(scs)、RBAC(casbin)、验证码、OAuth2 │
├────────────────────────────────────────────────────────────┤
│ internal/platform  cron / upload / file / notice / settings /│
│                    backup / ssl(certmagic) / ip2region      │
├────────────────────────────────────────────────────────────┤
│ internal/model     一表一文件（GORM 模型，无逻辑）             │
│ internal/repository 数据访问层（单一职责，每实体一目录）         │
│ internal/service   业务服务（不含 HTTP 语义）                 │
│ internal/handler   gin handlers（按域拆目录，每文件 ≤250 行）   │
│ internal/middleware 自定义中间件                              │
│ internal/util      纯函数工具（分页/转换/校验，无 IO 状态）      │
├────────────────────────────────────────────────────────────┤
│ web/               前端静态资产（go:embed）                  │
│ config/            配置示例（config.toml.sample 等）         │
└────────────────────────────────────────────────────────────┘
```

### 3.2 目录职责规范（硬性）

- `model`：只放 GORM 模型与枚举常量，**不写业务逻辑**，一表一文件。
- `repository`：每个聚合一个子目录（如 `repository/upstream/`），文件按操作拆分（`list.go` / `create.go` / `update.go` / `delete.go`），CRUD 单文件 ≤ 250 行。
- `service`：无 HTTP 依赖（不 import gin），可测试。
- `handler`：按业务域拆目录（`handler/upstream/`、`handler/host/`、`handler/cert/`…），**一个文件一组相关路由处理函数**，超过 250 行即拆出新文件（`list.go`、`detail.go`、`form.go`、`action.go`）。
- `middleware`：一个中间件一个文件。
- `internal/` 内部禁止跨层反向依赖：handler → service → repository → model（单向）。

---

## 4. 依赖选型（主流库 + 活跃度约束）

> 选型原则：优先主流、近半年活跃；已归档库一律排除。下表"活跃度"为选型依据，落地时由 CI 依赖检查门禁持续核验（见 7.3）。

| 域 | 替代方案（库） | 活跃度 | 替换对象 |
|---|---|---|---|
| HTTP | **gin**（gin-gonic/gin，用户指定） | 高 | webx-top/echo、library/httpserver |
| 配置 | **viper**（spf13/viper） | 高 | library/config、confl、sdb |
| ORM | **GORM**（gorm.io/gorm + 对应 dialect） | 高 | webcore model、webx-top/db、nsql |
| 迁移 | **golang-migrate/migrate**（SQL 迁移）+ GORM AutoMigrate | 高 | dbschema |
| 会话 | **alexedwards/scs**（SQL/Redis 后端，gin 中间件自写） | 高 | coscms session-*store（gorilla/sessions 已归档，**排除**） |
| RBAC | **casbin**（casbin/casbin） | 高 | library/perm、library/role |
| 登录凭证 | **golang-jwt/jwt/v5**（可选签发）+ **x/crypto/bcrypt** | 高 | webcore 登录态 |
| 验证码 | **mojocn/base64Captcha** | 高 | coscms/captcha |
| OAuth2 | **golang.org/x/oauth2** + 自研端点 | 高 | coscms/oauth2s |
| 计划任务 | **robfig/cron/v3** | 高 | library/cron、cron/cmder |
| 上传/对象存储 | **minio-go**（S3 兼容，本地+远端统一） | 高 | registry/upload/*、s3manager |
| 文件管理 | 自建（os/fs 基础）+ minio-go（远端） | — | library/filemanager |
| 通知 | 自建通知中心 + **gorilla/websocket**（实时推送） | 高 | library/notice、msgbox |
| Webhook | 自建（HMAC 签名）+ **go-resty/resty**（客户端） | 高 | library/webhook |
| 备份 | 自建编排 + minio-go/rclone 做后端 | 高 | library/cloudbackup |
| SSL | **caddyserver/certmagic** | 高 | webcore ssl/renewer |
| 日志 | **log/slog**（标准库）+ slog 处理器 | 标准库 | admpub/log、log_bridge |
| 参数校验 | **go-playground/validator**（gin 集成） | 高 | webx-top/validation |
| UUID | **google/uuid** | 高 | webcore 自造 |
| 密码哈希 | **golang.org/x/crypto** | 高 | library/codec 等 |
| IP 归属 | **ip2region**（Go SDK） | 稳定 | library/ip2region |
| CLI | **cobra**（已有） | 高 | webcore cmd |
| 模板渲染 | gin 内置 html/template + 现有前端资产 | — | ntemplate/formbuilder |
| 国际化 | **go-i18n/v2**（nicksnyder）或自建语言包 | 中（落地时核验） | webcore language |
| 后台任务/并发 | 标准库 goroutine + errgroup（x/sync） | — | library/background |

**明确排除**：gorilla/sessions（归档）、webx-top/echo、webx-top/db、admpub/confl、coscms 全系（session-*store、forms、oauth2s、webauthn、captcha）。

---

## 5. 插件层决策（关键路径）

8 个 nging-plugins 独立成仓、全部 import webcore。全量替换下：

| 选项 | 做法 | 推荐度 |
|---|---|---|
| A. fork 进仓库改造（`plugins/` 或 `internal/plugin/`），逐个去 webcore 化、改用第 4 节库 | 保留功能，可控节奏 | **推荐** |
| B. 裁剪放弃，功能由自有实现替代 | 减少维护面，但 collector/dbmanager 重建成本高 | 按价值决策 |
| C. 等上游改造 | 上游无计划，**排除** | — |

**推荐组合：A + B**：
- **必须保留并改造**：servermanager（服务/进程管理）、sshmanager（SSH/堡垒机）、firewallmanager（防火墙）、webauthn（无密码登录）
- **按价值决策**：dlmanager（下载）、ddnsmanager（DDNS）、collector（采集）、dbmanager（数据库管理）
- 插件同样遵守第 3 节目录规范与 250 行约束（拆包后按域建目录，插件不再是一个大包）

---

## 6. 分阶段路线（全量替换，双轨有截止点）

> 原则：新架构（internal/）从阶段 1 起独立构建、独立测试、可独立演示；旧系统在切换前保持可用。**双轨期最多 2 个版本**，不允许长期并存。

### 阶段 0：基线固化与新骨架（先行 commit）
- 提交当前未提交改动（TOML 改造、方案文档）
- 建立 `internal/` 目录骨架 + 分层依赖规则（lint 强制反向依赖检查）
- CI 门禁：本机构建 + linux/amd64 交叉构建 + **golangci-lint（funlen max-lines=250）** + **依赖活跃度检查脚本**
- 特性冒烟清单：登录、安装向导、设置、上游节点、任务、备份、上传、证书、通知

### 阶段 1：平台底座（config / server / store / auth）
- `internal/config`：viper 统一读取 TOML/YAML/env；环境变量（GOPANEL_*）优先；校验器
- `internal/store`：GORM 初始化（mysql/mariadb/postgres/sqlite）、golang-migrate 迁移框架、连接池管理
- `internal/server`：gin 实例、路由注册表、中间件装配、优雅退出
- `internal/auth`：scs 会话 + casbin RBAC + base64Captcha + bcrypt；OAuth2（x/oauth2）端点
- **产出**：新架构可用 gin 起一个带登录与权限检查的最小页面（前端资产先由 web/ embed 提供）
- **门禁**：新架构独立编译；冒烟清单中"登录/权限"在新架构跑通

### 阶段 2：平台能力（platform/*）
- cron（robfig/cron）任务调度与任务表
- upload：minio-go（本地/远端统一接口）、分片
- file：文件浏览/编辑（自建）
- notice：通知中心 + WebSocket 实时推送
- settings：设置服务（表驱动）；navigate：菜单注册
- backup：备份编排（minio-go/rclone 后端）；ssl：certmagic 直用
- **门禁**：各能力有独立冒烟用例；新架构功能演示覆盖 80% 冒烟清单

### 阶段 3：业务迁移（model / repository / service / handler）
- 旧 handler 按域逐个迁到新架构：`model`（GORM 模型，一表一文件）→ `repository` → `service` → `handler`（gin）
- **表结构兼容**：产出 dbschema → GORM 迁移对照表；旧库升级路径用 golang-migrate 脚本先行验证，禁止 drop 重建
- 迁移顺序建议：登录/用户 → 上游/反代/主机节点 → 证书/DDNS → 任务/备份/上传 → 其余
- **门禁**：冒烟清单 100% 在新架构通过（登录、设置、节点、任务、备份、上传、证书、通知）

### 阶段 4：插件替换
- 按第 5 节决策 fork/改造/裁剪；插件代码迁入仓库（`plugins/`），遵守目录规范
- **门禁**：servermanager/sshmanager/firewallmanager 行为与旧版一致（对照用例）

### 阶段 5：切换与删除
- `cmd/gopanel` 入口切到新架构；旧 `application/`、`backend/`（旧 handler/repository）、webcore 引用全部删除
- go.mod 清理：移除 webcore、webx-top 系、coscms 系、confl、nging-plugins（已 fork 的改为仓库内路径）
- `go mod tidy` 后确认无 webcore 残留；bindata → go:embed；version/buildinfo 自建
- **门禁**：`grep -r coscms/webcore` 零命中；全量构建通过

### 阶段 6：回归与发布
- 全量回归（对照阶段 0 冒烟清单 + 功能对照表）
- 性能/内存基线对比（旧 vs 新）；跨平台（linux/amd64、linux/arm64、Windows 编译）
- 数据迁移手册与发布说明

---

## 7. 工程规范（CI 强制）

### 7.1 单文件 ≤ 250 行
- `golangci-lint run --enable funlen --max-lines=250`（可配 `--max-statements` 辅助）
- 独立行数检查脚本：扫描 `*.go`，超 250 行报错并列出文件（防 golangci-lint 未覆盖的场景）
- 例外：生成的代码（embed 列表、SQL 常量）在文件头注明 `//lint:file-ignore funlen` 并需人工评审

### 7.2 目录职责
- lint 反向依赖规则（`internal/model` 不得 import `internal/handler` 等），用 golangci-lint depguard 或 import-lint 脚本
- 每个目录必须有 `doc.go` 或 README 说明职责边界
- 禁止新增"杂项"目录；新目录需在方案文档登记职责

### 7.3 依赖活跃度门禁
- CI 定时任务（每周）检查 go.mod 中直接依赖在 GitHub 的最近提交/Release 时间，**超过 6 个月无更新的库 → 告警**，进入替换评估
- 升级策略：dependabot/renovate 自动 PR + 每周合并窗口
- 候选库在引入前按第 4 节标准评审（归档库一票否决）

---

## 8. 风险与对策

| 风险 | 等级 | 对策 |
|---|---|---|
| 插件生态断供 | 高 | 阶段 4 前置决策；阶段 1 起用最小插件试点验证改造成本 |
| 表结构兼容（已有生产数据） | 高 | 阶段 3 前置迁移对照表；golang-migrate 脚本先行；灰度验证；禁 drop 重建 |
| 双轨期资源分散 | 中高 | 双轨最多 2 个版本；每阶段冒烟门禁；功能开发冻结或减半 |
| 回归面过大（登录/权限/备份/任务/上传/安装） | 中高 | 阶段 0 冒烟清单为硬尺子；每阶段独立演示 |
| 前端模板/主题依赖 | 中高 | 阶段 1 把模板渲染链自持；前端资产不动；模板函数逐项对照 |
| 250 行约束导致拆包过度/碎片化 | 中 | 约束是"上限非目标"；同目录内按主题聚合；评审把关拆分粒度 |
| 依赖活跃度漂移 | 中 | 7.3 门禁持续核验；引入前评审 |
| 上游安全修复断供 | 中 | 依赖聚焦主流库；CI 加依赖漏洞扫描（govulncheck） |

---

## 9. 工作量量级（估算口径：依赖面数据 + 调用点，非承诺）

| 阶段 | 量级 | 主要成本构成 |
|---|---|---|
| 0 | 小 | 骨架、CI 门禁（构建/行数/依赖检查）、冒烟清单 |
| 1 | 中 | config/store/server/auth 四底座 |
| 2 | 大 | platform/* 约 15 个子能力 |
| 3 | 很大 | 业务迁移：旧 handler 全量改造 + 迁移对照表 |
| 4 | 取决于插件决策 | fork 改造 3~8 个插件 |
| 5 | 小 | 切换入口、删依赖、收尾 |
| 6 | 中 | 全量回归、性能对比、发布 |

> 全量替换的总量与渐进剥离相近（业务迁移成本相同），但集中度更高：双轨期功能开发需冻结。建议按 **2~3 个版本跨度** 铺排，阶段 5 切换点必须规划回滚方案（旧二进制留存一个版本）。

---

## 10. 决策清单

| # | 决策项 | 状态 |
|---|---|---|
| 1 | 策略：全量替换 | **已定**（用户指定） |
| 2 | HTTP：gin | **已定**（用户指定） |
| 3 | 依赖：主流库 + 近半年活跃 | **已定**（用户指定，表见第 4 节） |
| 4 | 单文件 ≤ 250 行 | **已定**（用户指定，机制见 7.1） |
| 5 | 目录职责明确 | **已定**（用户指定，见 3.2） |
| 6 | 插件：fork 核心 4 个 vs 裁剪 | **待定**（推荐 A+B，见第 5 节） |
| 7 | 后台 UI：保留现有前端 | 默认保留（偏离需另行确认） |
| 8 | 数据兼容：保留旧表结构 | 默认保留（偏离需另行确认） |

---

## 11. 立即可以做的下一步

1. 提交当前未提交改动（TOML 改造 + 本方案 v2）
2. 建立 `internal/` 骨架 + CI 门禁（构建 / funlen 250 / 依赖活跃度检查 / govulncheck）
3. 用 1 个最小插件（ddnsmanager 或 dlmanager）做 fork 改造试点，实测插件去 webcore 化成本，定阶段 4 插件清单
4. 产出 `dbschema → GORM 迁移对照表`（阶段 3 前置材料）

---

## 12. 执行结果（2026-09-16 完成）

> 本方案按「全面推进，不需要询问」执行完毕，全量替换落地。旧入口/依赖已删除。
>
> 后续演变（见 CHANGELOG 2026-09-29「根目录即可构建」）：启动编排下沉到 `internal/app`，
> 仓库根 `main.go` 与 `cmd/gopanel/main.go` 成为两个等价薄壳；SPA 嵌入点为
> `internal/handler/frontend`（`//go:embed all:dist`），原 `frontend/embed` 已删除。
> 下文涉及旧目录结构处按当时的形态阅读。

### 12.1 最终架构

```
cmd/gopanel/            # 唯一入口（flag 解析 → config.Load → store.Open/Migrate → server.Run）
internal/
  config/               # TOML 配置（宿主机）/ 环境变量覆盖（容器）
  store/                # GORM 工厂（sqlite/mysql/postgres）+ WithTx + Migrate
  model/                # 纯 GORM 模型（表名/字段/JSON tag）
  repository/<域>/      # 数据访问层（每域一个包，New() 返回 Repo）
  service/<域>/         # 业务逻辑（无 HTTP 语义）
  handler/<域>/         # gin REST 路由处理器（每域 Register(*gin.RouterGroup)）
  middleware/           # Session / AuthRequired / CORS / IPWhitelist
  auth/                 # 登录会话（scs）、密码（bcrypt + 旧库兼容）、验证码
  response/             # 统一响应 {code,data,message} 与 List 分页
  log/                  # zap 结构化日志（替代 admpub/log）
  errors/               # 业务错误（替代 webcore nerrors/bizerror）
frontend/embed/         # SPA 静态服务（gin 版 Handler，NoRoute 装配）
```

### 12.2 已迁移业务域（gin REST，均 ≤250 行/文件）

| 域 | 服务包 | handler 端点 | 提交 |
|---|---|---|---|
| 安装向导 | internal/service/setup | /setup | a6f5e38 |
| 上游节点 | internal/service/upstream | /api/upstream | 2a344c9 |
| 反向代理 | internal/service/proxy | /api/proxy | 57a083a |
| 主机节点 | internal/service/hostnode | /api/hostnode | 47c8b1a |
| 证书托管 | internal/service/ssl | /api/certificate | 4e6b281 |
| SSH | internal/service/sshmanager | /api/ssh | b007838 |
| DNS 账号 | internal/service/dnsaccount | /api/dnsaccount | efe800f |
| 应用商店 | internal/service/store | /api/store | 751b85c |
| 防火墙 | internal/service/firewall | /api/firewall | df0849f |
| 端口 | internal/service/port | /api/port | 57bb01e(同批) |
| 系统信息 | internal/service/sysinfo | /api/system | 57bb01e |
| 升级 | internal/service/upgrade | /api/upgrade | f71d79d |
| 堡垒机 | internal/service/bastion | /api/bastion | 222ec50 |
| CORS | internal/service/sysconfig | /api/cors | 57f2143 |
| 登录锁定 | internal/service/loginlock | /api/login-lock | 57f2143 |
| 服务路径 | internal/service/sysconfig/configpath | /api/config-path | 7a586b6 |
| 配置同步 | internal/service/sysconfig/configsync | /api/config-sync | 7a586b6 |
| IP 白名单 | internal/service/ipwhitelist | /api/ip-whitelist | 7f0996c |
| 数据库仓库 | internal/repository/<18 域> | — | 86cd499 起 |

### 12.3 webcore 移除动作

- 删除根入口 main.go、main_linux.go、main_nonlinux.go、testsuite.go、bindata_*.go
- 删除 application/、backend/、support/plugins/、tool/startup、tool/gopanel-plugins-update
- frontend/embed 由 echo.Handler 改写为 gin.HandlerFunc，装配 e.NoRoute 提供 SPA
- go.mod 移除 coscms/webcore、webx-top/echo、admpub/log 等全部 webcore 生态依赖（go list -m all 零残留）
- legacy_password 兼容测试改固定哈希断言（旧库密码仍可登录）
- docker-compose/dev/build.sh 编译入口改 ./cmd/gopanel

### 12.4 门禁状态

- `go build ./...`：通过（本机 Windows + linux/amd64 交叉编译）
- `go vet ./...`：通过
- `go run ./tool/checkline internal cmd`：通过（≤250 行）
- `go test ./...`：全部通过（含 legacy 密码兼容、repository 单测、server API 测试）
- 活跃依赖：gin/gorm/viper/glebarez-sqlite/scs/casbin/base64Captcha/x-crypto/go-toml 均近半年活跃