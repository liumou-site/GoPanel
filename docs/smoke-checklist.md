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
  > 由 gvt 官方检查镜像（check-backend / check-frontend）自带工具链。
  > 首次真跑的结果：errcheck 50 / unused 30 / staticcheck 22 / funlen 10 / govet 2。
  > 清单见该 Issue 的评论，逐项修完之前这条为未勾选。
- [ ] `gosec ./...` 通过 —— **存量 339 项待处理**
  > 规则分布：G115 116 / G304 75 / G104 53 / G301 28 / G306 21 / G302 11 / G101 9 / 其余。
  > G101 需人工确认是否是误报（多为配置结构体字段名命中凭据模式）。
- [ ] `govulncheck ./...` 通过 —— **卡在检查镜像的 Go 工具链（基线未达）**
  > 这条**不是本仓库能修的**：报的是 **Go 标准库**漏洞（os / net/http /
  > html/template / net/textproto / crypto/tls…），修复版本 **1.27.2**；
  > 当前钉的镜像内置 go1.27.1（镜像 `GOTOOLCHAIN=local`，不会去下别的工具链）。
  > 口径是「**`go.mod` 的 go 指令 == 镜像内置的补丁版**」（现在是 `go 1.27.1`）：
  > govulncheck 拿 go 指令去对每个漏洞的 `Fixed in`，所以**把 go 指令往上提**
  > 不是修漏洞、而是把「镜像里没有的那一版工具链」声明成基线 —— 声明越高，
  > 可达的标准库漏洞越多，且一条都修不掉。反过来（go 指令低于镜像）也一样红，
  > 那等于放着镜像里已有的修复不要。两边都红，只有相等才过。
  > 升 `go.mod` 依赖一个都不管用 —— 要换的是**镜像里的 Go 补丁版**，
  > 镜像归 https://cnb.cool/liumou_site/gvt 出。
  >
  > ⚠️ 「当前钉的镜像内置 go1.27.1」这句话**不是给人读的，是给门禁读的**：
  > `scripts/cnb/check-dev-multistage.sh` 会把它与 `.cnb/env.yml` 的
  > `GVT_CHECK_MIN_GO` 对照，两边不一致就判红。上一轮只有说明、没有事实源，
  > 结果是同一件事被从头重新排查一遍（PR #89）——现在改口径必须三处一起动：
  > 镜像 tag（`.cnb/env.yml` 的 `GVT_CHECK_*_IMAGE`）、这句话、以及基线本身。
  >
  > 现状（13 条，均可从本仓库代码可达）：min/max/syscall 各 1、crypto/tls 1、
  > net/http 1、os 1、html/template 2、net/http/internal/http2 1、
  > net/textproto 1…… 全列在 `.gvtLog/root/govulncheck.log`。
  >
  > 试过的三条路，前两条不解决、第三条是错的：
  > 1. 把 `go.mod` 的 go 指令提到 1.27.2 + `docker run -e GOTOOLCHAIN=auto`
  >    （让容器就地拉 1.27.2 工具链）—— govulncheck 确实全绿，**但**镜像里的
  >    staticcheck / gosec / golangci-lint 是**用旧 Go 构建的**，读不了 go1.27 的
  >    export data（`version 5 is greater than maximum supported version 4`），
  >    3 项原本通过的检查连带判红 —— 一进一退是净亏。
  > 2. **钉死镜像版本标签**（`latest` → `1.2.4`，见 `.cnb/env.yml` 的
  >    `GVT_CHECK_*_IMAGE`）—— 这条解决的是「同一提交两次结论不同」，**不是**漏洞：
  >    1.2.4 内置的仍是 go1.27.1（实测 `go version`，不是抄发版说明）。
  >
  > 3. **把 `go.mod` 的 go 指令往上提**（对齐漏洞的 `Fixed in`，让 govulncheck 变绿）——
  >    **这条是错的，别再走**：go 指令是**声明**，不是工具链；提出去只会让
  >    govulncheck 按更高的基线去判定，而越高的基线镜像越给不出，于是红得更彻底，
  >    还会顺带把 staticcheck / gosec / golangci-lint 拖下水（见第 1 条）。
  >    这条由 `scripts/cnb/check-dev-multistage.sh` 的 C.2.1.2 节直接判红。
  >
  > 结论：**等 gvt 侧发一个内置 go1.27.2（+ 同版本工具链）的检查镜像**。
  > 那一天的动作固定三步：把 `.cnb/env.yml` 的两个 tag 往上挪一档 →
  > 把 `GVT_CHECK_MIN_GO` 与 `GO_TOOLCHAIN_PATCH` 挪到新基线 → 改本段这句话。
  > 若新镜像的补丁版已够高，同一提交里把 `go.mod` 的 go 指令抬到同一档（否则
  > 就还是「声明低于镜像」，C.2.1.2 判红）。**除此之外本仓库代码不动。**
  > 另：`golang.org/x/net` 已升到 v0.60.0，清掉 5 条可达的**模块**漏洞；
  > 还有 2 条不可达的模块漏洞（`golang.org/x/crypto/openpgp`、间接依赖的旧
  > `mongo-driver`）属依赖清理项。
- [x] `go test ./...` 全部通过
- [x] 依赖活跃度：全部为近半年活跃主流库（gin/gorm/viper/scs/casbin 等）
- [x] webcore 生态零残留：`go list -m all` 无 coscms/webx-top/admpub/nging

## 未纳入（— 不适用）

- [ ] — 计划任务/备份/文件管理/通知（webcore 内建模块，新架构未含；如需要按域另行建设）
- [ ] — nging-plugins 插件体系（已随 webcore 移除；各插件能力已整包迁移至 internal/service 对应域）
