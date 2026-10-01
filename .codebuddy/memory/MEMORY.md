# GoPanel 项目长期记忆
> ⚠️ **不要删除本文件**：它是 CNB 流水线 / gvt / 环境变量等约束的沉淀（被 ISSUE #119/#130/#132/#134/#136 反复引用）。
> 行数预算：受 gvt「单文件 ≤300 行」门禁约束，接近上限时请压缩旧条目，不要整段删除。

## 本地调试（docker-compose/dev）
- `sh docker-compose/dev/build.sh` 一站式：前端 vite 构建 → 复制到 `frontend/embed/dist` 与 `docker-compose/dev/artifacts/frontend-dist` → `go build` 出 `artifacts/GoPanel` → `docker compose build` → `down` → `up -d`。
- 默认 postgres 编排，可用 `--db=mysql|mariadb`、`--no-build`、`--no-start`、`--clean`。

## 后端跨域(CORS)
- 生效优先级：管理后台 KV `system.cors` 覆盖 > 启动配置 > 内置默认值（默认为关闭）。
- 启动配置三处同名：CLI/环境变量/config.yaml —— `cors`/`GOPANEL_CORS`/`server.cors`、`cors-allow-origins`、`cors-allow-credentials`、`cors-max-age`。
- 关键文件：`application/cors.go`、`application/cliconfig_cors.go`、`backend/service/cors_service.go`、`backend/middleware/cors.go`、`backend/handler/cors.go`。
- 接口：GET/POST `/manager/cors`、POST `/manager/cors/reset`；前端页面 `/manager/cors`（`src/views/manager/Cors.tsx`）。

## 前端管理后台 dev 代理
- `frontend/management/.env.development` 的 `VITE_API_PROXY_TARGET` 控制 `/api`、`/term`、`/server` 代理目标；当前指向后端主机 `http://10.1.33.252:12395`。

## 约定
- 全局中间件用 `github.com/coscms/webcore/registry/route` 的 `route.Use` / `route.PreUse`，在各自包 `init()` 中注册。
- **数据结构体统一在 `backend/model` 定义**：DTO / 请求体 / 查询结构都放 model（如 `model.CORSConfig`、`model.CORSSaveRequest`、`model.SyncResult`、`model.ConfigPaths`、`model.ConfigPathRequest`）；service 只保留行为逻辑。未导出的内部类型（如 `configPathData`、`exportResult`）可留在 service。类型迁移到 model 后，原方法（如 `ConfigPathRequest.Paths()`、`CORSConfig.normalize()`）需改为 service 包函数（`ConfigPathRequestPaths`、`normalizeCORS`），因为 Go 不允许跨包定义方法。
- 运行时设置持久化范式见 `backend/service/config_path_store.go`（nging_kv + RWMutex 内存缓存 + 默认值兜底）。
- 启动参数四层优先级：命令行 > 环境变量 > config.yaml > 内置默认值（`application/cliconfig_*.go`；参数清单在 `cliconfig_specs.go`）；新增 bool 启动参数必须登记到 `application/cliconfig_args.go` 的 `boolFlags`。
- 行数限制：单文件警告 250 / 限制 300（测试文件警告 300 / 限制 500）；**不要用白名单绕过，应拆分成独立文件**。`gvt hook -t` 只检查暂存文件，`gvt hook -a` 全量扫描。
- 测试不得依赖宿主机环境：涉及 nginx/caddy 配置目录的用例用 `isolateConfigPaths`（直接注入内存缓存）隔离。

## 启动参数生效矩阵（2026-09-13 排查结论）
- **生效**：`-c`（配置目录）、`-port`/`GOPANEL_PORT`/`server.port`（经 `application.ApplyListenPort` 注入 webcore `-p`）、`-log-level`、`-log-output`（经 `logger.SetOutput` 重建 zap core）、`-cors*`、`-llm/-lld`、`-se/-sr`、`-ul`、`-rp/-ru`、`-install/-uninstall/-service`。
- **不生效（仅参与启动自检日志）**：`-host`/`-http-port`/`-https-port`/`-root`/`-http2`/`-quic`/`-grace` —— webcore 不支持独立站点端口、站点根目录、HTTP/2 开关与 QUIC，优雅退出超时硬编码 5s（`webcore/cmd/utils_signal.go:54`）。
- **给 webcore 传参的范式**：webcore 只认自己的 cobra/pflag（`-p`/`-a`/`-b`），且不读 `GOPANEL_*`；需要生效就在 `webcore.Start` 前把参数以 `-x value` 追加进 `os.Args`（参考 `application/listen_port.go`，含幂等与显式参数检测）。
- **踩坑**：`go build ./...` 会在仓库根生成 154MB 的 `GoPanel` 二进制，被 gvt hook 的「无扩展名二进制文件」拦截；验证请用 `go vet ./...` / `go build ./application/...` 或及时删除产物。
- 文档不存在「GoPanel 内置默认站点」（8080/8443 从未监听），对外站点一律由外部/同容器 Caddy/Nginx 反代 12395。

## 程序显示名与 nging 保留项（2026-09-13）
- `main.go` 已覆盖 webcore 默认值：`bootconfig.SoftwareName/SoftwareTitle = "GoPanel"`、`OfficialHomepage`、`Short`、`Welcome`——新增涉及软件名的展示逻辑时直接引用这些变量，勿硬编码旧名。
- **勿改的框架约定**：`nging_*` 表名、OAuth2 标识 `nging`、`NGINGSID`、事件名 `nging.*`、webcore 类型 `NgingCloudBackup` 等、`github.com/nging-plugins/*`、`preupgrade.3_0.nging.sql`、i18n 键 `applyNgingRule`、`license.productName`（参与授权/版本 URL）。
- 版权头描述行已统一为 `GoPanel is a web hosting control panel (a fork of Nging)`，原作者 `Copyright (C) 2018-present Wenhui Shen <swh@admpub.com>` 行必须保留（AGPL）。

## 数据库配置来源（2026-09-13）
- 数据库连接：`GOPANEL_DB_TYPE/HOST/PORT/USER/PASSWORD/NAME/PATH/CHARSET/PREFIX/DEBUG`（兼容裸 `DB_*`）优先于 `config.yaml` 的 `db` 段，实现在 `application/db_env.go`，挂载于 `config.AddConfigInitor`（`log_bridge.go` 的 `applyDBEnv`，在 GORM 初始化与 webcore 主连接之前覆盖）。
- webcore 的 `sdb.DB` 无独立 charset 字段，字符集存于 `Options["charset"]`（`Charset()` 读取）；SQLite 的连接目标（文件路径）存于 `Database` 字段。
- 数据库连接失败时 `initDatabases` 输出脱敏配置（`DBLogFields`，密码 `******`）与排查提示；webcore config 解析本身不读环境变量，环境变量覆盖必须走 GoPanel 侧钩子。

## echo/webcore handler 绑定规范（2026-09-14 重要）
- **`route.HandlerWithRequest(handler, requestStruct, "POST")` 注册的路由，handler 内严禁再 `ctx.MustBind(&req)`**：echo 的 `MetaHandler.Handle`（`webx-top/echo@v1.25.3/meta.go:106`）已在进入 handler 前绑定+校验一次并缓存于 `ctx.Internal()["validated"]`，二次 MustBind 会读已关闭 body（`http: invalid Read on closed Body`）或读到空值误报必填。
- **正确取值**：泛型 `bindSetupRequest[T](ctx)`（参考 `application/handler/setup/setup_bind.go`）：优先 `echo.GetValidated(ctx).(*T)`，未触发预绑定时兜底 MustBind。
- 请求结构体必须补齐与前端对齐的 json tag（JSON 绑定不匹配下划线）；`// indirect` 依赖也可能导致编译失败（消费者在上游）。

## 依赖适配（2026-09-14）
- `automemlimit v1.0.0`（大版本：`SetGoMemLimitWithOpts`→`Set`）+ caddy v2.11.4 编译失败；caddy 适配在 master 提交 `d0e93c23a1`（PR #7978）未发版，当前 go.mod replace 至 master 快照 `v2.11.5-0.20260913020821-56e3a88efe39`（含适配）。cel-go 保持 v0.31.0（间接依赖）。
- **依赖链编译失败排查套路**：报错文件定位消费者包 → `go list -deps <pkg> | grep X` 确认依赖 → `go mod graph | grep X@` 找拉高方 → web_search 查上游适配 commit → 经 goproxy.cn 的 pseudo-version `go get <module>@v<base>-0.<UTC时间戳>-<hash前12位>` 落地（goproxy.cn 不支持 hash 直查；GitHub 与 proxy.golang.org 直连在本机被墙）。
- commit → pseudo-version 时间戳取 GitHub API 的 `commit.committer.date`（UTC，精确到秒）。

