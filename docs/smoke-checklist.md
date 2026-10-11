# GoPanel 重构回归清单

> 阶段 0 建立，作为每阶段迁移的"硬尺子"。当前状态对应 webcore 移除完成（2026-09-16）。
> 状态：☐ 未验证 / ☑ 通过 / ✗ 失败 / — 不适用（该功能未纳入新架构）

## 基础

- [x] 启动：`gopanel --config config/config.toml` 正常监听，日志结构化（zap）
- [x] 健康检查：`GET /healthz` 返回 ok
- [x] 优雅退出：SIGTERM 后连接排空
- [x] 版本：`gopanel --version` 输出构建版本
- [x] 配置：宿主机 TOML 生效；`GOPANEL_DB_*` 环境变量覆盖生效（容器形态）
- [x] 前端 SPA：`e.NoRoute(frontend.Handler())` 静态服务（go:embed + 磁盘优先）

## 安装向导

- [x] 首次启动进入安装页，初始化数据库后可直达登录页
- [x] 安装完成后写入 config.toml（宿主机）
- [x] GORM AutoMigrate 建表成功

## 登录与安全

- [x] 管理员登录（密码 bcrypt 校验 + 旧库 sha256 兼容）
- [x] 验证码（base64Captcha）
- [x] 会话（scs/v2，文件存储）+ 登出
- [x] 权限：未登录访问业务 API 被 401 拒绝（middleware.AuthRequired）
- [x] IP 白名单中间件（KV 存储，登录/安装/登出豁免）
- [x] CORS 中间件（KV 覆盖 + 启动配置兜底）
- [x] 登录失败锁定黑名单（进程内存）与解锁 API

## 核心业务

- [x] 上游节点：列表/新增/编辑/删除/扫描
- [x] 反向代理：CRUD/视图/启停
- [x] 主机节点：CRUD/连通性检测/状态监控（1m 间隔）
- [x] 证书：托管/申请（HTTP-01、DNS-01、ACME）/续签调度
- [x] SSH：状态/重启/密钥管理/root 登录/白名单/登录日志
- [x] DNS 账号：CRUD/解析记录
- [x] 应用商店：仓库/应用/安装/卸载
- [x] 防火墙：规则 CRUD/开关/后端状态
- [x] 端口：监听端口列表/详情（/proc/net + inode 属主）
- [x] 系统信息：环境/指标/概览/监听端口（Statfs 双实现）
- [x] 升级：检查/忽略/下载/进度/重启（binary/docker/manual）
- [x] 堡垒机：主机 CRUD/连通性/安全码门禁/导入导出（zip）

## 系统设置

- [x] CORS 跨域设置：查询/保存/重置（立即生效）
- [x] 服务路径：nginx/caddy 路径探测/自定义/重置
- [x] 配置同步：本地↔库双向增量（nginx/caddy 解析、Caddyfile 导出）
- [x] IP 白名单：列表/新增/删除/当前 IP

## 数据兼容

- [x] 旧库（webcore dbschema 建表）数据可读可写（表结构保持）
- [x] 旧库密码哈希（sha256+salt）可登录（固定哈希回归测试）

## 工程门禁

- [x] `go build ./...` 全量通过（本机 + linux/amd64 交叉编译）
- [x] `go vet ./...` 通过
- [x] `go run ./tool/checkline --max-lines 300 . internal` 通过（≤300 行）
  > 口径变更（2026-09-30，ISSUE #251）：单文件上限由 250 放宽到 300，与 `.golangci.yml`
  > 的 `funlen.lines` 同源；CI 侧在 `.cnb/checks.yml` 的 `LINT_CMD` 显式传 `--max-lines 300`。
- [x] `gofmt -l .` / `goimports -l .` 无输出
- [ ] `golangci-lint run` 通过（v2.14.0）—— **存量 114 项待处理**
  > ISSUE #29 起 CI 会真跑，不再是「未安装即跳过」；2026-10-06（ISSUE #38）起
  > 由 gvt 官方检查镜像（check-backend / check-frontend，统一用 **`:latest`**）自带工具链。
  > 首次真跑的结果：errcheck 50 / unused 30 / staticcheck 22 / funlen 10 / govet 2。
  > 清单见该 Issue 的评论，逐项修完之前这条为未勾选。
- [ ] `gosec ./...` 通过 —— **存量 339 项待处理**
  > 规则分布：G115 116 / G304 75 / G104 53 / G301 28 / G306 21 / G302 11 / G101 9 / 其余。
  > G101 需人工确认是否是误报（多为配置结构体字段名命中凭据模式）。
