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
- [x] `go run ./tool/checkline --max-lines 300 internal cmd` 通过（≤300 行）
  > 口径变更（2026-09-30，ISSUE #251）：单文件上限由 250 放宽到 300，与 `.golangci.yml`
  > 的 `funlen.lines` 同源；CI 侧在 `.cnb/checks.yml` 的 `LINT_CMD` 显式传 `--max-lines 300`。
- [x] `go test ./...` 全部通过
- [x] 依赖活跃度：全部为近半年活跃主流库（gin/gorm/viper/scs/casbin 等）
- [x] webcore 生态零残留：`go list -m all` 无 coscms/webx-top/admpub/nging

## 未纳入（— 不适用）

- [ ] — 计划任务/备份/文件管理/通知（webcore 内建模块，新架构未含；如需要按域另行建设）
- [ ] — nging-plugins 插件体系（已随 webcore 移除；各插件能力已整包迁移至 internal/service 对应域）