## 数据库连接统一（2026-09-14 用户拍板「只用 GORM」）
- **架构**：`backend/databases/bridge.go` 把 GORM 底层 `*sql.DB`（`gorm.DB().DB()`）经 `sqlbuilder.New(adapterName, sqlDB)` 注册进 webcore `config.DBConnecters`（mysql/mariadb/postgres/sqlite），**包装层屏蔽 Close**（webcore ConnectDB(index==0) 会调 factory.CloseAll，不得关 GORM 池）。webcore 框架层（安装器/model/settings/插件）与业务层共用同一连接池。
- **postgres 支持**：webx-top/db 自带 `postgresql` 方言包（模块根，非 lib/）；webcore install.sql 是 MySQL 方言 → `backend/databases/postgres_install.go` 的 `mysqlDDLToPostgreSQL` 做 DDL 翻译（AUTO_INCREMENT→serial、反引号→双引号、KEY→延迟 CREATE INDEX、UNIQUE KEY→内联约束、剥离 ENGINE/CHARSET/COMMENT/ON UPDATE），postgres 需预先建库（DBCreaters 不注册）。
- **webcore 注册表陷阱**：`library/sqlite/db_sqlite.go` 带 `//go:build db_sqlite` 自定义标签，默认构建不注册 sqlite（默认编译的是 db_sqlite_none.go 占位）；诊断用 `go list -f '{{.GoFiles}} {{.IgnoredGoFiles}}' <pkg>`。
- **EnsureInstallableDBType**（application/handler/setup/setup_db.go）：类型校验前置 + /auth/entry 的 dbConnected 语义 =「GORM 已连接 且 类型可安装」；`unkown database type`（ErrUnknowDatabaseType 框架拼写）不再外泄。
- **协议约定**：`dbschema.NgingUser` 等是纯数据 struct，session 里存的就是它；所有 `backend.User(ctx)` 调用点依赖此契约。dbschema struct 因 `Id`（非 ID）无 gorm 主键约定，不能直接当 GORM 模型用，GORM 化需在 GoPanel 侧重建模型。
- **用户决策轨迹**：postgres 报 unkown database type → 用户坚持支持 postgres →「全量迁移到 GORM，参考 /vdb/git/cnb/go/go/AuthorizationManagement」→ 最终落地为「GORM 单池 + factory 桥接」（全量重写不可行：webcore 内部 factory 耦合 + 9 个 nging-plugins 是物理障碍）。
- **AuthorizationManagement 参考范式**（gitee.com/liumou_site/AuthorizationManagement）：Gin+GORM v1.31 AutoMigrate 无 SQL 文件、handler→service→repository 四层单例、GetDB Ping 探活自动重连、PG 方言补偿 ALTER、bizerror 哨兵错误、seed 幂等兜底。
- **factory 连接注册时序（9b2be9d 修复）**：`config.ConnectDB(c,0,"default")` 触发桥接连接器 → `factory.SetCluster` 注册连接；settings.Init 等 webcore 内部查询依赖此注册。runAdminInstall 顺序：EnsureConnected(GORM) → AutoMigrate → ConnectDB(注册 factory cluster，桥接复用 GORM 池) → createFounder → settings.Init(retryableInitConfigDB)。漏掉 ConnectDB 会报 `not connected to any database`。
- **安装日志（9b2be9d）**：`logger.Install()` 专用 logger 写 `data/logs/install.log`（随 GOPANEL_LOG_DIR、10MB 轮转、Debug 级、文件不可用回退主 logger）；setup 包日志全部改走它，不再刷主日志/stdout。

## GORM 全量迁移路线（2026-09-14 启动，渐进式）
- **四层硬约定（用户拍板，commit 8ab287b）**：`model → repository → service → handler`，参考 AuthorizationManagement 的 InitAllRepos→InitAllServices→InitAllHandlers 思路。handler 只调 service 单例；service 编排 repo + 业务事件（naming.kv.* 等事件从 handler 移入 service）；repository 唯一查询层；筛选参数超 4 个封装 Filter 结构体（gvt 参数≤4）；分页经 Paginate/PaginateMaps 在 repo 内完成。已迁移域的 service 单例：`service.Kv/LoginLog/Verification/User`（backend/service/{kv,login_log,verification,user}.go）。
- **已确立模式（KV 域为标杆，commit 5809521）**：
  1. `backend/repository/paginate.go` 的 `Paginate[T](ctx, query, order, &rows)`：GORM count+分页，经 `common.PagingWithPagination` 设置模板 `pagination` 变量（渲染不变）；
  2. `backend/repository/<domain>.go`：包级单例 repo（`var KV = &KVRepo{}`）+ 显式方法；
  3. handler 重写：查询条件用 map 形式（`key` 等 mysql 保留字由 GORM 按方言引用）；`StructToForm` 表单回填依赖字段名契约（GoPanel struct 字段名与 dbschema 保持一致即可）；事件名 `nging.*` 保留。
- **建表/升级已全面 AutoMigrate（commit f123f60，用户实测 postgres 报 `type "enum" does not exist` 后拍板）**：
  - 框架表 GORM 模型在 `backend/model/nging_user.go`（User/LoginLog/UserRole/UserRolePermission/UserU2f/UserOauth）与 `nging_config.go`（Config/Verification/SendingLog）；MySQL enum→定长 string，复合主键（role_id+type、key+group）用 GORM 主键；表名/列名保留 nging_ 蛇形（webcore 框架层经桥接查同表）。
  - `databases.AutoMigrate()` = 自有表 + 框架表全清单；`EnsureConnected(c sdb.DB)` 按 webcore 配置建连接并同步桥接状态。
  - `runAdminInstall` = EnsureConnected → AutoMigrate → GORM createFounder（com.MakePassword 保登录兼容）→ InitSecretKey/SaveToFile/ParseConfig/FireInstalled/SetInstalled/retryableInitConfigDB/RunStartup。
  - 已删除：postgres_install.go 方言翻译器、DBInstallers 注册、install()/calcSQLTotalSize、upgrade.sql 执行（Upgrade()=AutoMigrate）、安装页 SQL 就绪检查、OnceUpgradeDB 依赖。sqlite 无需 -tags db_sqlite 即可安装。
- **剩余域迁移顺序**（由易到难）：~~发信日志/验证码~~（✅ 819aa9d，含 PaginateMaps JOIN 变体与两表模型修正）→ **任务域**（✅ 模型已入库 3f6db31；handler 6 文件待迁：task.go/task_control.go/log.go/task_more.go/group.go/task_helper.go；要点：GORM 查询后转 `dbschema.NgingTask` 喂 cron 层 SaveScriptFile/GetEntryById，TaskAndGroup JOIN 视图用 GORM Joins+转换）→ 云备份/存储 → 告警/OAuth 应用 → 文件域 → 用户/角色/权限（session 契约 *dbschema.NgingUser 保留）→ 设置域（webcore registry/settings 最深）。
- **根本约束**：webcore 库内部 factory 调用（settings.Init、middleware.Auth、upload pipe、alert）靠桥接运行，桥接层永久；「全量迁移」= GoPanel 仓库内业务代码 GORM 化（剩余 ~23 文件 db.Cond/webcore model 调用点）。
- **存量表命名**：GORM 模型表名保留 nging_ 前缀（webcore 框架层经桥接查同表，列名=Go 字段蛇形化，与 install.sql DDL 一致）。
- **手动 SQL 清点结论（commit 713fa51）**：全仓唯一手写 SQL 为 alert_recipient 的 NOT EXISTS 子查询，已改跨方言（去反引号）；剩余 `nsql.SelectPageCond`（file/list.go、user.go、cloud/storage.go 3 处）是查询条件构建器非 SQL 拼接，随各域迁移消除。清点 grep 套件：`SetCollection|\.Raw\(|dbx.Exec` + `SELECT .*FROM |INSERT INTO |CREATE TABLE `。

## CNB 流水线（fork / 上游 / dev / PR / tag）关键约束（2026-09-16 重构）
- **仓库关系**：本仓库 `liuyi178/GoPanel` 是 `liumou_site/GoPanel` 的 fork
  （`cnb repositories get-by-id` 的 `forked_from_repo.path` 可查；平台变量
  `$CNB_FORK_FROM_REPO_SLUG` 仅在 fork 中注入 = 上游路径，是唯一的运行时 fork 判据）。
- **触发分流（`.cnb.yml`）**：fork 与上游共用同一份配置，用 `env: IS_FORK: "${CNB_FORK_FROM_REPO_SLUG:+1}"`
  + stage 级 `if: '[ -n "$IS_FORK" ]'` 区分：
  · master push → 仅 **fork** 构建 dev 镜像，走**根组织 ARM64 自托管构建机**
    （`runner.namespace: group` + `tags: [linux, arm64]`，用户要求「直接用组织的 ARM64 构建机」）；
  · pull_request（`"**"`）→ fork 与上游都跑门禁校验，**不推镜像**；
  · tag_push（`"$"`）→ fork 与上游都 buildx 多架构发版，`$CNB_REPO_SLUG_LOWERCASE` 天然隔离镜像路径。
  上游仓库因此只在 PR / TAG 触发，push 静默。
- **dev 走 ARM64 自托管节点（2026-09-17 再调整）**：dev 镜像使用方是 arm64 服务器，
  构建机与使用方同架构可省掉交叉编译；Linux 自托管节点平台仅允许 arm64/aarch64 接入，天然吻合。
  PR 门禁与 tag 多架构发版仍走平台构建机（需要 amd64 节点的 buildx 跨架构能力）。
  自托管节点必须 `namespace` 与 `tags` 同时配（漏 tags 报 RUNNER_TAGS_REQUIRED）。
  **节点 useDocker 已开启（2026-09-18 确认）**：日志 `Do a Docker probe check` →
  `Build with Docker? true`。但 ⚠️ **这只说明 useDocker 开关生效，不代表
  `services: [docker]` 可用**：自托管节点上该服务会被解析成 dind 镜像
  `docker:20.10.24+dfsg1-dind` 并被节点镜像白名单拒绝（详见下一节 ISSUE #132）。
  历史坑：#99 在自托管节点直接 docker build → 127 command not found；#101 切回平台构建机；
  #130 节点 useDocker 关闭期间平台级环境不生效、stage 又探测不到 docker → 127。
  现方案 = 「ARM64 自托管节点 + job 直跑宿主机 + 工具链用 docker run 包一层」
  （2026-09-18 ISSUE #132 最终结论：**自托管节点上绝不能声明 `services: [docker]`**）。