- [ ] `govulncheck ./...` —— **已开回**（2026-10-09，ISSUE #100）
  > 原先是关的（2026-10-09 用户拍板先关，ISSUE #205），现在开回来了 ——
  > 因为当时的**唯一**阻塞点已经消失。
  > 当时为什么关：报的是 **Go 标准库**漏洞（os / net/http / html/template /
  > net/textproto / crypto/tls…），修复版本 **1.27.2**；而当时钉的检查镜像
  > （`check-backend:1.2.4`）内置 **go1.27.1**、`GOTOOLCHAIN=local` ——
  > **本仓库改代码一条都解不掉**，13 条全算可达，却每天记在每个 PR 头上
  > （ISSUE #205 / PR #89 五轮）。
  >
  > 现在为什么能开：ISSUE #100 把检查镜像升到 **1.3.0**，它内置的 Go 是
  > **1.27.2**（实测读镜像 config 的 `GOLANG_VERSION`）—— 修复版本就在镜像里。
  > 当时的「四步开回来」已逐条做完：
  > 1. gvt 侧发了内置 go1.27.2 的检查镜像（1.3.0）✓（且 staticcheck v0.8.1 /
  >    gosec / golangci-lint 都能读 go1.27 的 export data，不会重演旧的净亏）；
  > 2. 升 `.cnb/env.yml` 的 `GVT_CHECK_BACKEND_IMAGE` / `GVT_CHECK_FRONTEND_IMAGE` 到 1.3.0 ✓；
  > 3. `GVT_SKIP_CHECKS` 置空，`GVT_CHECK_MIN_GO` / `GO_TOOLCHAIN_PATCH` /
  >    `go.mod` 的 go 指令一起挪到 1.27.2 ✓；
  > 4. `.gvt/hook/backend/backend.toml` 的 `[govulncheck]` 改回 `enabled = true`，
  >    并摘掉它与 `go.mod` 里的「已关闭」注释 ✓。
  >
  > 口径（2026-10-10，ISSUE #102 起）：`go.mod` 的 go 指令由**依赖要求的最高版本**
  > 决定，现在是 **`go 1.26.3`**（取自 `gitee.com/liumou_site/ssh-guardian` v1.5.7，
  > 全量依赖里最高的那一个）。它**不再等于**镜像内置的补丁版（1.27.2）——
  > 旧口径要求两者相等，等于把 go 指令绑死在检查镜像上，镜像一升级就得跟着抬，
  > 于是被抬到了 1.27.2，而依赖其实只要 1.26.3（ISSUE #102 的返工起点）。
  >
  > 现在只有两条上界（都由 `scripts/cnb/check-dev-multistage.sh` 的 C.2.1.2 判）：
  > - go 指令 **≤** 镜像内置的 Go（1.27.2）—— 声明高过镜像，govulncheck 就把
  >   标准库漏洞全算可达，而修它们要的正是镜像里没有的工具链，本仓库改不动；
  > - go 指令 **=** 依赖要求的最高版本 —— 高于是无谓抬高编译门槛，低于则编译直接
  >   报 `module requires go >= x.y.z`。
  >
  > 不变的仍是：govulncheck 拿 go 指令去对每个漏洞的 `Fixed in`，所以**把 go 指令
  > 往上提**不是修漏洞、而是抬高安全基线。升 `go.mod` 依赖一个都不管用 ——
  > 要换的是**镜像里的 Go 补丁版**，镜像归 https://cnb.cool/liumou_site/gvt 出。
  >
  > ⚠️ 「最近核对的 latest 镜像内置 go1.27.2」这句话**不是给人读的，是给门禁读的**：
  > 该门禁会把它与 `.cnb/env.yml` 的 `GVT_CHECK_MIN_GO` 对照，两边不一致就判红。
  > 检查镜像统一用 `:latest`，远端随时可能推进 —— 这句话记的是**最近一次核对的**
  > 内置版本，不是「钉住的」版本。改基线时必须三处一起动：`.cnb/env.yml` 的
  > `GVT_CHECK_*_IMAGE`（仍是 `:latest`）、这句话、以及 `GVT_CHECK_MIN_GO` 本身。
  >
  > 试过的三条路，前两条不解决、第三条是错的（记下来省一次重复踩）：
  > 1. 把 `go.mod` 的 go 指令提到 1.27.2 + `docker run -e GOTOOLCHAIN=auto`
  >    （让容器就地拉 1.27.2 工具链）—— govulncheck 确实全绿，**但**当时镜像里的
  >    staticcheck / gosec / golangci-lint 是**用旧 Go 构建的**，读不了 go1.27 的
  >    export data（`version 5 is greater than maximum supported version 4`），
  >    3 项原本通过的检查连带判红 —— 一进一退是净亏。
  > 2. **钉死镜像版本标签**（`latest` → `1.2.4`，见 `.cnb/env.yml` 的
  >    `GVT_CHECK_*_IMAGE`）—— 这条解决的是「同一提交两次结论不同」，**不是**漏洞：
  >    1.2.4 内置的仍是 go1.27.1（实测 `go version`，不是抄发版说明）。
  > 3. **把 `go.mod` 的 go 指令往上提**（对齐漏洞的 `Fixed in`，让 govulncheck 变绿）——
  >    **这条是错的，别再走**：go 指令是**声明**，不是工具链；提出去只会让
  >    govulncheck 按更高的基线去判定，而越高的基线镜像越给不出，于是红得更彻底，
  >    还会顺带把 staticcheck / gosec / golangci-lint 拖下水（见第 1 条）。
  >    这条由 `scripts/cnb/check-dev-multistage.sh` 的 C.2.1.2 节直接判红。
  >
  > 另：`golang.org/x/net` 已升到 v0.60.0，清掉 5 条可达的**模块**漏洞；
  > 还有 2 条不可达的模块漏洞（`golang.org/x/crypto/openpgp`、间接依赖的旧
  > `mongodb`）属依赖清理项。
  >
  > ⚠️ 开回后**首次真跑**若仍有报错，先看是不是**模块**（非标准库）漏洞 ——
  > 那类要升 `go.mod` 依赖，与本条无关；标准库那 13 条应随 1.3.0 镜像整体消失。

- [x] `go test ./...` 全部通过
- [x] 依赖活跃度：全部为近半年活跃主流库（gin/gorm/viper/scs/casbin 等）
- [x] webcore 生态零残留：`go list -m all` 无 coscms/webx-top/admpub/nging

## 未纳入（— 不适用）

- [ ] — 计划任务/备份/文件管理/通知（webcore 内建模块，新架构未含；如需要按域另行建设）
- [ ] — nging-plugins 插件体系（已随 webcore 移除；各插件能力已整包迁移至 internal/service 对应域）