- **自托管节点的 `services: [docker]` 会解析成被白名单拒绝的 dind 镜像（2026-09-18，ISSUE #130/#132）**：
  · 现象：`cnb-tf8-1k2pb6o5a`（PR #131 后）在 **Prepare** 就挂：
    `docker pull failed: image: docker:20.10.24+dfsg1-dind is not allow.`；
    同因还有 #130 的 `cnb-0mg-1k2pacl6t`。
  · 判据：`Build with Docker? true` 只说明 useDocker 生效，被拒的是 **dind 服务镜像**
    （平台构建机用 `docker.cnb.cool/cnb/plugins/cnbcool/moby-ci:29.6.2-7-rootless`，可正常拉取）。
  · 正确姿势：自托管节点上的 job **既不写 `services`、也不写 `docker.image`**，
    job 直跑宿主机，容器引擎由 stage 脚本探测（仓库 `-v` 挂载，**不透传 docker.sock**）。
  · 教训：看到 `is not allow` 就是**镜像白名单**问题，不是 useDocker 开关问题。
- **节点能力是假设，不是事实（2026-09-18，ISSUE #134，被 #138/#142 演进覆盖）**：
  历史轨迹：#99 节点直跑 docker build → 127；#101 切回平台构建机；#130 useDocker 关闭期
  探测不到 docker → 127；#132 自托管节点声明 `services: [docker]` → Prepare 被镜像白名单拒；
  #134 实测节点**有 podman 无 docker** → 引擎探测改 docker→podman 双档（podman 路径补
  `docker.io/` 前缀 + `--security-opt label=disable`）；#138 扩为三档 + 多阶段 Dockerfile；
  #142 收敛为「显式 runner.tags 落点 + 缺引擎自动装载」（见上一节）。
  · 结论沉淀：dev 的 `:dev` 镜像现由流水线（多阶段 Dockerfile）产出，
    开发机 `gvt`（`.gvt/docker/`，default_tag=dev，预编译 + COPY）产出同名 tag 仍可用。
  · 教训：**不要用「节点上装了什么」去推断「能做什么」** —— 能力探测要做多档，
    且生产性 stage 一律「探测不到就明确报错」，不许静默跳过（假绿与 #134 同源）。
- **push 一律重新构建 + 推送 :dev 镜像（2026-09-18 ISSUE #138，用户拍板；覆盖 #136 结论）**：
  · 用户诉求原话：「push 推送不需要检测代码变动，一律重新构建推送」——起因是
    `master` push 后 Harbor / 制品库里看不到镜像更新。
  · 根因（两层，缺一不可）：
    1. `ifModify` 过滤：dev 的 build-backend 只在 `**/*.go` / `frontend/**` / `config/**` /
       `docker/prebuilt/**` / `scripts/cnb/**` 变更时命中（**#136 已把两条 stage 从 stages 摘除**），
       只改文档等目录时整条 stage 被跳过；
    2. **产物侧从来没人推**：`DEV_ENGINE_BUILD` 默认 0 → 隐式「跳过 build/push」分支成立
       （这是 #136 的「无生产性产出」前提）。
  · 处置（本 PR）：
    · `.cnb/dev.yml` 的 `master.push.stages` 恢复两条构建 stage；**不设 ifModify**；
    · 片段用 `!reference [.dev-build-backend-cnb]` 引用（**不能写 `*anchor`**：
      YAML 锚点只在同文件有效，跨文件会 `unidentified alias`）；
      `.cnb/dev-produce.yml` 已加入 `.cnb.yml` 的 **include 列表**。
    · 脚本：`BUILD_MODE`（默认 **auto** = 预编译产物 + build/push；`artifact`/`off` 仅调试）
      取代 `DEV_ENGINE_BUILD`（兼容：`1 → auto`、`0 → off`）。
  · ⚠️ **自托管节点上没有 docker / podman CLI**（#134 + #138 实测：
    `cnb-4i8-1k2pc4m1g`「未找到 docker CLI」、`cnb-nnp-1k2pmghli`「未找到 docker / podman」），
    但**平台 Prepare 已把可用的 dind 起好**：`Do a Docker probe check` →
    `Build with Docker? true` → `Service docker started` → `docker pull golang:1.26`
    （`cnb-pro-1k2pmoqdh-001` / `cnb-94g-1k2pqcebl-001` 的 prepare stage 日志可证；
    自托管节点的 network-bus 还带 `--cgroup-parent=/cnb-...-001/`，说明在 job cgroup 内）。
    该 dind 的 docker CLI **不在 job 的 PATH**（只在 Prepare 的 runner 进程里）。
  · 因此脚本改成**两层引擎**：
    · 工具链引擎（`run` 用）：`docker → podman → nerdctl`，都没有则回退宿主机直跑；
    · 构建引擎（`build`/`push` 用）：**单独**探测 `docker → podman`，都没有就 `die`。
    旧实现用「节点有没有 docker CLI」推断「能不能构建镜像」→ 结论错成「节点不能构建」。
  · 教训：**不要用「节点上装了什么」推断「能做什么」**；生产性 stage 不允许静默跳过
    （CI 绿但没产出 = 假绿）。边界：#136 的口径重叠仍在（gvt 的
    `docker.cnb.cool/liuyi178/gopanel/backend:dev` 与流水线同名 tag，以最后一次构建为准）。
- **Issue / 评论里的相对路径链接（#136 教训）**：引用仓库内文件请用绝对链接
  `https://cnb.cool/<repo>/-/blob/<branch>/<path>#L<line>`，不要写 `scripts/xxx.sh#L1`。
- **本项目不是纯 Go 仓库**：除 Go 外还含 React SPA（`frontend/management`）与 Python
  小工具（`tool/`、`scripts/` 下脚本），改动前先确认语言与工具链，不要按纯 Go 项目推断。
- **dev 改用多阶段 Dockerfile，不再用预构建产物（2026-09-18 ISSUE #138，用户拍板；
  覆盖 #134 的「宿主机预编译 + --inner 自调用」方案）**：
  · 用户原话「dev构建不需要再使用预构建，而是使用多阶段的dockerfile即可」。
  · 新实现：`scripts/cnb/dev-docker-build.sh` 只剩「探测引擎 → login → build → push」，
    不再有 `prepare_container_toolchain` / `build_frontend` / `build_backend_binary` /
    `--inner` / `prebuilt/` 产物 / `PNPM_VERSION` / `CNB_BUILD_IMAGE`；
    镜像文件 `docker/dev/Dockerfile.backend`（node 构建 dist → golang `go:embed` 编译 → alpine）
    与 `docker/dev/Dockerfile.frontend`（node 构建 dist → nginx）。
  · 收益：节点上**不再需要 go / node / pnpm**（实测都没有，旧路径本就需要 `--inner` 容器兜底，
    而容器内装 node 又要 apt + pnpm 2.5~3 分钟且缓存全丢）；构建逻辑与 tag 发布线统一。
  · `BUILD_MODE`：`auto`（默认，build + push）/ `artifact`（只 build 不 push）/ `off`（跳过）；
    仍兼容 `DEV_ENGINE_BUILD=1→auto`、`0→off`。
  · 引擎探测统一为 **docker → podman → nerdctl 三档**并 `info` 探活：镜像构建用它的
    `build` / `push`，门禁（.cnb/checks.yml）用它的 `run`；三档都没有则 `die`。
  · 架构断言保留：`DEV_TARGETARCH`（arm64）与 `uname -m` 不一致直接失败；
    `docker build --platform linux/arm64` + `--build-arg TARGETARCH=arm64`。
  · 坑：`docker/prebuilt/Dockerfile.backend` 的产物命名表达式（`GoPanel-linux-${TARGETARCH}...`）
    只对 gvt / docker-compose dev 有意义了；dev 流水线不再依赖它。
    顺带修正：`.dockerignore` 里「必须保留 frontend/management/dist」的注释是错的
    （该目录被 `.gitignore` 的 `/dist` 忽略，干净检出里本就不存在）。
  · 遗留：`docker/prebuilt/Dockerfile.*` + `.gvt/docker/images/*.toml` 仍服务开发机本地
    `gvt docker`（:dev）；如要一并收敛需同步改 gvt 配置，本次未动。
- **dev 线缺口：节点落点 + 引擎自动装载（2026-09-18，ISSUE #142
  https://cnb.cool/liumou_site/GoPanel/-/issues/142；#138「dind CLI 可供 job 用」被证伪）**：
  · 现象：`master` push 的 build-backend 秒级失败
    `[cnb-dev-build] 未找到 docker / podman / nerdctl —— 无法构建镜像`；
    **同因连续三轮**：`cnb-nnp-1k2pmghli`（两档）、`cnb-uao-1k2psc1rf`（三档）、`cnb-nug-1k2pst721`（三档）。
  · 根因：「Prepare 起了 dind，其 CLI（nerdctl）能被 job 用」**不成立** ——
    dind 只在 Prepare 的 runner 进程里（`docker pull` / `docker run` 都是它干的），
    job 的 PATH 与常见路径都拿不到；job 也未跑在装了 docker 的那台机器上。
    ⚠️ 边界：用户确认组织里**有**装了 docker 的节点，不能推广成「自托管节点都没有 docker」。
  · 处置（用户给出组织节点清单 6 台 / 3 台在线后落地）：
    1. **收敛落点**：`.cnb/dev.yml` 的 `runner.tags` 由 `[linux, arm64]` 改为
       `[linux, arm64, 96C512G]`（96C512G = 节点清单里的**容量标签**，命中 BXY1 / BXY2，
       两台都在线）。⚠️ 它与 `runner.cpus` 无关：自托管节点上该字段无效。
       只写前两个标签会命中任意节点 —— 失败正是落在「拿不到引擎」的那些节点上。
       `runner.tags` 现在是**节点落点契约**，改节点清单要同步改这里（否则「找不到可用节点」）。
    2. **缺引擎自动装载**：`scripts/cnb/dev-docker-build.sh` 的 `engine_usable`
       = 探测（docker→podman→nerdctl）→ 失败且节点有包管理器（apk/apt/dnf/yum）则
       `timeout 300 <pm> install docker` → `systemctl start docker`（无 systemd 时
       `nohup dockerd` 兜底）→ 复检 `docker info`；`DEV_ENGINE_INSTALL=0` 可关闭。
       仍不可用才 `die`（生产性 stage 不假绿），报错给三条路径：
       换 runner.tags / 人工装引擎 / 迁回平台构建机（buildx 单架构 `--push`）。
  · 其它落地：`prepare-diag` stage（`scripts/cnb/prepare-diag.sh`，恒 exit 0）一次性打印
    dind socket、docker/podman/nerdctl/buildah/ctr/skopeo、包管理器、go/node/pnpm、PATH；
    `.cnb/checks.yml` 门禁的引擎路径加 socket 检查（CLI 在但 socket 不可达 → 不选用，
    避免 `-v: command not found` 假成功）；`check-dev-multistage.sh` 增加自检
    （引擎缺失必须明确报错、prepare-diag 必须存在、runner.tags 必须含 arm64、
    容量标签不硬编码，当前为 96C512G、
    必须有 DEV_ENGINE_INSTALL/install_engine_packages/engine_usable）。
  · 另见 `docker/dev/README.md`（dev 镜像构建方式、当前处置、本地构建用法）。
- **⚠️ dev 现行形态 = job 直跑自托管节点 + 脚本探测引擎（2026-09-18，ISSUE #145
  https://cnb.cool/liumou_site/GoPanel/-/issues/145；**覆盖下方 #144 的「容器内构建」结论**）**：
  · 现象（`cnb-1lo-1k2q0i724`，master push）：**Prepare 阶段**即失败、stages 全部 skipped
    （返回码 125）：
    ```
    docker run --rm -d --name <sn>-dind docker:18.06.0-dind dockerd
    docker: Error response from daemon: invalid volume specification:
      '<workspace>/:undefined': invalid mount config for type "bind":
      invalid mount path: 'undefined' mount path must be absolute
    Pipeline prepare error: 任务执行失败，返回码：125
    ```
  · **根因**：自托管 Runner 上声明 `services: [docker]` 时，平台 Prepare 拼出的 dind 命令里
    workspace 挂载变量为空（平台侧缺陷）；与 `.cnb.yml` 内容无关，平台构建机（PR / release）
    声明同字段正常。
  · **现行口径**：`.cnb/dev.yml` 的 master.push **不写 `services`、不写 `docker.image`**，
    job 直跑节点（runner.namespace: group + tags: [linux, arm64, 96C512G]），引擎由
    `scripts/cnb/dev-docker-build.sh` 探测（docker → podman → nerdctl，含常见安装路径），
    探测不到就明确报错。
  · 同步改动：`check-dev-multistage.sh` 反面断言改为「**不得**声明 services/docker.image」+
    正面断言「脚本必须保留引擎探测」；`prepare-diag.sh`、`.cnb.yml`、`checks.yml`、
    `dev-produce.yml`、`docker/dev/README.md` 文案同步。
  · ⚠️ 不要再尝试：#144 的 `services: [docker]`（Prepare 挂载 undefined）、
    #142 的「缺引擎就 apt 装」（dockerd 起不来：iptables/overlay 无权限）。
- **【已废弃】dev 形态：容器内构建（平台 dind），用户拍板「必须用自有构建机」（2026-09-18，ISSUE #144
  https://cnb.cool/liumou_site/GoPanel/-/issues/144；覆盖 #142「job 直跑宿主机 + 自装引擎」）**：
  · 现象（`cnb-m5o-1k2pum8ok`，master push）：build-backend 12s 失败
    `[cnb-dev-build] 未找到 docker / podman / nerdctl`，且新增的自动装载也失败
    （节点事实：`PKG_MANAGER=apt-get`、`apt-get install docker` 失败、job 在容器内
    `uname` 显示 aarch64、cgroup 路径含 `cnb-m5o-...-001`）。
  · **根因（结构性，不是「节点没装 docker」）**：
    1. 自托管 Runner 默认不开 Docker 能力（官方文档）→ job 直跑宿主机时
       `pipeline.docker.image` 不生效、节点上没有引擎 CLI；
    2. **job 里 apt 装出的 docker CLI 起不了 dockerd**（本次亲手复现）：
       `iptables -t nat -N DOCKER → Permission denied`、
       `failed to mount overlay: operation not permitted`（无 NET_ADMIN / overlay）；
       故 #142 的 `install_engine_packages` / `DEV_ENGINE_INSTALL` 兜底**永久无效**，已删除。
  · 正确形态（用户要求「自有构建机」+「允许改 Dockerfile 匹配需求」→ 不改节点、改 repo）：
    `.cnb/dev.yml` 的 `master.push` 声明
      `docker: {image: cnbcool/default-build-env}` + `services: [docker]`
    → 平台把 job 放进容器并在 Prepare 起 dind、把 docker CLI 注入 job；
    `scripts/cnb/dev-docker-build.sh` 只做 `docker login` → `docker buildx build --platform linux/arm64 --push`
    （buildx 跨架构，不要求构建机与目标架构一致；buildx 缺失才回退 `build` + `push`，那时才强校验架构）。
    ⚠️ `services: [docker]` 曾被 #130/#132 判「dind 镜像不在白名单」；#142/#143 期间
       Prepare 已能 `docker pull` / `docker run`，故本次恢复；再出现 `is not allow` 属节点白名单，需管理员放开。
    ⚠️ `docker.image` + `services` **必须同时声明**（只写 services 不带容器时平台不准备 dind）。
    ⚠️ job 镜像 `cnbcool/default-build-env` 里**没有 go/node**，门禁 stage 仍走
       「docker run golang/node 工具链容器」分支（.cnb/checks.yml 三档探测保留）。
- **基础镜像地址：全量公网官方简名（2026-09-19，PR #162 门禁回归）**：
  `harbor.liumou.site` 解析到 **10.18.24.245**（10.x 内网地址），
  自托管 dev 节点可达，但 **PR / release 的平台构建机不在该网段** ——
  PR 门禁 `lint-frontend` 在节点无 node 时走 `docker run <NODE_IMAGE>`，
  实测 `failed to resolve reference harbor.liumou.site/arm64/node:22-alpine:
  dial tcp 10.18.24.245:443: i/o timeout`，**返回码 125 判红**。
  结论：`node` / `golang` 也从 Harbor 撤回公网，`.images-cn.build` 五项全为官方简名
  （`node:22-alpine` / `golang:1.26-alpine` / `alpine:3.20` / `nginx:alpine` / `caddy:2-alpine`）。
  ⚠️ 改回 Harbor 的两个前提（缺一不可）：当前构建机**可达** + 该 tag **确实存在**；
  改前先跑 `bash scripts/cnb/check-base-images.sh --probe`。
  ⚠️ 一致性自检只保证「四处写法一致」，**不保证可达/存在**：
  ISSUE #159 是「一致但缺 tag」，PR #162 是「一致但不可达」，两种都踩过。
- **⚠️ 「bash 数组 → 字符串」这条路本身也是坑（2026-09-19，PR #162 三度/四度失败，全部亲手复现）**：
  本仓库的 script 由平台用 `sh`（dash）执行，数组语法直接语法错误，于是改用
  「空格分隔字符串 + 裸 `$VAR` 展开」—— **这条路同样走不通**，三处实测反例：
  1. **裸变量会被平台再剥一层引号**：`EXTRA_ARGS=""` / `ENTRY_ARGS="--entrypoint="`
     这类变量在命令里裸展开时会被解析成空串 → docker 收到**一条参数都没有**，
     日志停在「改用 xxx run <image> 执行」之后什么都没有（PR #162 现场）。
     dev 线的 `Unknown shim executable: --` 同源（`nsenter ... -- docker` 的裸 `--` 被丢）。
  2. **`set -- $VAR` 不去引号**：给元素加单引号包裹（`'a' 'b'`）再 `set -- $VAR`，
     还原出来是**带引号的字面量**。`set --` 只做分词，不做引号去除（dash / bash 一致）。
  3. **`set --` 是「当前函数」的局部状态**：包成 `cnb_split_args()` 后
     函数里的 `set --` **带不出**到调用方（dash / bash 一致）→ 调用方 `"$@"` 恒为空。
     **必须内联**（复制到调用点），不能包函数、不能进子 shell。
  · **唯一可用的方案**：位参序列化成**换行分隔**（元素内不可能有换行），
    还原用**内联片段** `IFS="$CNB_NL"; set -- $VAR; IFS="$_cnb_old_ifs"`。
    换行分隔同时安全承载空格（`sh -c "<多词脚本>"`）/ 空值 / 通配符 / 裸 `--`。
    `CNB_NL` 与片段说明在 `scripts/cnb/sourced-guard.sh`。
    `.cnb/checks.yml` 直接用 `set -- run --rm [--entrypoint=] ...`（最短路径，推荐）；
    `host-docker-env.sh` 的 `HOST_DOCKER_SET`、
    `dev-docker-build.sh` 的 `DOCKER_CMD_SET`/`BUILD_ARGS_SET` 用换行分隔格式。
  · 另注：**不要用「产出的字符串再裸展开」去传「可能不存在」的参数** ——
    长度为 0 或含空格都会被吃掉；一律用 `set --` 位参。
  · 本地验证套路（强烈建议复用）：伪造 `docker` 只打印 argv，用 `dash` 与 `bash`
    各跑一遍完整流程并**对拍**；再单独构造「镜像拉不到」确认回退分支真的被执行到
    （`set -e` 会把回退写成死代码，见下条）。`bash -n` / `dash -n` 查不出这些（都是运行时语义）。
- **平台 script 由 `sh`（dash）执行 —— 仓库内所有脚本都要 POSIX 兼容（2026-09-19，PR #162）**：
  ① `scripts/cnb/mirror-env.sh` / `image-env.sh` / `host-docker-env.sh` 里的
  `[ "${BASH_SOURCE[0]}" != "${0}" ]` 是 **bash 专有**（数组下标），dash 下
  `Bad substitution` 并**立即退出**，set -e 下整条 stage 秒红；
  ② `.cnb/checks.yml` / `.cnb/release-stages.yml` 的 script 块里 bash 数组
  （`EXTRA_ARGS=()` / `"${x[@]}"`）在 dash 下是 `Syntax error: "(" unexpected`。
  现已统一：共享 `scripts/cnb/sourced-guard.sh`（`cnb_sourced` 按 bash / zsh / POSIX sh 三档判定），
  YAML 侧改「普通字符串 + 有意不加引号展开（SC2086）」。
  门禁 `scripts/cnb/check-posix-sh.sh` + `check-yaml-script-posix.sh`（新 stage `check-posix-sh`）
  会**真的用 sh source 一遍**并断言变量生效 —— 注意 `dash -n` 抓不到 Bad substitution（运行时错误）。

  · **基础镜像回退（本次实测的第二块拦路石）**：`harbor.liumou.site` 是组织内网服务，
    外网/平台构建机上 `Get "https://harbor.liumou.site/v2/": Client.Timeout`，第一层 FROM 即失败。
    `scripts/cnb/image-env.sh` 增加 5s 探活 + 自动回退：不可达则整组换成
    `docker.m.daocloud.io/library/{node:22-alpine,golang:1.26-alpine,alpine:3.20,nginx:alpine,caddy:2-alpine}`
    （`IMAGE_FALLBACK_REGISTRY=` 关闭、`IMAGE_HARBOR_TIMEOUT` 调超时；已实测这 5 个镜像可拉取）。
  · 门禁同步：`check-dev-multistage.sh` 新增正/反面断言——必须有 `services: [docker]` 与
    `docker.image`、脚本不得再有 `install_engine_packages`/`DEV_ENGINE_INSTALL`/`engine_usable`、
    必须走 buildx；`prepare-diag` 改为打印 job 容器事实（正常应看到 docker CLI + docker.sock）。
  · 容器内复现边界：自托管 job 里 `docker run` 可以（平台 dind），但**嵌套 build 会被 cgroup/overlay 限制**，
    所以本地/本 NPC 容器只能验证到「基础镜像可拉 + 配置自检通过」；真实构建以 CNB 流水线为准。

- **架构判定（2026-09-17 修正）**：脚本优先级 `DEV_TARGETARCH` > `TARGETARCH` > `uname -m`，
  经 `normalize_arch()` 统一（`aarch64→arm64`、`x86_64→amd64`、`armv7l|armhf|arm→armv7`）；
  另算 `HOST_ARCH=normalize_arch(uname -m)`，`DEV_TARGETARCH` 与 `HOST_ARCH` 不等则 `die`
  （语义是「期待架构断言」：改 runner.tags 必须同步改 DEV_TARGETARCH）。
  多阶段 Dockerfile 下统一用 `--platform linux/$TARGETARCH` + `--build-arg TARGETARCH=`。
  注：`prebuilt/GoPanel-linux-<arch>` 命名只与 `docker/prebuilt/Dockerfile.backend`
  （gvt / docker-compose dev 用）对齐，dev 流水线已不看它。
- **dev 镜像固定 arm64（issue #108 → PR #109）**：现象 arm64 服务器 `docker logs gopanel-backend`
  刷 `exec ./GoPanel: exec format error`；根因是 dev 走 amd64 平台构建机产出 amd64 二进制。
  最终方案：dev 直接跑在根组织 ARM64 自托管构建节点（原生 arm64 编译，无交叉编译/QEMU），
  `.cnb.yml` 的 `master.push.env.DEV_TARGETARCH="arm64"` 仅作断言与 `--build-arg TARGETARCH=arm64`
  的取值来源（保证镜像元数据平台为 linux/arm64）。
  要点：dev 是「单架构、按使用方固定」的标签，别做「跟随构建机架构」的自适应（历史坑：
  脚本硬编码 arm64 → amd64 构建机失败 → 改自适应 → arm64 使用方又拿到 amd64 镜像）。
  前端 dev 镜像纯静态资源，同架构构建仅为一致性与缓存考虑。tag 发布仍为 amd64/arm64/armv7 多架构。
- **dev 镜像用 `docker/dev/Dockerfile.backend` / `Dockerfile.frontend`**（多阶段、镜像内编译，
  见上一节 ISSUE #138）；`docker/prebuilt/Dockerfile.*` 现在只服务开发机 `gvt docker`。
  tag 发布用根目录多阶段 `Dockerfile.backend` / `Dockerfile.frontend`。
- **门禁 stage 自适应执行环境（2026-09-18 ISSUE #132 → #134 修正）**：
  PR / release 走平台构建机（`docker.image: golang:1.26` + `services: [docker]`），
  stage 内可直接 `go` / `node`；dev 走自托管节点（不声明 `services` / `docker.image`），
  stage 内探测不到 go/node 时用 `docker|podman run golang:1.26` / `node:22` 包一层。
  ⚠️ 「探测不到就跳过（exit 0）」只对门禁这类 `ifModify` 触发、非产出的 stage 可接受；
  **生产性 stage 绝不能用静默跳过**，否则 CI 变绿但什么都没产出。
- **配置已按触发条件拆分到 `.cnb/`（2026-09-17，ISSUE #119）**：`.cnb.yml` 从 432 行降为 95 行，
  只保留 include 聚合 + 全局约定注释（触发分流 / 镜像仓库 / 构建节点 / 产物说明）。
  目录结构（跨文件复用统一用 `!reference`，`!reference` 键名必须全局唯一）：
  · `.cnb/env.yml`  → `.env-cn.{dev,pr,release}`：按触发线给完整 env 块（镜像加速 + dev 的 IS_FORK/DEV_TARGETARCH）
  · `.cnb/checks.yml` → `.lint-check-cnb` / `.lint-frontend-cnb`（门禁 stage）
  · `.cnb/mirror-check.yml` → `.mirror-check-cnb`（镜像源自检 stage）
  · `.cnb/dev.yml` → `.dev-build-backend-cnb` / `.dev-build-frontend-cnb` + `master.push`
  · `.cnb/pr.yml` → `"**".pull_request`
  · `.cnb/release.yml` + `.cnb/release-stages.yml` → `"$".tag_push` 各 buildx stage 片段
  · release 公共 shell 逻辑抽到 `scripts/cnb/release-prepare.sh`（TAG_LOWER/BUILD_DATE/REGISTRY_BASE/MIRROR_ARGS）
    与 `scripts/cnb/release-upload-assets.sh`（Release 附件上传），不在 YAML 里堆大段 shell + eval。
  **三条 YAML 铁律（踩过坑）**：
  1. `<<: *anchor` 只在同文件有效，**不能跨文件**；跨文件必须 `!reference`；
  2. `<<: !reference [...]` **无效**（`<<` 是 YAML 原生合并，`!reference` 在 include 合并后才解析）
     → 需要用整个 env 对象时直接 `env: !reference [.env-cn, dev]`（同一个 set 内 `*anchor` 别名传「整个 stage」有效，见 dev.yml）；
  3. include 合并：数组**追加**、对象同名键**覆盖**（非深合并）→ 各文件顶层 key 必须唯一，
     `!reference` 的目标 key 名要全局唯一（本次踩到 `.release-upload-assets-cnb` 在两文件重名被覆盖，
     改名 `.release-upload-assets-stage-cnb` 解决）。
- **镜像加速默认可见（ISSUE #119 追加）**：`scripts/cnb/mirror-env.sh` 被 source 时**默认打印**
  实际生效的 npm/Go/apk/pip 地址（`CNB_MIRROR_QUIET=1` 可静默，`dev-docker-build.sh` 用它避免与自身日志重复），
  保证任何依赖下载动作之前日志里都能看到用的是哪个源。
- **门禁执行环境与 `services: [docker]` 的历史坑（2026-09-18，ISSUE #130 → PR #131 → #132）**：
  `cnb-0mg-1k2pacl6t` 的 lint-check 以 127 挂（`未探测到可用 docker，回退宿主机 go 执行`
  → `go: command not found`），后续 stage 全 skipped；根因是当时 `Build with Docker? false`
  （节点 useDocker 关闭）+ 旧 `else` 分支硬跑 `bash -c`。
  PR #131 的处置（**后来被 #132 推翻一部分**）：全部 job 声明容器环境
  （`.cnb/dev.yml` 加 `docker.image` + `services: [docker]`）——
  正是这一步的 `services: [docker]` 让流水线在 Prepare 就被
  `image docker:20.10.24+dfsg1-dind is not allow` 拒掉。
  现行口径（#132 起）：自托管节点的 job **既不写 `services`、也不写 `docker.image`**，
  job 直跑宿主机，门禁脚本自适应（容器内可直接 go/node，否则用引擎 run 工具链容器）。
  教训：**`Build with Docker? true` 只代表 useDocker 生效，不代表 dind 服务镜像可用**。
  另：`.cnb/pr.yml` / `.cnb/release.yml` 单文件 validator 报 `stages 数组至少需要 1 个元素`
  是**既有基线问题**（元素是 `!reference` 占位，合并后非空），非改动引入。
- 校验：`bash -n scripts/cnb/*.sh`；`.cnb.yml` 用 cnb-pipeline skill 的 validator 校验
  （validate.js 传 `.cnb.yml`，它**不解析 include**；`validator/resolve.js` 可模拟 include 合并 +
  `!reference` 解析，检查顶层 key 冲突与悬空引用）。

## 环境变量一致性（2026-09-17，ISSUE #113）

- **唯一事实来源**：`internal/config/env.go`（配置变量名）、`internal/log/env.go`（日志变量名）、
  `internal/bootstrap/bootstrap.go`（构建期信息 + `GOPANEL_VERSION` / `COMMIT` / `BUILD_TIME` / `PACKAGE`）。
  新增变量先登记常量再接线，禁止在文档里写「代码不读」的变量。
- **已接线别名**（`internal/config.applyEnvAliases`，优先级最高）：
  `GOPANEL_PORT`→`server.port`、`GOPANEL_ENV`→`sys.env`、`GOPANEL_DB_NAME`/`GOPANEL_DB_DATABASE`→`db.database`、
  `GOPANEL_DB_PATH`/裸名 `DB_PATH`→`db.database`、`GOPANEL_DB_PORT`→`db.port`。
  viper 自动映射仍覆盖 `GOPANEL_SERVER_PORT` / `GOPANEL_SYS_ENV` / `GOPANEL_DB_*` 等键名。
- **无配置文件（容器形态）也必须 `v.Unmarshal(cfg)`**：旧实现只 `Validate()`，
  导致 `GOPANEL_DB_*` 全部丢失、退回空配置。
- **数据库端口语义**：`DB.Endpoint()` = host 自带端口 > `GOPANEL_DB_PORT`；`EndpointWithDefault()`
  再按类型兜底（postgres 5432 / mysql|mariadb 3306，sqlite 无端口）。`GOPANEL_DB_CHARSET` / `db.prefix`
  **不存在**（表名在 `TableName()` 硬编码，不支持下划线前缀），已从代码/编排/文档移除。
- **store 连接参数**：`internal/store/pool.go`（连接池 10/100）+ `retry.go`（建连超时 10s、
  重试 5 次 / 3s，仅连接类错误重试）。环境变量为空或非法一律回退默认值。
- **构建期信息注入符号**：`-X cnb.cool/liumou.site/GoPanel/internal/bootstrap.buildVersion`
  （2026-09-30 修正：`-X` **只能改写包级字符串变量**，且该变量必须以**字符串字面量**初始化；
  写成 `-X .../bootstrap.Build.Version`（结构体字段）或 `buildVersion = build.Version`
  （用变量初始化）都会被 go **静默忽略** —— 此前按前者写过，实际从未生效，运行时一直靠
  `GOPANEL_*` 环境变量兜底。现注入目标为 bootstrap 包级变量 `buildVersion/buildCommit/
  buildTime/buildDate/buildPackage`，`build` 结构体只作 gvt 版本集合锚点与默认值）。
  `main.go` 启动即 `bootstrap.Apply()` → `upgrade.SetBuildInfo`，`-version` 读 `bootstrap.Version()`。
- **CNB 发布信息可匿名读取（2026-09-30，ISSUE #262）**：站点侧 `https://cnb.cool/<slug>/-/releases`
  （`Accept: application/json`）**公开仓库无需任何令牌**即返回与 OpenAPI **同构**的 JSON，
  含 `assets[].updated_at`（附件最后上传时间）。OpenAPI `https://api.cnb.cool/<slug>/-/releases`
  匿名访问返回 **401**，仅在配 `GOPANEL_UPGRADE_TOKEN` 时可用（私有仓库的唯一路径），
  且带 `Authorization` 头打站点侧接口会返回 **400**（两个域名鉴权口径不同，别混用）。
  故升级检测的默认路径是「站点侧匿名 → 有令牌再试 OpenAPI → git info/refs 兜底」。
  注意站点侧返回的是**数组**、单条详情路径（`/-/releases/<tag>`）返回 404，只能拉列表后自行筛选。
- **已删除的展示型变量**（框架不读取，全部从 Dockerfile/编排/1Panel 模板/文档移除）：
  `GOPANEL_HTTP_PORT`/`GOPANEL_HTTPS_PORT`/`GOPANEL_ROOT`/`GOPANEL_HTTP2`/`GOPANEL_QUIC`/`GOPANEL_GRACE`/
  `GOPANEL_HOST`/`GOPANEL_CORS*`/`GOPANEL_ACCESS_LOG`/`GOPANEL_AGENT_TOKEN`/`GOPANEL_DNS_API*`。
  `EXPOSE` 同步收敛为 `12395`。
- **日志输出口径**：`GOPANEL_LOG_OUTPUT` 取 `console,file`（默认双写）/ `console` / `file`，
  编排里旧写的 `stdout` 已统一改为 `console`（`parseOutput` 两者都认，但文档口径必须统一）。

## 组织私有镜像（Harbor）统一（2026-09-18，ISSUE #138；PR 待合并）
- **标签里的镜像不该写进流水线**：Harbor 镜像命名空间固定为 `harbor.liumou.site/arm64/`
  （`node` / `golang` / `alpine` / `nginx` / `caddy`），是**镜像库**；
  该地址一旦写进 `.cnb/*.yml` 的 `docker.image` 就是死值，规则变化要逐处改。
- **唯一取值来源**：`.cnb/env.yml` 的 `.images-cn.build`（NODE/GOLANG/ALPINE/NGINX/CADDY_IMAGE），
  三个触发线的 env 里各有一行 `images: !reference [.images-cn, build]`。
  ⚠️ YAML 里不能把 `!reference` 裸写成 env 的一个元素（env 是映射），
  必须 `images: !reference [...]` 挂在键上（`<<:` 也支持，但这里用显式键更直白，且 `images` 不是变量名，不会污染 env）。
- **Dockerfile 参数化**：`ARG NODE_IMAGE=harbor.../node:22-alpine` + `FROM ${NODE_IMAGE}`，
  默认值即 Harbor（本地 `docker build` 不带 build-arg 也走 Harbor）；回退官方镜像用
  `--build-arg NODE_IMAGE=node:22-alpine`，一键关掉整组用 `IMAGE_REGISTRY=`。
  ⚠️ `COPY --from=<镜像>` 是静态引用、不认 ARG：`Dockerfile.allinone` 的 caddy 只能写死 Harbor 地址
  （已加注释说明，本地不可达时改这一行或用 `CADDY_IMAGE` 声明）。
- **脚本**：`scripts/cnb/image-env.sh` 生成 `$IMAGE_ARGS`（release-stages.yml 的 buildx 与
  dev-docker-build.sh 的 engine build 都已展开）；`scripts/cnb/check-base-images.sh`
  做四处一致性自检（env.yml / image-env.sh / 各 Dockerfile / 无裸官方 FROM）。
  注意 `--build-arg` 是全局命名空间，`ARG xxx_IMAGE` 必须写在**第一次使用它的 FROM 之前**（否则只是文档）。
- **产物推送**：`scripts/cnb/release-prepare.sh` 新增 `HARBOR_BASE`
  （`harbor.liumou.site/GoPanel/<slug>`），tag 发布时 CNB 制品库 + Harbor 双推；
  凭据用 `HARBOR_USER`/`HARBOR_PASSWORD`（缺失则跳过 Harbor 推送，不让凭据问题把 release 判红）。
- **工具链容器**：`.cnb/checks.yml` 里 `docker|podman|nerdctl run` 分支用 `GOLANG_IMAGE` / `NODE_IMAGE`
  （dev 脚本已不再自建工具链容器，见 ISSUE #138 的多阶段 Dockerfile 改造）
  （PR/release 的 `docker.image` 仍是官方简名——YAML 静态字段不支持 `!reference` 到 env 变量）。
- ⚠️ Harbor 的 `alpine` 只有 `3.20` 一个 tag（与原本 `alpine:3.20` 一致），`nginx:alpine` 对应官方 1.29；
  补 tag 时改 `.cnb/env.yml` 后跑 `bash scripts/cnb/check-base-images.sh`。

## shell 脚本里 `:` 开头的字面量必须转义（2026-09-18，ISSUE #155）
- **症状**：dev 线 `build-backend` 阶段失败，日志里出现
  ```
  scripts/cnb/dev-docker-build.sh: line 491: services:: command not found
  [cnb-dev-build] 容器引擎 /usr/bin/docker 存在但不可用（info 失败）
  ⚠️ 不要靠  兜底：自托管节点上该写法会让 Prepare
  ```
  注意报错信息里「不要靠」后面是**空的**——说明文本被 shell 吃掉了。
- **根因**：`die "..."` 的双引号多行文案里写了
  `` `services: [docker]` ``（本意是 Markdown 行内代码）。
  bash 里**双引号内的反引号是命令替换**，于是运行时真的去执行 `services: [docker]`
  这条命令（顺带触发 `services:: command not found`），并把结果（空串）填回原文。
  结果：只是 socket 不可达的正常失败，被伪装成「脚本自己有 bug」。
- **正确写法**（任选其一）：
  1. 双反引号：`` ``services: [docker]`` ``（bash 里 `` `` `` 是空命令替换，渲染为字面反引号）；
  2. 转义：`` \`services: [docker]\` ``；
  3. 干脆不写反引号，纯文本 `services: [docker]`（推荐，日志文案不需要 Markdown 装饰）。
- **回归门禁**：`scripts/cnb/check-dev-multistage.sh` 的 3.9 节用 **纯 awk** 逐字符扫
  「双引号文本内的未转义反引号」（跨行跟踪引号状态，`die "` 的多行文案也能抓到）；
  成对的 `` `` `` 视为字面反引号不计隐患，整行注释与单引号文本跳过。
  ⚠️ 单行 `bash -n` 查不出这类坑，必须靠内容级扫描。
- **教训**：`bash -n` 通过 ≠ 文案安全；中文/emoji 里夹 Markdown 反引号是最容易踩的组合。
- **⚠️ 门禁不得依赖该 stage 镜像没有的工具（回归构建 cnb-5kg-1k2q3i027）**：
  `check-dev-multistage` 跑在 `docker.image: golang:1.26` 里，**只有 Go 工具链、没有 node**。
  该门禁**最初**写成 `node scripts/cnb/check-backtick-in-quotes.js`，CI 里直接
  `node: command not found`，又被 `|| bad` 吞成
  「dev 脚本出现未转义反引号」—— 门禁自己成了红的原因，且是**假阳性**（脚本其实已修好）。
  因此：
  1. 内容级检查改用纯 shell（awk），只依赖 bash/awk/grep，与工具链镜像解耦；
  2. 已删除 `scripts/cnb/check-backtick-in-quotes.js`（避免留一个跑不起来的门禁）；
  3. 门禁脚本还带**自检**：临时样本里放未转义反引号必须命中、放成对反引号必须不命中，
     防止门禁逻辑本身退化后静默放行。
  📌 通用规则：写门禁/脚本前先确认**运行该脚本的 job 镜像里有什么**，
  不要假设 dev 节点的 `node`/`go` 或平台构建机的工具链；需要外部工具时先 `command -v` 探测。

## 门禁的引擎解析：dev 线必须走宿主机 docker（2026-09-19，ISSUE #163）
- **症状**：fork 的 `master` push 上 `lint-check` **231ms** 判红、后续 stage 全 skipped：
  `未找到 go，也未找到可用的 docker / podman / nerdctl（需 socket 可达）—— 无法执行 lint-check`
  （构建 `cnb-vd8-1k2qop3m9`）。
- **根因（两层）**：
  1. `.cnb/checks.yml` 的引擎探测要求「容器内 docker CLI **且** `/var/run/docker.sock` 存在」，
     而 dev 的 job 落在自托管节点的**容器**里 —— 容器内既没有 go，也没有 docker CLI，
     更看不到节点 socket（自托管 Runner 默认不注入）。探测**必然落空**，
     而 `lint-check` 是 `stages` 的第一个，于是整条流水线秒红。
  2. 即使有引擎，`docker run golang:1.26-alpine go vet` 也跑不通：本仓库 `go vet` 要编译
     `frontend/embed`（`//go:embed dist`），而 `frontend/embed/dist` 在**干净检出**里不存在
     （被 `.gitignore` 的 `/dist` 忽略）→ `pattern dist: no matching files found`。
- **处置**：
  · 新增 `scripts/cnb/host-engine.sh`（`cnb_resolve_engine`）：**优先宿主机 docker**
    （复用 `host-docker-env.sh` 的 nsenter 路径，ISSUE #151 起 dev 构建线就在用），
    探不到才回退容器内 CLI；两条都没有仍明确报错（不假绿）。
    ⚠️ 它导出的变量**不带 `CNB_` 前缀**（`GATE_ENGINE_SET/DESC/KIND`）—— 平台保留 `CNB_`，
    语义校验会拦；`sourced-guard.sh` 里的换行常量同理改名 `SH_NEWLINE`。
    ⚠️ 在 `set -e` 下调库必须「先 `set +e` → `. x.sh` → 拿 `$?` → `set -e`」：
    `host-docker-env.sh` 失败时 `return 1`，会让**整个调用方脚本当场终止**
    （现场表现：日志停在 `[cnb-host-docker] 未发现宿主机根目录` 之后什么都没有）；
    `. x.sh 2>/dev/null || true` 这类写法对「库内多条 return」不可靠。
  · 新增 `docker/dev/Dockerfile.lint`：`golang:*-alpine`（自带 Go **与 Node 运行时**）
    + pnpm + `go mod download all` + 前端依赖层；门禁在容器内
    `pnpm build` → 拷到 `frontend/embed/dist` → `go vet` → `go run ./tool/checkline`。
    构建上下文只有 5 个清单文件（最小上下文，避免把 .git 发给 dockerd）；
    源码树用 `git archive HEAD` 导出（天然不含 node_modules / dist）。
  · ~~`.cnb/release-stages.yml` 的 4 次 buildx 统一加 `$BUILDX_ARGS`（= `--proj-name <slug>`）~~
    **已于 ISSUE #242 撤销**：`--proj-name` 不是 buildx 的 CLI 选项，运行期直接
    `unknown flag: --proj-name`（构建 cnb-c0n-1k3o73klo）。platform dind 上的各次
    buildx 本就相互独立，不需要手动指定 builder/scope 名。
- **验证边界**：本 NPC 容器内**没有 docker/socket**（`/usr/bin/docker` 不存在、
  没有 `/var/run/docker.sock`），因此「镜像能否构建、门禁能否跑通」只能在 CNB 上验证；
  容器内可验证的是：脚本语法（bash/dash）、位参装配（stub docker 对拍）、
  以及各门禁自检（`check-*` + `resolve-check.js` + `validator`）。
  真实验证用 stub docker 打印 argv，确认前缀（含 nsenter 裸 `--`）逐元素还原正确。

## 门禁不得调用 node / 也不得假设 bash 存在（2026-09-19，PR #162）
- **症状**：`lint-frontend` 判红，日志在两种形态间摆动：
  `Error: Cannot find module '/app/bash'`、`ReferenceError: /workspace is not defined ... [eval]:1`、
  `docker: invalid reference format` / `-v: command not found`。
- **根因**：`.cnb/checks.yml` 用 `command -v node` 判「容器内执行 or docker run 包一层」。
  **平台 job 可能是 node 系镜像** → 这一步必然命中 → 进了容器内分支，
  而该 job 里 ①`bash` 不保证存在 ②没有 docker（socket 未挂载，`docker run` 直接 125/127）。
  另一半是镜像 ENTRYPOINT（`node:22-alpine` 的 `docker-entrypoint.sh` 会补 `node`，
  所以包裹容器必须 `--entrypoint=` 覆盖，且 alpine 镜像里只有 busybox `sh`）。
- **口径（已写进 .cnb/checks.yml 头部）**：
  1) 门禁判定顺序「**引擎优先、本机工具链兜底**」，不要用 `command -v node` 当分支条件；
  2) 解释器一律 `sh`，解释器/入口命令不存在时给可操作报错（不静默）；
  3) `CLI 存在` / `socket 文件存在` 都 ≠ 能干活 —— 必须 `docker info` 真探活，
     否则失败会以 125/127 直接退出并**盖掉**回退分支；
  4) 挂载点用 `-v "$PWD":$PWD -w $PWD`：与镜像默认 WORKDIR 不一致时 docker 会忽略 `-w`
     并保留镜像 ENTRYPOINT/CMD，把要跑的命令整个吞掉。
- **本地复现（不需要 CI）**：`node -c '/usr/local/bin/docker run --rm -v /workspace:/app ...'`
  → `ReferenceError: /workspace is not defined`（node 把 `-c` 当 JS 求值标志）。
- **验证方式（可复用）**：用 stub `docker`（info 成功/失败两种）+ stub PATH 复现
  「daemon 可达 / 不可达 / 什么都没有」三种环境，断言门禁在每种环境下的选择与退出码。

## `cnb_sourced` 必须按**绝对路径**比较（2026-09-19，ISSUE #165）
- **症状**：构建 `cnb-g7u-1k2rmvem4` 的 `check-posix-sh` 判红：
  `sourced-guard.sh 在 sh 下可加载且判定正确` → `期望「执行」却判为「被 source」`（415ms，后续全 skipped）。
- **根因**：`cnb_sourced` 在 POSIX sh 分支拿 `"$_caller" != "$_self"` **逐字符**比较。真相是
  「被 source 的库内部」拿到的 self 与调用方的 `$0` 字面量**必然不同**：
  · POSIX sh 无 `BASH_SOURCE`，`${BASH_SOURCE:-$0}` 退化成 `$0`，而 `$0` 在 `sh -c "<片段>"`
    里是**命令字符串**（仓库统一写 `. scripts/cnb/xxx.sh` → 相对路径）；
  · 直接执行时调用方的 `$0` 是**绝对路径**（或带 `../`）。
  → 「直接执行」被判成「被 source」，`host-engine.sh` / `mirror-env.sh` / `image-env.sh`
  入口守卫全部误拒。`dash -n` 语法检查能过，**只有运行期用例**抓得到。
- **另一处坑**：bash 分支 `[ -n "${BASH_SOURCE:-}" ]` 不成立 —— 顶层（脚本主体直接调用）裸
  `$BASH_SOURCE` 是空串，但 `${BASH_SOURCE:-}` 会取到 `$0`（bash 对该变量的特例），`-n` 恒真，
  反而把「直接执行」误判成「被 source」（`bash scripts/cnb/sourced-guard.sh selftest` 必红）。
  取真实值须 `eval 'printf %s "${BASH_SOURCE:-}"'`。
- **处置**：新增 `cnb_abspath`（`cd <dir> && pwd`，不依赖 `realpath`/`readlink -f`）；
  `cnb_sourced` 先把 self / caller 归一化再比较；`check-posix-sh.sh` 补两条运行期断言
  （相对 self vs 绝对 `$0` 判为「执行」、库被直接执行不被误拒）。
- ⚠️ 自检里的 `_assert "…\$0…"` 必须用**单引号**：双引号里 `$0` 会被提前展开成脚本路径，
  让断言退化成「拿脚本路径当字面量」（本仓库自查时必红、CI 上行数不同反而变绿）。
- **本地复现零成本**：`dash|bash|sh scripts/cnb/sourced-guard.sh selftest` × 仓库根/子目录/仓库外。

## 门禁的 `sh` 可能不是 POSIX sh（2026-09-19，ISSUE #169）
- **症状**：构建 `cnb-06o-1k2rol8j1` 的 `check-posix-sh` 判红（601ms，后续全 skipped）：
  `[sh-selftest] 解释器：sh（/usr/bin/sh）` →
  `sourced-guard.sh 在 sh 下可加载且判定正确` → `期望「执行」却判为「被 source」`，
  而**前后用例全绿**、`dash -n` 全绿。本地 `dash` 下同样命令却全绿。
- **根因（两层）**：
  1. CNB 平台构建机上 **没有 `dash`**，`sh_resolve` 回退到 `sh`，而该机 `/usr/bin/sh` 是 **bash**。
     → 「用 sh 真跑一遍」实际是「用 bash 跑」，而检查项恰恰是 bash 专有语法，**门禁意义归零**。
  2. bash 下 `cnb_sourced` 走 `BASH_SOURCE` 分支，但**调用点在片段顶层**（不是在被测脚本内部）：
     bash 的 `BASH_SOURCE` 指向**调用方自己**（片段/外层脚本），≠ 被测脚本路径
     → `[ "$_bs" != "$_caller" ]` 恒真 → 「直接执行」被判成「被 source」。
     ISSUE #165 的归一化修复只覆盖了 POSIX 分支，bash 分支的**调用点假设**没兜住。
- **处置**：
  · `sourced-guard.sh`：bash 分支加守卫 —— `BASH_SOURCE` 只有**等于被测脚本**（`$1`）时才作判据，
    否则退到与 POSIX 分支同口径的「路径 + 壳名」比较（并把 `bash`/`zsh` 也加进壳名白名单）。
  · `sh-selftest.sh`：`sh_resolve` 的兜底 `sh` 加**身份自曝**（探测到 bash 时打印告警），
    并优先找真正的 POSIX sh；**不静默**降级。
  · `check-posix-sh.sh`：新增回归用例「**从片段顶层调用** `cnb_sourced` 也判为『执行』」，
    钉住该姿势（dash / bash-as-sh / busybox ash 三种解释器下均须通过）。
- **本地零成本复现**（本仓库验证方式，务必带上）：
  ```bash
  # 造一个「没有 dash、sh -> bash」的 PATH（模拟 CNB 平台构建机）
  mkdir -p /tmp/nodash/bin
  for b in bash cat sed grep printf dirname basename mktemp rm cp cut tr sort wc head tail find xargs git mkdir touch awk; do ln -sf "$(command -v $b)" /tmp/nodash/bin/$b; done
  ln -sf /usr/bin/bash /tmp/nodash/bin/sh && rm -f /tmp/nodash/bin/dash
  env PATH="/tmp/nodash/bin" bash scripts/cnb/check-posix-sh.sh   # 修复前必红、修复后全绿
  ```
  ⚠️ 只改 `PATH` 不够：`/usr/bin` 里还有 `dash`，必须把 `/usr/bin` 从 PATH 里**摘掉**，
  否则 `command -v dash` 照样命中，复现不出来。
- **教训**：`sh_resolve` 这类「解释器解析」的兜底分支必须**自证身份**；
  凡是依赖 `BASH_SOURCE`/`$0` 的判定，都要问一句「**调用点在哪一层**」——
  只有「在被测脚本内部调用」时 `BASH_SOURCE` 才等于被测脚本。

## apk 装包**不能写版本号**（2026-09-20，ISSUE #180 / 构建 cnb-338-1k2u43apv）
- **症状**：fork `master` push 的 `lint-check` **5.5s** 判红，后续 stage 全 skipped。
  日志末段（v3.20/community/aarch64）：
  ```
  WARNING: The repository tag for world dependency 'pnpm@12.1.0' does not exist
  ERROR: Not committing changes due to missing repository tags.
  ERROR: process "/bin/sh -c ... apk add --no-cache \"pnpm@${PNPM_VERSION}\" ..." did not complete successfully: exit code: 99
  [lint-check] 工具链镜像构建失败
  ```
- **根因**：`docker/dev/Dockerfile.lint` 的阶段 1（#163 加的「独立 alpine 阶段 + apk 装 pnpm」）
  写成了 `apk add --no-cache "pnpm@${PNPM_VERSION}"`，而 `PNPM_VERSION=12.1.0` 是**npm 侧**口径。
  apk 的 `pkg@version` 语义是「world 依赖钉到某个 **alpine 仓库版本**」，不是「大于等于」。
  ⚠️ 更关键：**alpine:3.20 仓库里根本没有 `pnpm` 这个包**。
- **线上核实过的事实（别再靠猜）**：
  · `v3.20/community/{aarch64,x86_64}`：无 `pnpm`；`/alpine/v3.20/community/aarch64/pnpm-*.apk` → **404**
  · `v3.21/community`：`pnpm` = **9.15.9-r0**；`v3.22/community`：**10.9.0-r0**；`edge/community`：**11.27.0-r0**
  · npm registry：`pnpm@12.1.0` **确实存在**（latest 12.5.1）→ 所以 `npm install -g pnpm@12.1.0` 是对的，错的只是 apk 侧写法
- **处置**：
  1. `Dockerfile.lint` 阶段 1 改为 `apk add --no-cache pnpm`，并加 alpine 3.20 的兜底
     `|| apk add --no-cache --repository="${APK_COMMUNITY_MIRROR:-https://${ALPINE_MIRROR}/alpine}/v3.20/community" pnpm`
     （Alpine 允许临时指定仓库，不必整体升级基础镜像 tag）；顺手删掉 `ARG PNPM_VERSION`。
  2. `check-dev-multistage.sh` 新增 **7.10 反向断言**：扫可执行行（跳过注释，注释里正解释这个坑）
     出现 `apk add ... <pkg>@<版本>` 即判红 —— 真跑门禁验证过「注入坏样本→红、恢复→绿」。
  3. `.cnb/checks.yml`：删掉误导性注释「与 dev 构建阶段共用同一 pnpm 版本」，
     并**明确不再**向 `docker build` 传 `PNPM_VERSION`；注明 lint-frontend 的 `pnpm@12.1.0`
     是 npm 侧唯一权威口径（node 镜像里 `npm install -g` 提供，与 apk 包版本无关）。
- **口径收敛（重要）**：需要**精确 pnpm 版本**的地方只有一个 —— 校验脚本
  `.cnb/checks.yml` 的 `npm install -g pnpm@<版本>`；工具链镜像里的 pnpm 只用于
  **预热前端依赖层**（`pnpm install --frozen-lockfile`），不参与构建命令
  （lint-frontend 用 node 镜像自己的 pnpm；dev/release 前端构建走 `npm ci`），
  两者**不必一致**：node_modules 由 `frontend/management/package-lock.json`
  （`lockfileVersion: 3`，npm 侧）决定，与 pnpm 大版本无关。
- **通用规则**：`apk add` 只写包名；要精确版本一律走 npm 侧 `npm install -g`。
  引入任何「写死版本号」的依赖前，先**联网核实该版本在目标仓库里存在**
  （本仓库验证姿势：拉 `APKINDEX.tar.gz` 解包后 `awk -F: '$1=="P"'` 列包名，比翻网页稳）。

## 官网（VitePress）构建不依赖 git（2026-09-28，构建 cnb-ee2-1k3jfl2ia）
- **症状**：master push 的 `website` 线 `构建官网 (VitePress)` stage 判红，报错
  `[vitepress] spawn git ENOENT`（`Build failed in ~190ms`），四条镜像线全绿。
- **根因**：VitePress 的 `themeConfig.lastUpdated`（「最后更新于」）在**构建期**
  会对每个页面调 `git log -1 --pretty="%ai" <file>`（源码 `getGitTimestamp` →
  `cross-spawn("git")`）。官网构建跑在 `node:22-alpine` 容器里，该镜像**没有 git**，
  spawn 直接 ENOENT，`child.on("error", reject)` 把整次 build 打挂。
- **判定要点**：四个镜像本绿、只官网线红 → 与代码无关；`ENOENT` 是「找不到可执行文件」
  而非 git 命令报错 —— 即**缺 git 二进制**，不是缺 .git 仓库。
- **修复（已落地，两处）**：
  1. `frontend/vitepress/.vitepress/config.mts`：`themeConfig.lastUpdated` 改为 `false`。
     光靠页面 frontmatter 加 `lastUpdated: false` 是打地鼠（漏一个页面就复现），
     必须配置级关闭才能让 `includeLastUpdatedData=false`、整体跳过 getGitTimestamp。
  2. `scripts/cnb/site-build.sh`：容器构建命令里加「有 git 就打印版本、没有就明确说明
     不依赖 git」的兜底自检，同类问题在日志第一屏可见。
- **不要只补 git 二进制**：即使 `apk add git`，容器里挂的是 `-v $PWD/frontend/vitepress:/site`，
  只是子目录、**没有 .git 仓库**，`git log` 返回 `fatal: not a git repository`，
  时间戳恒为 0 —— 装了也没意义（构建能过，但「最后更新于」是假数据）。
- **回归验证姿势**：本地用「PATH 里只有 node 没有 git」跑
  `node ./node_modules/vitepress/bin/vitepress.js build`，能精确复现 ENOENT 并验证修复。
