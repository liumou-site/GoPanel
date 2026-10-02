更改记录按时间从近到远填写在此文件内

### 2026-10-02（SSH 守护重构为面板内置功能模块：进程内监控循环，移除独立 systemd 服务）

1. 需求：守护不需要作为独立服务（ssh-guardian.service），内置到 gopanel
   作为一个功能模块即可——开 / 关 / 重启全部在面板内完成，面板重启后按
   开关状态自动恢复监控。

2. 实现（internal/service/sshguard 重写）：
   - 库的 model.Start 循环不可停止（for 无退出条件），改用其导出原语
     （CheckAndRestartService / MkdirRun / RestoreSSH* / CreateSshService /
     RestartSshdService / DefaultBackupStart / CheckAndCopyBackup）在面板内
     组装可启停的监控循环（loop.go）：开启即启动、关闭即停止（stop 通道 +
     5 秒超时不阻塞管理接口）、重启 = 停止后按 config.toml 重载再启动；
   - 开关持久化在面板 KV（sshguard/enabled），`Boot()` 随面板启动恢复监控
     （server.go 后台 goroutine），替代原独立服务的开机自启；
   - 日志改为模块内环形缓冲（最近 200 条，时间倒序），/ssh/guardian/logs
     数据源由 journalctl -u ssh-guardian 切换到该缓冲；
   - 状态语义：registered（服务已安装）→ initialized（config.toml 存在），
     running → 监控循环运行中，uptime → 本次循环运行时长，删除
     active_state；前端 GuardianTab 同步改版（配置初始化 / 监控状态 /
     开机自动恢复三行 + 按钮文案）；
   - 兼容清理：Enable / Boot 时幂等移除旧版本残留的 ssh-guardian.service
     （旧单元 ExecStart 指向面板二进制，残留会在重启后被 systemd 拉起造成
     端口冲突）；
   - 删除守护模式入口：daemon.go（DaemonModeRequested / RunDaemon）与
     app 启动编排的分发逻辑——面板二进制不再需要「兼任守护进程」。

3. 库依赖保持 ssh-guardian v1.5.4：InitConfig 库模式（CreateService=false）
   只写 /etc/ssh-guardian/config.toml；监控原语全部为导出 API。

4. 验证：go build ./... / go vet / go test ./... 全绿（新增用例：开关持久化、
   日志环形缓冲截断、未初始化状态装配；守护配置路径改为变量注入以隔离
   本机残留状态）；前端 tsc / oxlint / prettier 通过。

### 2026-10-02（适配 ssh-guardian v1.5.4：修复 systemd 无 HOME 环境开启守护失败）

1. 现象：systemd 部署的面板点「开启 SSH 守护」报 `创建服务失败: failed to
   create service file: failed to get user home directory: $HOME is not defined`
   —— glsm 生成单元文件前会在用户主目录写临时文件（os.UserHomeDir），
   systemd 服务的极简环境没有 HOME，直接失败。

2. 上游修复（ssh-guardian v1.5.4）：
   - 新增 `model.EnsureHomeDir`：HOME 不可解析时以 root 权限按
     `/root` → `/tmp` 顺序兜底设置，已内置到 `CreateSshGuardianService`
     建单元之前，面板无需自行处理环境变量；
   - `InitConfigParams` / `StartParams` 新增 `CreateService`（默认 false =
     库模式）：库集成方默认只写配置不建 systemd 单元，守护循环由宿主进程
     承载。

3. 面板适配：
   - `Enable` 显式传 `CreateService: true`，保持「InitConfig 生成单元 +
     Start/Enable 启动自启」的既有流程（HOME 修复随上游内置生效）；
   - 守护模式 `RunDaemon` 维持默认库模式：进程内只跑监控循环，不重复
     创建 / 覆盖单元（注释已锁定该语义）。

4. 验证：`go build ./...` / `go vet` / sshguard 触达包用例全绿；真机冒烟
   `gopanel -port 22 -lang zh` 正确进入库模式守护循环（日志确认
   "Library mode: ... monitoring runs inside host process"）。

### 2026-10-02（网站管理改为库与磁盘双向同步：启动扫描纳管外部站点，去掉「落盘」只剩启停）

1. 需求：服务管理能检测到某服务下的站点（磁盘上有配置文件），但网站管理
   列表为空——列表只读面板库，而站点若是手工 / 其他工具创建的从未入库。
   参考 1Panel 站点管理模型（建站即写盘、库即事实、启停即改配置）重构。

2. 磁盘 → 库（扫描纳管）：
   - 新增 `internal/service/proxy/sitesync.go`：遍历 `webserver.Targets()`
     已安装目标（native + docker），经 servicemgr 解析站点片段
     （域名 / 端口 / 根目录 / 反代后端 + 来源文件），按
     （deploy_target + conf_file）键入库或刷新；只纳管站点片段目录下的
     `*.conf` 文件，主配置内嵌站点（如 Caddyfile）无法按站点粒度管理，
     跳过计数；
   - 失效清理：记录对应的配置文件在磁盘上已消失（含 `.disabled` 改名路径）
     时删除记录——面板自己写出的 `.caddyfile` 片段即使扫描清单未覆盖也因
     「文件仍存在」而保留；
   - 面板创建的站点不反向覆盖：仅备注为「扫描导入」的记录按磁盘刷新字段，
     面板站点以库为源头（面板负责渲染写盘），避免解析往返把默认值写坏；
   - 启动即扫（server.go 后台 goroutine）+ 手动入口 `POST /proxy/scan`
     （前端「扫描同步」按钮），`syncMu` 串行化避免并发重复导入。

3. 库 → 磁盘（即时写盘，去掉落盘概念）：
   - 新增 / 编辑站点立即渲染写出目标服务并重载（`ApplySite` 内联进
     Create / Update）：创建写盘失败回滚建站记录（库不留无文件的站点）；
     站点改名导致文件名变化时清理旧文件并补充重载；遗留草稿（conf_file
     为空）支持补选目标首次写出；
   - 新增 `webserver.SetSiteEnabled`：停用 = 配置文件改名 `<原名>.disabled`
     （不再匹配 include/import 通配即下线）+ 检查 + 重载，检查未通过回滚
     改名；`POST /proxy/{id}/toggle` 驱动，库状态与实际文件路径同步回写；
   - 移除「落盘」入口：删 `POST /proxy/{id}/apply`、`POST /proxy/apply-all`
     路由与 handler、`ProxyDeployModal`、`MarkDeployed`；新增网站表单增加
     「部署服务」必选下拉（编辑时锁定沿用原目标），列表状态列改为行内
     启停开关；原「从本地配置初始化」「落盘部署」按钮由「扫描同步」替代
     （configsync 的 import_local API 保留未动）。

4. 验证：`go build ./...` / `go vet` / 触达包 `go test` 全绿；前端
   tsc / oxlint / prettier 通过；swagger 同步重生成。

### 2026-10-02（适配 ssh-guardian v1.5.3：误判「编译安装」根因修复 + 面板兼任守护程序）

1. 背景：开启 SSH 守护报「检查源路径失败: Source path does not exist: 」（空路径）。
   上游 v1.5.2 的 `IsDefault` 靠 `ssh -V` 与包管理器版本**全等比对**判断是否系统包
   安装，Debian 的 `1:9.6p1-2` 完整包版本串永远比不中，误判成「编译安装」后直接
   使用调用方传入的 `Source`（面板当时没传，空串）→ `CheckSourcePath("")` 必炸。

2. 上游 v1.5.3 的关键变化：
   - `IsDefault` 重写：编译安装软链特征 → 包管理器归属（dpkg/rpm/pacman）→
     **归一化**版本比对 → 标准路径兜底，链路里的空版本/完整包版本都能比中；
   - `InitConfigParams` / `StartParams` 新增 `InstallPath`：留空时**不再把调用者
     二进制复制到 /usr/sbin/ssh-guardian**，systemd 单元 ExecStart 直接使用面板
     二进制并追加 `-port <N> -lang <zh|en>` 参数；
   - 还原逻辑增加危险路径校验（拒绝空路径与 `/`，备份目录必须存在）。

3. 面板侧适配：
   - `sshguard.Enable` 补传 `Source`（取 sshd_config 实际所在目录，编译安装形态
     生效）与 `Target`（`/usr/local/.ssh`，上游命令行默认值——为空会生成非法的
     `backup_dir = ""` 配置，LoadConfig 校验必拒）；
   - 新增守护模式入口（`sshguard/daemon.go` + app 启动编排第 0 步）：启动参数含
     裸 `-port`（守护单元固定追加，面板自身参数约定一律 `=` 连接，不会误伤）或
     可执行文件名为 ssh-guardian 时，进入 `RunDaemon` 守护循环而非 Web 面板，
     否则守护单元会把面板再拉起一个实例。日志走库内语言管理器落 journald
     （即面板「SSH 守护日志」的数据源），刻意不初始化面板 zap 日志。

4. 验证：`daemon_test.go` 覆盖判定与参数解析（含 `-p` / `-port=` 不误伤）；
   真机 e2e：`gopanel -port 22 -lang zh` 进入守护循环（新版 IsDefault 正确识别
   系统包安装、源路径落 /etc/ssh），`gopanel -version` 正常走面板流程；
   `go build ./...` / `go vet` / 触达包 `go test` 全绿。

### 2026-09-30（ISSUE #268：配了下载代理后，面板内升级一律被自己的准入校验拦下）

1. 现象：开发通道已正确识别新构建（`provider_meta.go:248`
   「开发通道发现新构建」），但点「下载」立即 400：
   `{"code":400,"message":"下载地址不在允许的发布来源内","path":"/api/upgrade/download"}`。

2. 根因：生成端与准入校验端**各拼了一遍代理地址，拼法不一致**。
   - 生成端（`assetURL` / `setDevDownloadURL`）拼的是
     `代理前缀 + 完整目标地址`，如
     `https://gh-proxy.example.com/https://cnb.cool/.../releases/download/dev/x.tar.gz`；
   - 校验端 `allowedPrefixes()` 却拼成 `代理前缀 + 发布来源前缀`，
     即 `代理前缀 + /download/v` —— 它把「来源前缀」当成相对路径，于是得到
     `https://gh-proxy.example.com/https://cnb.cool/.../releases/download/v`。
   两者拼接结果不相等，自家生成的地址自然过不了自家校验（ISSUE #242 的
   `--proj-name` 同类：纯看代码正文抓不到，只有把整条链路跑一遍才暴露）。
   `ISSUE #238` 把 dev 标签由 `v<版本>` 改为固定 `dev` 后，稳定通道也一并踩中
   —— 校验端写死的 `/download/v` 已与真实路径 `/download/dev` 脱节。

3. 改法：让拼接口径**只有一个出处**。
   - `releaseBasePrefix()` 统一给出发布来源前缀（`DownloadBase`，留空用
     站点发布页地址 `Endpoints().DownloadURL("", "")`，即
     `.../releases/download`），不再写死 `/v`；
   - `proxiedPrefix(target)` 统一按「前缀式代理」拼 `代理前缀/target`；
   - `assetURL`（稳定通道）与 `devDownloadURL`（开发通道，标签 `dev`）
     都走这两个函数，`allowedPrefixes()` 也只放行「来源前缀 + 其代理形态」，
     生成端与校验端从此不可能再漂移。

4. 验证：`download_e2e_test.go` 新增 `TestEnsureDownloadableAllowsOwnGeneratedURL`
   —— 对【默认来源 / 默认+代理 / 自定义来源 / 自定义+代理 / 代理尾斜杠】
   五种配置，断言 `assetURL` 与 `devDownloadURL` 的产出都过得了
   `ensureDownloadable`；把修复回退后该用例对五种配置全部失败
   （报的正是线上那句「下载地址不在允许的发布来源内」），确认复现有效。
   `TestEnsureDownloadableStillRejectsForeignHost` 守住放行边界：
   陌生主机、以及「用自家代理转发到陌生目标」仍一律拒绝。
   `gofmt` / `go vet` / `go build ./...` 全绿；
   `go test ./internal/service/upgrade/` 仅 `TestRollbackSwap` 失败 ——
   该用例在本次改动前（`git stash` 后重跑）同样失败，属既有问题，未引入新红。

### 2026-09-30（ISSUE #265：登录页背景支持上传图片或外链 URL）

1. 诉求：登录页要能换成自定义背景图 —— 既要**上传本地面板**，也要能填
   **图片 URL**（外链 CDN / 图床），并能控制表单区域的遮罩浓度。

2. 断点（改前的实际行为）：前端其实早就预留了这条链路 ——
   `useLogin.ts` 的 `loginBackgroundStyle` 会读 `LoginBgInfo` 并画背景，
   类型里也留了 `opacity` 字段，**只有后端是空壳**：
   `GET /api/auth/login-bg` 恒返回 `{"on": false}`，且没有任何写入接口，
   所以这条链路从上线起就永远走不到。字段口径也对不上：
   后端 `mask`（0-100）在前端被当 `opacity` 用。

3. 改法（与既有设置组同构，配置存 KV `system.login_bg`）：
   - **后端服务** `internal/service/settings/login_bg*.go`：
     配置读写（沿用自定义 DNS 的「KV + 内存缓存」写法）、图片落盘
     `data/settings/login-bg/`、上传校验、状态组装；
   - **上传安全**：内容魔数嗅探（不信扩展名与 Content-Type）、8MB 上限、
     写临时文件再原子改名、换图删旧文件、文件名带时间戳（绕开浏览器缓存）；
   - **URL 校验**：仅 http/https 与站内绝对路径，挡掉 `javascript:` /
     `data:` / 协议相对地址 `//evil.com`（要写进 CSS `url()`，必须防注入）；
   - **接口**：管理端 `GET/POST/DELETE /api/manager/settings/login-bg` +
     `POST .../upload`；登录页公开 `GET /api/auth/login-bg` 与
     `GET /api/auth/login-bg/image`（图片二进制，带 ETag）；
   - **安全入口白名单**：两个公开接口进 `entranceWhitelist` ——
     拦截提示页在**未携带入口**时渲染，被拦的话管理员会看到
     「设置了但永远不生效」；
   - **前端**：系统设置新增「登录背景」Tab（上传/URL 切换、遮罩滑杆、
     效果预览、清除背景），登录页改为**先探测图片可用**再应用背景 ——
     外链失效时回退内置光斑背景，而不是留一层孤立的纯黑遮罩。

4. 验证：`go vet ./internal/...`、`go test ./internal/...`、
   前端 `typecheck` + `lint` + `build` 全绿；本地 SQLite 起真实服务跑通
   「填外链 → 上传图片 → 未登录读配置 → 读图片 → 清除」，并核对
   非图片内容、`.txt`、非法 URL、无入口访问等拒绝路径。

### 2026-09-30（ISSUE #238 续：面板内升级同步压缩包口径，去掉旧格式兼容）

1. 诉求：上一轮（PR #254）把 Release 附件改成 `.tar.gz` 后，**面板内的
   「检查更新 / 在线升级」没同步** —— 仍在按裸二进制口径拼附件名、下载、校验。
   用户明确口径：**不需要兼容旧的二进制更新实现**，直接按压缩包重做。

2. 断点（改前的实际行为）：
   - `AssetName()` 返回 `GoPanel-linux-amd64` → 下载地址 404；
   - `verifyDownloaded()` 读前 4 字节要 `\x7fELF` → `.tar.gz` 必被拒；
   - `verifyAgainstChecksum()` 找的是 `<附件地址>.sha256`（逐文件），
     而构建侧只产**汇总**的 `SHA256SUMS` → 校验永远静默跳过；
   - 手动上传 `.tar.gz` 同样过不了 ELF 校验。

3. 改法（只认 `.tar.gz`，不留旧格式分支）：
   - `platform.go`：`AssetName()` 改为「裸名 + `.tar.gz`」，
     新增 `BinaryName()` 表示包内裸二进制名，两者同构；
   - `download.go`：下载压缩包 → 比对 `SHA256SUMS` → 解包 → 落盘**解压后的
     裸二进制**（下游 `ApplyPending` / 回滚仍只面对裸二进制，语义不变）；
   - `download_parse.go`：新增 `isGzip` / `extractPackage`（只取包内与附件
     同名的普通文件，找不到即判失败）、`checksumURL` / `checksumOf`
     （解析汇总 `SHA256SUMS`，兼容 `sha256sum` 的 `*文件名` 二进制标记），
     删除旧的 `extractChecksum`；解包体积上限 256MB，防「小包解出超大文件」；
   - `upload.go`：手动上传同样只吃 `.tar.gz`，走同一套解包校验；
     附件名取上传文件名，缺失时按本机架构推断。
   - 旧 tag 的裸二进制附件**不再回退**：面板内在线升级会明确报
     「下载内容不是有效的升级包（.tar.gz）」；`scripts/install.sh` 的
     回退路径**保持不动**（那是另一个消费面，老版本仍可脚本安装）。

4. 验证：`download_e2e_test.go` 用本地 HTTP 服务造 Release 目录做端到端 ——
   正常压缩包下载后落盘内容与源裸二进制逐字节一致、权限可执行、临时文件清理干净；
   校验和不匹配拒收且不落盘；**裸二进制附件被明确拒绝**。
   另补 `TestChecksumOf`（汇总校验和解析）与 `TestExtractPackage`（解包边界）。
   `go vet` / `checkline` / `check-posix-sh` / `check-dev-multistage` 全绿。

5. 文档：`deploy/upgrade.md` 新增「面板内自动升级（二进制部署）」章节，
   说明下载 → 校验 → 解包 → 重启的完整链路与「只接受 `.tar.gz`」的口径；
   前端上传卡片与接口注释同步改为压缩包口径。

### 2026-09-30（ISSUE #238：二进制先压缩再上传发布 + 官网文档同步）

1. 诉求：master push 的 `dev-binary` 线此前把三个架构的**裸二进制**直传 Release
   （`GoPanel-linux-amd64` / `-arm64` / `-arm-softfloat`，单架构几十 MB），
   上传慢、下载费流量。用户口径：**先压缩再上传发布**，并同步更新官网使用方法。

2. 改法（每个架构一个 `.tar.gz`，上传脚本天然只传压缩包）：
   - `scripts/cnb/build-binaries.sh` 交叉编译完就地打包：
     `GoPanel-linux-<arch>` → `GoPanel-linux-<arch>.tar.gz`，
     并产出 `SHA256SUMS`。归档用 `tar -czf` + `-C` 进产物目录
     （**包内不含 dist/ 前缀**，解压即得裸文件）；默认删掉裸二进制，
     `dist/` 只剩压缩包 + 校验和 ⇒ `release-upload-assets.sh` 一行都不用改。
   - `scripts/install.sh` 改为下载压缩包 → `tar -xzf` 解压 → 安装，
     并**保留旧版裸文件的自动回退**（压缩之前的 tag 附件仍是裸文件，
     直接判失败会让 `-v <旧版本>` 断掉）。解压走 `mktemp -d` 暂存目录，
     校验包内文件名后再 `mv`，避免半成品落进安装目录。

3. 格式取舍：用 **gzip（`.tar.gz`）不用 xz/zstd** —— Release 附件的消费方
   包含最小化系统（busybox / alpine），`tar -xzf` 是通吃选项；压缩率差异不值得
   换掉兼容性。压缩发生在构建机本机，零额外容器。

4. 文档同步：`deploy/binary.md`（新增「手动下载与校验」章节）、
   `deploy/manual-binary.md`、`deploy/requirements.md`、`deploy/quickstart.md`、
   `deploy/build.md`、`reference/tech-stack.md`、根 `README.md`
   全部改为压缩包口径，并说明裸文件回退。

5. 防回退：`scripts/cnb/check-dev-multistage.sh` 新增 3.86 节 ——
   反向断言（禁 xz/zstd、归档必须 `-C` 进产物目录）+ 正面断言
   （归档名 = 产物名 + `.tar.gz`，与 install.sh 的 `PKG_NAME` 同构；
   install.sh 必须含 `tar -xzf` / `RAW_URL` / 回退路径）。
   ⚠️ 顺带记一个门禁自身的坑：断言里写 `grep 'GoPanel-linux-*.tar.gz'`
   会被 shell 自身按 glob 展开成当前目录的文件名，永远命中不了
   （本次首跑即误红）—— 产物 glob 一律用字面片段匹配。

6. 验证：打包段单跑（含幂等 / `BINARY_KEEP_RAW=1` / `sha256sum -c`）、
   install.sh 全流程双路径端到端（本地 HTTP 服务造 Release 目录）均已通过，
   两条路径产物哈希与源二进制一致；门禁 161 项全绿。

### 2026-09-30（ISSUE #242：dev 二进制线红在 buildx 非法选项 `--proj-name`）

1. 现象：master push 的 `dev-binary` 线（build cnb-c0n-1k3o73klo-005）
   在 `build-and-publish-binary` stage 秒红（0.3s，返回码 125），日志末尾：
   `unknown flag: --proj-name` + `See 'docker buildx build --help'.`
   其余五条并行线（backend / frontend / allinone / nginx-allinone / 官网）正常。

2. 根因：`--proj-name` **不是 buildx 的 CLI 选项**。它被当作「避免 scope 撞名」
   的手段写进两处：
   - `scripts/cnb/dev-binary-build.sh` 的 buildx 命令；
   - `scripts/cnb/release-prepare.sh` 生成 `$BUILDX_ARGS`，再由
     `.cnb/release-stages.yml` 的 5 次 buildx 展开。
   buildx 因此直接解析失败退出，构建从未开始（release 线只是尚未跑到）。

3. 修复：移除全部 `--proj-name` / `$BUILDX_ARGS`。
   release 线本就跑在平台构建机自带 dind 上，各 buildx 调用相互独立，
   无需手动指定 builder 或 scope 名。

4. 防回退：`scripts/cnb/check-dev-multistage.sh` 新增 3.83 节，
   对所有 buildx 调用点做反面断言（禁止 `--proj-name` / `$BUILDX_ARGS`）
   与正面断言（实际发起 buildx 的文件必须显式 `--platform`）。
   与 #201 的 `--mount` 同一类问题：把非 buildx 选项拼到 CLI 上，纯 grep 正文抓不到。

### 2026-09-30（ISSUE #234：重新设计图标，品牌资源集中到 brand/）

1. 诉求：原图标是沿用的旧标识（黄底 + 红闪电，Web 快照式观感），
   与「React 19 + antd 6 管理台 + VitePress 官网」的技术栈与产品定位已经脱节，
   需要按当前形态重新设计，并把散落各处的图标资源与文档一起收敛。

2. 新图标（SVG 矢量源，`brand/`）：
   - 圆角方形「面板」底 + 内部面板窗口与标题条，点名「Web 管理面板」这件事；
   - 沿用旧标识的闪电符号作为品牌延续，但改为竖直、几何、单色可辨的形态；
   - 底部两道负载波，对应面板首页的实时负载 / 流量曲线；
   - 配色与管理台主色同源：面板 `#4C84FF → #1D5CE6 → #0A2A85`，闪电 `#FFD84D`。

3. 新增 `brand/` 作为图标与配色的**唯一来源**（此前 `logo.png` 三份各存一份、无源文件）：
   - `brand/gopanel-icon.svg` 完整版（≥128px）+ `brand/gopanel-icon-small.svg`
     简化版（favicon 档位，去掉内层窗口/波纹/高光，16~32px 下不再糊成噪点）；
   - `brand/export.py` 是唯一导出入口，一条命令重生成全部位图；
   - `brand/README.md` 记录文件清单、导出目标、设计说明与取色表（含各处引用色）。

4. 资源替换：
   - `logo.png`（仓库根 / 官网 public / 管理台 public）统一为 512×512、由完整版导出；
   - `frontend/management/public/favicon.ico` 改为多尺寸（16/32/48）并由简化版导出，
     新增 `favicon-512.png` 供 PWA / 主屏使用；
   - 官网新增矢量 `frontend/vitepress/public/logo.svg`，作为 favicon 首选；
   - 删除无任何引用的旧水印图 `frontend/management/public/gopanel-gear.png`。

5. 界面接入（此前品牌位是写死的「G」字母占位，与真实图标不一致）：
   - 登录页与顶栏品牌位改为真实图标（`frontend/management/src/views/Login`、
     `components/AppLayout/HeaderBar.tsx`，样式收敛为只负责投影，不再叠一层假圆角底色）；
   - 管理台与官网的 `theme-color` 由 `#1677ff` 改为图标主色 `#1D5CE6`；
   - 官网 favicon 改为「SVG 优先 + PNG 兜底」，首页 hero 渐变与图标同色系。

6. 文档同步：
   - 新增 `brand/README.md`（品牌规范）；`docs/developer.md` 增加「图标与配色」小节；
   - `docs/website.md` 补站点资源清单与「图标不在这里维护」的指引；
   - `README.md` 顶部改用 `<picture>`（矢量优先）、技术栈与文档索引补品牌资源入口；
   - 官网 `reference/tech-stack.md` 补一行图标来源；`docs/_sidebar.md` 补索引项。

7. 构建与流水线：
   - `.cnb/dev-produce.yml` 的官网 `ifModify` 补 `brand/**`
     （README 顶部直接引用 `brand/` 内的 SVG，只改图标不重建会拿到旧站）。

8. 验证：`frontend/management` 的 `tsc --noEmit` / `oxlint --max-warnings 0` /
   `prettier --check` 全绿，`vite build` 通过；`frontend/vitepress` 的 `npm run build`
   通过，产物 favicon（svg + png）、hero 图与 `theme-color` 均为新图标；
   图标在 16 / 32 / 34 / 60 / 512px 与深浅两种背景下实测显示正常。

### 2026-09-30（ISSUE #228 续：防火墙权限检测 + 规则生效状态）

1. 诉求（用户评论）：防火墙要用权限检测，权限不足就不要执行命令；
   规则清单要显示「已生效 / 已配置未生效」。

2. 权限检测（先问能不能做，再决定要不要做）：
   - 新增 `internal/service/firewall/permission.go`：两层判定 ——
     进程身份（euid 是否为 0；非 root 时读 `/proc/self/status` 的 `CapEff`
     判断 `CAP_NET_ADMIN` / `CAP_SYS_ADMIN`）+ 只读命令实测（能读到规则说明权限
     确实到位，识别 caps 授予的场景）；
   - 结论分三档：可读写 / 只读 / 无权限，各自给出「缺什么、怎么补」；
   - 写操作前置拦截：`AddRule` / `RemoveRule` / `Toggle` 以及端口转发的
     `Add` / `Remove` 在执行任何改配置命令之前先过 `ensureWritable`，
     权限不足直接返回哨兵错误（`ErrPermission` / `ErrReadOnly`），**不下发命令**；
   - 新增 `internal/handler/firewall/errors.go`：权限不足统一回 HTTP 403
     （此前会落到 500），并带出权限说明。

3. 规则生效状态：
   - 新增 `internal/service/firewall/status.go`：区分「运行时规则」与
     「持久化配置」，比对两份清单给每条规则标注 `active`（已生效）/
     `configured`（已配置未生效）；防火墙服务本身未启用时也标为未生效；
   - iptables 比对 `/etc/iptables/rules.v4`、`/etc/sysconfig/iptables`；
     firewalld 比对 `--permanent` 与运行时 `--list-all-zones`；
     ufw / nftables 的配置与运行时同源，不做比对（读不到时不臆判）；
   - 比对按语义指纹（复用体检的 `ruleFingerprint`），忽略序号 / 原始文本差异；
   - `Rule` 模型新增 `status` / `status_note` 字段。

4. 规则体检新增第四类问题「已配置未生效」（`configured_only`）：
   独立成 `internal/service/firewall/check_configured.go`，不靠规则文本推断。

5. 结构整理：`--list-all-zones` 解析提到 `firewalld_zones.go`，
   `List` 与状态比对共用同一套解析，`firewalld_parse.go` 回归精简。

6. 前端（`frontend/management`）：
   - 「防火墙状态卡片」新增「权限」档位与权限说明；权限不足时页面顶部给出警告条；
   - `useFirewall` 暴露 `permission`，`manageable` 追加「确实能写」这一条；
   - 规则列表新增「生效状态」列（已生效 / 已配置未生效，悬浮显示原因）；
   - 状态接口响应新增 `permission`。

7. 测试（`internal/service/firewall`）：
   - 新增 `permission_test.go`：能力位解析、`resolvePermission` 各组合、
     哨兵错误映射、写操作门禁；
   - 新增 `status_test.go`：生效状态各分支（已生效 / 服务未启用 / 仅配置里）、
     指纹比对、体检「已配置未生效」、`--list-all-zones` 与 ufw 解析往返；
   - `go test ./internal/service/firewall/` 全过。

8. 文档：`README.md`、`README_docker.md`、官网 `guide/firewall.md`
   同步「权限检测」「规则生效状态」，体检说明由三类问题改为四类。


### 2026-09-30（ISSUE #227：默认数据库类型改为 SQLite，宿主机零依赖启动）

1. 诉求：宿主机环境希望「解压即用」，需要把默认数据库类型设为 SQLite，
   不必先准备 MySQL / PostgreSQL。

2. 代码改动（默认值一处收口）：
   - `internal/config/config.go`：`DefaultDBType` 由 `mysql` 改为 `sqlite`，
     `NormalizeDBType` 空值分支与 `Validate` / `DB.normalize` 随之按 SQLite 生效；
   - 数据文件沿用 `DefaultSQLiteFile = data/gopanel.db`，首次启动自动创建；
   - 显式配置 `db.type` / `DB_TYPE` / `GOPANEL_DB_TYPE` 时行为完全不变，
     仍可切 `mysql` / `mariadb` / `postgres`（含各自的默认端口与连接串规则）。

3. 启动提示与帮助文本同步：
   - `internal/app/usage.go`（`-h` 帮助）、`internal/app/main.go`（配置加载失败 hint）、
     `internal/app/entry.go` / `password.go`（排障提示）中的类型枚举改为
     「默认 sqlite」并把 sqlite 排在首位。

4. 配置与文档同步（不再出现「留空回退 mysql」的旧说法）：
   - `config/config.toml.sample`：示例 `type = "sqlite"` + `file = "data/gopanel.db"`，
     并注明 user/host/port/database 仅网络库生效；
   - 官网 `reference/configuration.md`（含新的「默认使用 SQLite」小节）、
     `reference/env.md`、`deploy/manual-binary.md`、`deploy/setup.md`、
     `deploy/quickstart.md`、`deploy/requirements.md`、`guide/database.md`、
     `guide/quickstart.md`、`guide/features.md`、`reference/tech-stack.md`；
   - 仓库 `README.md`（技术栈表 + 源码构建速查后补「启动无需任何数据库」）、
     `README_docker.md`（`db.type` 空值回退口径）、`docs/developer.md`。

5. 测试：
   - `TestEmptyDBTypeFallsBackToSQLite`（原 `TestEmptyDBTypeFallsBackToDefault` 改写）：
     断言默认类型、默认数据文件、DSN 与默认端口；
   - 新增 `TestDefaultSQLiteNeedsNoExternalDB`：默认连接摘要只含文件路径，
     不得出现 3306 / host= 一类 MySQL 遗留字段；
   - 新增 `TestExplicitMySQLKeepsNetworkDefaults`：显式 `DB_TYPE=mysql` 时
     仍按 `127.0.0.1:3306` 组装 DSN，保证老用户升级后无行为漂移。

6. 验证（go1.26.0）：
   - `go build -o GoPanel .`、`go vet ./internal/... ./ ./cmd/...` 通过；
   - `go test ./internal/... ./cmd/...` 通过（`internal/service/upgrade` 的
     `TestRollbackSwap` 在本机平台失败，改动前后一致，与本次无关）；
   - 端到端①：空目录无配置文件启动 → 自动生成 `data/gopanel.db`，
     `/api/auth/entry` 返回 `dbType=sqlite`、启动日志 `type=sqlite file=data/gopanel.db`；
   - 端到端②：`DB_TYPE=mysql DB_HOST=127.0.0.1` 启动 →
     启动摘要仍为 `type=mysql host=127.0.0.1:3306 database=gopanel`。

### 2026-09-29（ISSUE #221 续：根目录即可构建，去掉 `../` 与「复制 dist」这一步）

1. 诉求（用户两条评论）：后端应直接嵌入前端产物、别再走一次「复制 dist」；
   或只把入口 `main.go` / `embed.go` 放到项目根目录，其他文件不动，
   这样 `go build -o GoPanel .` 直接在根目录可用、也不需要 `../` 路径。

2. 现实约束：`internal/server` 需要导入 SPA 处理器，而 `//go:embed` 不允许 `..` ——
   入口与 embed 目标若都在根包，就会形成根包 ↔ `internal/server` 的 import cycle，
   单文件挪根目录并不可行。因此按「两个目标都能同时达成」的方式落地：

   - **去掉一次复制**：只保留 `go:embed` 一个产物目录，
     位置定在 `internal/handler/frontend/dist`（embed 包自己名下，天然无 `../`）；
     删除原 `frontend/embed/dist` 这层无意义的中间复制（`build.sh`/Dockerfile 各少一步）；
     代价是磁盘优先读取路径变为进程相对路径，需从仓库根启动才即时生效
     （否则退化为读二进制内产物，行为与改造前一致，已在文档写明）；
   - **根目录可直接构建**：新增根 `main.go` 薄壳（`go build -o GoPanel .` 可用）；
   - **原入口保留**：`cmd/gopanel/main.go` 改为等价薄壳（`go build -o GoPanel ./cmd/gopanel`）。

3. 结构改动：
   - 新增 `internal/app/`：启动编排唯一实现，由 `cmd/gopanel/{main,cli,entry,password,startup,usage}.go`
     平移而来（`main()` → 导出的 `Main()`，便于被两个薄壳复用）；
   - `internal/handler/frontend/frontend.go`：SPA 处理器与 `//go:embed all:dist` 的新家
     （原 `frontend/embed/embed.go`），`internal/server` 改导入此包；
   - 根 `main.go` 与 `cmd/gopanel/main.go`：两个只做转发的薄壳；
   - `.gitignore`：产物占位与忽略规则指向新目录，并忽略入口包在仓库内运行产生的 `data/`。

4. 构建链路同步（原路径全部落到新目录/新入口）：
   `Dockerfile.{backend,allinone,nginx,bin}`、`docker/dev/Dockerfile.backend`、
   `docker/prebuilt/Dockerfile.backend`（改为 `COPY frontend/management/dist ./internal/handler/frontend/dist`）、
   `docker-compose/dev/build.sh`、`.dockerignore`、`.gvt/docker/images/gopanel-backend.toml`
   （`src_dirs` 改根目录 `.`，与「根包构建即内嵌前端」一致）、
   `.gvt/hook/backend/GoPanel.toml`（移除写死的 entries）、
   `.cnb/checks.yml`（lint 覆盖 `./` 与 `./cmd/...`）。

5. 文档同步：`README.md`、`docs/developer.md`、官网
   `deploy/build.md`（补「为什么 embed 不写 `../`」与磁盘路径读取口径）、
   `developer.md`、`deploy/requirements.md`、`guide/quickstart.md`、
   `reference/tech-stack.md`、`contributing.md`、`docker-compose/dev/README.md`。

6. 验证：本机 go1.26
   - `go build -o GoPanel .` 与 `go build -o GoPanel ./cmd/gopanel` 均通过
   - `go vet ./internal/... ./ ./cmd/...` 通过；`go test ./internal/... ./cmd/...` 通过
     （`internal/service/upgrade` 的 `TestRollbackSwap` 在本机平台因「不支持面板内自重启」
     失败，改动前后一致，与本次无关）
   - 端到端：`./GoPanel` 启动后 `/` 返回 200（SPA 正常）、`/login` 走 SPA 回退、
     `/assets/nope.js` 404、`/healthz` 200

### 2026-09-29（ISSUE #221：文档介绍实际的源码构建方式）

1. 诉求：用户执行 `go build -o GoPanel .` 报 `no Go files in /root/git/GoPanel`，
   说明文档里的源码构建步骤与实际仓库结构不符，要求**全部文档按真实构建方式修正**。

2. 根因：程序入口早已迁移到 `cmd/gopanel`（移除 webcore 重构的第 5 阶段切换，
   旧根目录 `main.go` 与 `application/backend` 已删除），但
   `frontend/vitepress/deploy/build.md` 仍写 `go build -o GoPanel .`；
   `docs/developer.md` 更停留在 `go get` + GOPATH + `run_first_time.sh` + 8080 端口 +
   `/setup` 的远古流程。

3. 修正内容（以代码为准，全部改为实际命令）：
   - `frontend/vitepress/deploy/build.md` **重写**：开头显式提示「入口在 `./cmd/gopanel`，
     不在根目录」并给出报错原文；补全 `go:embed` 机制说明（为何必须把
     `frontend/management/dist` 复制到 `frontend/embed/dist`、磁盘优先/embed 兜底、
     `frontend/embed/dist/index.html` 为入库占位）；新增数据库与「构建标签已非必需」说明
     （SQLite 走 glebarez 纯 Go 驱动，`-tags db_sqlite` 仅为官方镜像兼容历史脚本）、
     交叉编译（amd64 / arm64 / armv7-softfloat）、ldflags 版本注入、Dockerfile 变体、
     本地调试脚本 `docker-compose/dev/build.sh`；
   - `docs/developer.md`：第Ⅱ节整体重写为「源码构建与本地启动」（Go ≥ 1.26 / Node ≥ 22、
     `npm ci` → 复制 dist → `go build -o GoPanel ./cmd/gopanel`、端口 12395、
     跳转安装向导而非 `/setup`）；「注意事项」新增「不要在根目录 go build」；
     SQLite 条目改为「开箱可用、无需 tag」；
   - `README.md`：安装方式表后新增「源码构建（速查）」小节（三行命令 + 入口提示），
     参与贡献小节补「确认能编译」一步；
   - 官网其余页面同步：`deploy/requirements.md`（构建环境补入口说明）、
     `guide/quickstart.md`、`reference/tech-stack.md`（补入口与产物说明）、
     `developer.md`（构建命令 / 代理路径 / npm ci）、`contributing.md`（提交前先确认能编译）。

4. 影响：文档与 `cmd/gopanel`、`frontend/embed/embed.go`、各 Dockerfile 的构建方式一致，
   使用者可直接照抄命令完成源码构建，不会再踩「根目录没有 Go 文件」的坑。

### 2026-09-28（ISSUE #217：文档重构为 VitePress 官网 + 安装独立成册 + EdgeOne 自动部署）

1. 诉求：主文档要贴合实际功能；安装方法独立成单独文档、主文档改用跳转；
   在 `frontend/` 下新建 VitePress 目录用最新版实现官网；CNB 流水线构建并部署到腾讯云 Edge，
   参考同组织项目 <https://cnb.cool/liumou_site/dns-go>。

2. 新增官网与文档站 `frontend/vitepress/`（VitePress 1.6，最新稳定版）：
   - 站点配置 `.vitepress/config.mts`：导航（首页 / 指南 / 安装部署 / 参考 / 更多）、
     三块按目录前缀的侧边栏、本地搜索、编辑链接、更新于、页脚；
   - 首页 `index.md` 为 home 布局（hero + 8 项特性网格 + 品牌渐变）；
   - 内容按「指南 / 安装部署 / 参考手册」三段组织，共 34 个页面：
     · `guide/` 14 篇（介绍、功能总览、快速上手、界面预览、网站与反代、SSL 证书、
       服务器运维、SSH 与堡垒机、防火墙、文件、计划任务、数据库、容器、云存储、
       DNS、应用商店、安全、用户权限、工具箱、与原项目差异）；
     · `deploy/` 11 篇（**安装方式总览**、环境要求、Docker、一键脚本、
       手动二进制、源码构建、Compose 编排、安装向导、常用地址与安全入口、
       升级备份、部署自检排障、常见问题）—— 安装方法在此独立成册；
     · `reference/` 7 篇（命令行、环境变量、配置文件、接口约定、技术栈、
       应用商店规范、环境变量统一规范）+ 开发指引 / 参与贡献 / 更新日志；
   - 内容以 `cmd/gopanel/usage.go`、`internal/config/env.go` 与各模块实现为准重新核对，
     不再沿用与实际不符的旧描述；`node_modules` 与 `.vitepress/{dist,cache}` 已忽略。

3. 主 `README.md` 改为「概览 + 跳转」（1054 行 → 438 行）：
   - 保留头部 / 功能总览 / 界面预览 / 技术栈 / 与原项目差异 / 许可证；
   - 「🚀 安装与部署」一节改为**方式对照表 + 官网链接**，不再堆安装步骤；
   - 新增「📚 文档索引」表（官网、安装、功能、参考、更新日志、内部文档）；
   - `README_docker.md` 顶部加官网跳转，明确它只保留构建与编排的内部细节。

4. CNB 流水线新增官网线（`.cnb/dev.yml` 第 5 条并行流水线 `website`）：
   - 与四条镜像线并行，落**同一批根组织 ARM64 自托管构建机**；
   - job 声明 `docker: {image: node:22-alpine}` 作为**模式自适应开关**
     （宿主机直跑节点上平台忽略该声明，脚本改走 `docker run node` 借工具链；
     容器模式节点上生效、脚本就地执行）—— 与 dns-go 官网线同一写法；
   - `imports` 引入组织 secrets，取 `EDGEONE_API_TOKEN`；缺失时脚本**明确失败**（不假绿）；
   - stage 片段 `.site-build-cnb` / `.site-deploy-cnb` 落在 `.cnb/dev-produce.yml`，
     新增脚本 `scripts/cnb/site-build.sh`（构建）与 `scripts/cnb/site-deploy.sh`
     （`npx edgeone makers deploy` 上传静态产物，项目名 `gopanel-website`，可用环境变量覆盖）；
   - 检测变动构建：`frontend/vitepress/**`、根文档、LICENSE、logo、`.cnb/**`、
     `scripts/cnb/**` 变动才触发（改后端代码不会白跑官网线）。

5. 门禁适配 `scripts/cnb/check-dev-multistage.sh`：
   原先断言「`.cnb/dev.yml` 一律不得出现 `docker.image`」（针对依赖节点 dockerd 的镜像线）。
   现将例外**收窄到 website 线**并加三重约束：必须是 website 那条流水线、
   必须是 node 系镜像、四条镜像线逐条反向断言仍不得声明；
   注释写清「为什么官网线可以、镜像线不行」，避免后续被误当成放宽。
   （stage 级 `image:` 仍全面禁止 —— 宿主机直跑节点上会在派发阶段被平台拒掉。）

6. 新增 `docs/website.md`：官网目录结构、本地开发、写作约定、流水线构建与部署要点、排障姿势。

7. 验证：`npm run build` 通过（44 页，产物 2.9 MB）；产物内 **1177 条站内链接全部可达**（0 broken）；
   全套 CNB 门禁脚本本地通过（posix-sh / yaml-script-posix / base-images /
   dev-multistage / dockerfile-from-args / mirror-coverage / pr-branch-safeguards）；
   `scripts/cnb/site-build.sh` 实跑产出 153 个文件；`site-deploy.sh` 缺凭据时以非零码明确失败、
   `SITE_DEPLOY_DRY_RUN=1` 只校验不部署。

### 2026-09-27（支持命令行重置后台密码）

1. 诉求：管理员忘记密码且没有其他可用账号时，面板无法自行找回，需要像
   安全入口的 `-sr` 一样提供命令行出口（操作者已持有服务器权限）。

2. 新增 `-rp` / `-reset-password[=<值>]` 命令行参数（`cmd/gopanel/password.go`，
   与 `-se` / `-sr` 同一套编排：读配置 → 连库 → 改密码即退出，不启动服务、
   不初始化日志，失败以 0 退出避免容器调用方误判进程崩溃）：
   - 裸 `-rp`：把管理员（创始人，id 最小的用户）密码重置为 16 位随机密码并打印
     （crypto/rand 拒绝采样，字符集剔除 0/O/1/l/I 等易混淆字符，
     强制含大小写与数字以满足强度规则）；
   - `-rp=<新密码>`：重置创始人密码为指定值；
   - `-rp=<用户名>:<新密码>`：重置指定用户（按第一个冒号拆分，密码可含冒号）；
   - 强度校验与安装向导同一套规则（8-64 位，至少含字母/数字/符号两类），
     重置一个面板自己都不接受的密码会被拒绝；
   - 未指定密码强度以外的值时输出用户名 + 新密码；目标账号被禁用时给出提示；
   - 刻意不执行数据库迁移：未安装的库不该被命令行顺手建表，无用户时提示先完成安装向导。

3. 环境变量等价支持：`GOPANEL_RESET_PASSWORD=1` 等价 `-rp`（随机密码），
   其余取值等价 `-rp=<取值>`（纯密码或 用户名:密码），便于容器 `docker exec`
   配合 `-e` 使用；`internal/repository/user` 新增 `FirstUser()` 查询创始人。

4. 验证：新增参数解析 / 取值拆分 / 环境变量合并 / 随机密码生成共 18 项用例，
   并用 sqlite 临时库做了端到端用例（创始人重置、指定用户重置、弱密码拒绝、
   用户不存在提示、随机重置后旧密码失效）；`go build ./...`、`go vet`、
   `go test ./cmd/gopanel/` 全部通过；usage.go 帮助文本已同步。

### 2026-09-27（更新检测支持稳定版 / 开发版双通道，版本号接入 gvt 版本集合管理）

1. 诉求：更新检测原先只拉取最新正式发布，无法提前体验预发布版本；且版本号管理
   需以 gvt 版本集合（`.gvt/version/*.toml`）为准——旧集合配置指向重构前已删除的
   根目录 `main.go`（v5 为旧方案，项目尚未正式发布，初始版本定为 0.1.0）。

2. 后端新增「更新通道」（`internal/service/upgrade/channel.go`）：
   - `stable` 稳定版通道只检测正式发布版本；`dev` 开发版通道包含预发布版本
     （prerelease），两通道标识持久化于配置目录 `upgrade_channel.json`，
     未设置时回退环境变量 `GOPANEL_UPGRADE_CHANNEL`，仍无则用稳定版；
   - Releases API 按通道筛选（开发通道在全部发布中取版本号最高的一条，
     热修复晚于预发布发布时仍跟踪预发布构建；草稿任何通道都不作为更新来源）；
     git info/refs 回退同步支持预发布标签，且修复了预发布 tag（如 v1.3.0-beta.1）
     被稳定通道正则误匹配成 1.3.0 的问题；同一数值版本的预发布迭代
     （beta.1 → beta.2）按预发布后缀分段比较取最新；
   - 新增 `GET /upgrade/channel`（查询）与 `POST /upgrade/channel`（切换并持久化），
     检查结果 `Info` 增加 `channel` / `channel_label` 字段，提示文案带通道说明。

3. 版本号接入 gvt 管理：
   - 修复 `.gvt/version/backend.toml`（指向 `internal/bootstrap/bootstrap.go` 的
     `Version` 字段，`paths` 改为现行 `cmd/`、`internal/`）与
     `.gvt/version/management.toml`（正则补齐 package.json 的引号格式），
     `gvt bump ls` 现可正常读取（backend / management 均为 0.1.0）；
   - `internal/bootstrap` 构建期版本默认值改为 gvt 管理的 0.1.0
     （`frontend/management/package.json` 同步对齐），env / ldflags 覆盖链不变；
   - 修复 `Dockerfile.backend` 两处版本注入失效：ldflags `-X` 符号大小写与实际变量
     `bootstrap.build` 不匹配（静默失效）；运行时 stage 未重新声明 `BUILD_VERSION`
     导致 `GOPANEL_VERSION` 注入为空。

4. 前端「系统升级」页检查卡片顶部新增通道切换（Radio.Button + Tooltip 说明，
   配色与商店渠道一致），切换成功后自动按新通道静默重新检查
   （`api/upgrade.ts`、`hooks/useUpgrade.ts`、`types/upgrade/response.ts` 同步扩展）。

5. 验证：`go build ./...`、`go vet`、`go test ./internal/service/upgrade/`（新增
   通道解析 / 归一化 / 持久化 9 项用例）通过；`tsc --noEmit`、`oxlint`、
   `prettier --check`、`vite build` 通过；swagger 文档已重新生成。

6. 补充：通道切换的更新判定改为预发布感知（语义化版本规则）——修复
   `parseVersion` 把预发布后缀里的点分数字误当成更高位段的问题
   （此前 1.3.0-beta.1 在数值上大于 1.3.0，导致开发版用户切回稳定通道后，
   同版本号的正式版永远不会被提示更新）；新增 `IsNewerRelease/CompareRelease`
   用于「是否提示更新」（1.3.0-beta.1 < 1.3.0-beta.2 < 1.3.0），通道内选择
   最新构建仍用数值比较 + 预发布偏向；当前版本高于所选通道最新版时
   （如开发版切回稳定通道）明确提示不自动降级，引导到发布页手动下载。

### 2026-09-23（ISSUE #214：容器导出 YAML 改为先预览再复制 / 下载）

1. 诉求：容器操作里的「导出 YAML」原先点一下就直接触发浏览器下载，用户既看不到
   导出的内容，也没法只取其中几行复用；需要先弹出内容预览，并提供一键复制与下载。

2. 前端改为「预览弹窗」承接导出（新增 `views/Docker/ContainerExportModal.tsx`）：
   - 打开弹窗时请求一次 `container_export`，把结果同时保留为 **文本（预览 / 复制）**
     与 **Blob（下载）**，复制与下载共用同一次后端生成的内容，避免
     「预览看到的」和「下载到的」不一致；
   - 弹窗内提供三个动作：**重新获取**（重跑导出）、**一键复制**、**下载文件**；
   - 顶部展示服务端建议文件名、内容来源标签（原始编排文件 / 逐容器反推）与字符数；
   - 加载 / 失败 / 内容为空三种状态分别给出提示，失败文案取后端原始信息；
   - `destroyOnHidden` 关闭即卸载，重新打开不会闪上一个容器的 YAML。

3. 文件名取自服务端响应头（`api/docker.ts`）：
   - `exportDockerContainer` 新增解析 `Content-Disposition`，优先 RFC 5987 的
     `filename*=UTF-8''<百分号编码>`（中文容器名可用），退回 ASCII 的 `filename="..."`；
     解析失败或缺失时由调用方按容器名 + 来源兜底命名，解析异常不打断导出；
   - `DockerExportResult` 增加 `filename` 字段，下载直接用后端建议名。

4. 容器列表入口（`ContainersTab.tsx`）：行内「导出 YAML」不再直接下载，
   改为打开预览弹窗并按需加载内容；工具栏提示文案同步更新。

5. 样式：`docker.css` 增加 `.docker-yaml-preview`（只读等宽预览区，沿用日志查看器的
   深色配色）与 `.docker-export-size`。

6. 验证：`tsc --noEmit`、`oxlint --max-warnings 0`、`prettier --check` 全部通过；
   `vite build` 通过；新增文件 135 行（< 250 行上限）。
   另用 jsdom + `react-dom/client` 对弹窗做了 18 项渲染断言（打开 / 加载 / 重新获取 /
   错误 / 空内容 / 来源标签 / 文件名兜底 / 关闭卸载），全部通过。

### 2026-09-23（商店应用不再携带脚本：安装 / 卸载由面板原生执行）

1. 诉求：应用不能带卸载脚本，卸载只能交给面板后台实现（停容器、删容器与挂载卷，
   卷默认不删、可勾选）；应用描述（`app.toml`）不允许携带任何脚本。

2. 卸载改为面板原生执行（`UninstallStore`）：
   - 不再解析 / 执行应用声明的 `uninstall` 脚本；改为在应用工作目录执行
     `docker compose -f compose.yaml down`（停止并删除容器）；
   - 数据卷**默认保留**：勾选「删除数据卷」时追加 `-v`，一并删除 compose 声明的卷
     （绑定挂载的宿主机目录不受影响）；卸载接口新增 `delete_volumes` 查询参数，
     前端卸载弹窗改为「确认 + 复选框」（默认不勾选），不再提示「执行应用声明的卸载脚本」；
   - 缺少 `compose.yaml` 时返回 400 并给出明确提示（可手动清理容器或删除安装记录）。

3. 安装改为面板原生启动（`ApplyStore`）：
   - 不再执行 `install` 脚本；编排文件与 `.env` 落盘后，勾选「安装后自动启动」时执行
     `docker compose -f compose.yaml up -d`，未勾选时提示手工启动命令；
   - 安装接口返回的 `executed` 语义改为「是否执行了启动（compose up）」，前端安装成功
     文案同步更新。

4. 应用描述禁止携带脚本（`ParseStoreApp`）：
   - 删除 `StoreAppSpec` 的 `Install / Uninstall / Upgrade` 字段与 `StoreCommand` 类型，
     解析时检测到 `[install] / [uninstall] / [upgrade]` 段携带任何内容即拒绝，
     错误信息明确指出废弃段与需要移除的字段；
   - 移除脚本执行器（`storeCommandExec` / `scriptExecError` / `normalizeScriptLines` /
     `RenderStoreCommand` / `shellQuote`），商店侧统一改为 `runStoreCompose` 直接调用
     docker compose，不再经过 shell 解释器——顺带修复 alpine 运行时（无 `/bin/bash`）
     下卸载报「command '/bin/bash' not found in PATH」的问题（该问题正是本次诉求的起因）。

5. 文档与测试：
   - `docs/store/spec.md`、`docs/store/contributing.md` 删除脚本段示例，改为描述
     「面板统一执行的安装 / 卸载行为」；README 商店特性同步；
   - 测试：新增 `TestParseStoreAppRejectsScripts`（install / uninstall / upgrade 及残留
     字段均应被拒绝，纯净描述正常解析）；既有用到 `[install]` 的用例全部移除脚本段。

6. 验证：`go build ./...` 通过；`go test ./internal/service/gcsexec/` 通过（含新增
   `TestScriptShell`）；前端 `tsc --noEmit` 通过；store 包测试在 Windows 上因既有的
   `syscall.Stat_t`（Unix 专用）无法编译，需在 Linux / CI 环境执行（改动本身与
   Windows 编译失败无关，`go build` 已覆盖全部非测试代码）。
   API 文档按项目规范由 `swag init` 整批重新生成（`docs.go` / `swagger.json` /
   `swagger.yaml` 禁止手改）；HEAD 中这三份文档自 2026-09-21 起未再生成，
   本次再生会带上此前遗漏的既有接口内容，属预期漂移，与本轮商店改动无关。

### 2026-09-23（PR #210 继续完善：作者主页可点击 + 按作者筛选 + 越界跳转兜底）

1. 诉求（PR #210 评论「继续完善」）：把上一轮列出的三个待办落地。

2. 作者主页可点击（前端 + 后端派生字段）：
   - `app.toml` 新增可选字段 `author_url`（作者 / 团队主页），`model.App` 增加同名列并随
     AutoMigrate 自动补列；
   - 新增 `ProjectAuthorURL`：优先取 `author_url`；自注册应用缺省时取描述文件所在仓库主页
     （应用仓库通常就是作者项目主页）；若推导结果与「项目地址」是同一个链接则去重返回空串，
     避免卡片上两个入口指向同一处；
   - `StoreAppView` 增加 `project_author_url`，`AppMetaLine` 在其非空时把作者名渲染为
     新窗口可点击链接（`onClick` 阻止冒泡，不会触发卡片抽屉），为空时仍只显示文字。

3. 应用市场支持**按作者筛选**：
   - 后端 `AppQueryRequest` 增加 `author`（精确匹配），仓储层按 `author = ?` 过滤；
     `/store/apps` 新增 `author` 查询参数；
   - `StoreOverview` 增加 `authors`（各作者应用数量，仓储层聚合、空作者不计入），
     前端下拉按数量降序、支持搜索；与分类 / 版本类型 / 架构筛选可叠加。

4. 「打开目录」越界兜底（`InstalledDetailModal`）：
   - 工作目录落在文件管理根目录之外时后端返回 400，此前只弹一句报错；现在改为提示
     「该目录不在文件管理范围内，可在服务器上直接访问：<绝对路径>（<后端原因>）」，
     把可复制的路径一并给出，属于预期情况而非故障。

5. 文档：`docs/store/spec.md` 元数据补 `author_url`、展示规则补作者主页回退与去重规则、
   增补「按作者筛选」；`docs/store/contributing.md` 示例同步。

6. 验证：`go build ./...` / `go vet ./internal/... ./cmd/gopanel/ ./frontend/embed/ ./tool/...` /
   `go test ./internal/...` 全通过（新增 `TestProjectAuthorURL`，覆盖 author_url 优先、
   自注册仓库主页回退、与项目地址去重、认不出时为空 6 个分支）；
   前端 `tsc --noEmit` / `oxlint --max-warnings 0` / `prettier --check` / `vite build` 全绿；
   `scripts/check_frontend_types.py` 18 项既有不一致不变、无新增 Store 相关项；
   改动文件均 ≤250 行（funlen 门禁）。

### 2026-09-23（PR #210 评审：项目地址支持点跳转）

1. 诉求（PR #210 评论「需要支持点跳转」）：卡片上展示的项目地址点不动 —— `href` 直接使用
   `app.toml` 的原始值，应用方常见的「漏写协议」写法（如 `github.com/owner/repo`）会被浏览器
   当成站内相对路径，点开只会跳到面板自己的路由（404）。

2. 前端：
   - 新增 `views/Store/storeLinks.ts`：`normalizeExternalURL` 归一化外部地址（缺协议补 `https://`，
     已带协议或 `//` 原样返回），`openExternalURL` 供命令式跳转复用；
   - `AppMetaLine.tsx` / 安装向导元信息行改用归一化地址，`title` 提示完整地址；
   - `InstalledDetailModal.tsx`：「工作目录」行新增「打开目录」，一键跳转文件管理并定位（复用
     docker 编排页的 `locateFile` 方案，返回 400 时提示「不在文件管理范围内」）；
     `compose.yaml` 缺失时给出可操作提示 —— 「打开工作目录」+「查看仓库中的应用描述」。

3. 后端（补齐跳转所需的落点数据）：
   - `ProjectURL` 回退链补两级：描述文件所在**仓库主页**（把
     `<仓库>/-/git/raw/<分支>/GoPanel.toml` 换算为 `<仓库>`，点开是项目而不是 raw 文件）→
     描述文件地址（按仓库源拼出仓库内路径）；认不出形态时原样退回，不猜站点；
   - 新增 `store_path.go#absStorePath`：安装记录里的 `work_dir` 落库是相对路径，
     换算为绝对路径供文件管理跳转使用；
   - `StoreInstalledDetail` 增加 `work_dir_abs` / `repo_raw_url`，`scripts/check_frontend_types.py`
     同步登记该类型（新增接口字段纳入门禁）。

4. 文档：`docs/store/spec.md` 的「卡片上的展示规则」补全五级回退顺序、协议补全与已安装详情的跳转说明。

5. 验证：`go build ./...` / `go vet ./internal/... ./cmd/gopanel/` / `go test ./internal/...` /
   `checkline`（≤250 行）/ `go run ./tool/checkline` 全通过（新增单测覆盖仓库主页换算与相对路径回退）；
   前端 `tsc --noEmit` / `oxlint --max-warnings 0` / `prettier --check` / `vite build` 全绿；
   `scripts/check_frontend_types.py` 18 项既有不一致不变，无新增。

### 2026-09-23（ISSUE #208：应用列表展示项目地址与作者 / 团队名称）

1. 诉求：应用列表页面需要显示应用的**项目地址**和**作者名称 / 团队名称**。
   此前 `app.toml` 里的 `repository` / `author` 虽然已落库、也已随接口返回，
   但卡片上没有任何位置展示，用户看不到应用来自哪里、由谁维护。

2. 后端（派生字段，不改变存储语义）：
   - 新增 `internal/service/store/store_project_url.go`：`ProjectURL` 按
     `repository` → `homepage` → 该应用来源地址（自注册的 `GoPanel.toml` 绝对地址 /
     所属仓库源地址）依次回退，全部为空才返回空串；`ProjectAuthor` 取 `author`。
   - `StoreAppView` 增加 `project_url` / `project_author` 两个 json 字段
     （新增而非改名，`StoreAppItem` 的既有字段不动，前端类型检查同步登记通过）。
   - 列表与详情统一走 `toViewWithRepo`：应用列表按仓库源建一次索引（`repoIndexByKey`），
     详情按 `RepoKey` 反查（`repoByKey`），避免逐个查库。
   - `model.App` 增加 `last_app_url` 列（同步时记录描述文件的实际地址，`json:"-"` 不对外输出），
     自注册方式的应用据此可定位到来源；AutoMigrate 自动补列。

3. 前端：
   - `types/store/response.ts` 的 `StoreAppItem` 补齐 `project_url` / `project_author`。
   - 新增 `views/Store/AppMetaLine.tsx`：卡片底部一行展示「项目地址」（可点击、新窗口打开、
     点击不触发卡片打开抽屉）+「作者 / 团队名称」，两者都为空则不渲染，避免空行。
   - 安装向导第一步的元信息行也展示项目地址链接；`store.css` 补 `.store-app-meta` 样式。

4. 文档：`docs/store/spec.md` 增补「2.2 卡片上的展示规则」，说明 `repository` / `author` 的
   展示与回退顺序，并建议至少声明 `repository` 或 `homepage`；`docs/store/contributing.md`
   的示例注释同步标注。

5. 验证：`go build ./...` / `go vet ./internal/...`（含 cmd、frontend/embed、tool）/
   `go test ./internal/...` / `checkline`（≤250 行）全通过；新增单测覆盖回退优先级与
   视图组装；前端 `tsc --noEmit` / `oxlint --max-warnings 0` / `prettier --check` /
   `vite build` 全绿；`scripts/check_frontend_types.py` 无 Store 相关新增不一致。

### 2026-09-22（ISSUE #206：dev 推送偶发 `unauthorized` 判红 —— 并行 login 竞态）

1. 起因：构建 `cnb-33o-1k34u63i7`（master push，提交 c653c5a）四条并行流水线中
   `build-backend`、`build-nginx-allinone` 判红，`build-frontend` 为绿。报错都在**推送的最后一步**：
   - backend：`unauthorized to access package: liumou_site/gopanel/backend, action: pull`
   - nginx-allinone：`unauthorized to access package: liumou_site/gopanel/nginx-allinone, action: push`

   判据：构建阶段（npm / go build / 多阶段打包）全部成功，失败发生在层上传完之后；
   制品库里 `backend:dev` 的 config digest 与日志 `writing image sha256:e2b1459e...` **完全一致**
   —— 说明镜像其实已经推上去了，报错出在推送后的鉴权复核步骤。

2. 根因：四条流水线并发落在**同一台自托管节点**（bxy1），而 `docker login` 写的凭据文件
   在节点上是**共享**的（`/root/.docker/config.json`），四条流水线各 login 一次、互相覆盖，
   与推送末尾的鉴权复核撞在一起。属**并发竞态**，与代码 / Dockerfile / 流水线语义无关
   （所以同一份配置时绿时红，frontend 恰好躲过）。

3. 修复（全部在 `scripts/cnb/dev-docker-build.sh`）：
   - **凭据隔离**：每条流水线改用**工作区内的私有 `DOCKER_CONFIG` 目录**，login 只写自己那份，
     不再覆盖节点上的共享凭据；
   - **关闭 buildx provenance**：加 `--provenance=false`。buildx 默认额外推一份
     provenance/attestation 清单，该步骤需在推送后**回读**已推清单（即 `action: pull`），
     dev 镜像不需要供应链证明，关掉即少一条竞态路径；
   - **推送失败重试一次**：默认共尝试 2 次（`DEV_PUSH_RETRY` / `DEV_PUSH_RETRY_SECONDS` 可调），
     buildx 与回退的 `docker push` 两条路径都覆盖。

4. 验证：本地以 mock docker 复现「首次推送报 `action: pull`、重试恢复」全流程通过；
   `check-posix-sh` / `check-yaml-script-posix` / `check-dev-multistage` / `check-mirror-coverage` /
   `check-base-images` / `check-dockerfile-from-args` 均通过。

### 2026-09-22（ISSUE #204：Dockerfile 镜像加速「真的被用上」，含门禁自身失效修正）

1. 起因：用户要求「检查全部 Dockerfile，完成所有镜像加速配置」。逐份审计 14 个 Dockerfile 后，
   发现上一轮的门禁只断言「本 stage 出现过 `NPM_REGISTRY` / `GOPROXY` / apk 换源这几行**变量声明**」，
   于是下面这些**静默失效**的写法全部拿到了绿灯：

2. 修掉 4 类「声明了但没生效 / 压根没覆盖」的缺口：
   - **npm 没带注册源**：`ENV npm_config_registry=...` 之后命令仍是 `RUN npm ci`（`Dockerfile.frontend`）。
     依赖会按 lockfile 里的 `resolved` 地址拉取，命令侧一旦不吃该环境变量（或镜像内已有 `.npmrc`
     指向官方源）就静默回退 `registry.npmjs.org`。→ 全部 7 个 `npm ci` 改带 `--registry="${NPM_REGISTRY}"`。
   - **`.npmrc` 未落盘**：npm 的子进程（postinstall 里再调 npm、node-gyp 等）只读 `.npmrc`、
     不读 `npm_config_*` 环境变量。→ 7 份 Dockerfile 在 `npm ci` 之前幂等追加 `/root/.npmrc`
     （`registry` / `fetch-timeout` / `fetch-retries`），与 `scripts/cnb/mirror-env.sh` 的 `--npmrc` 同口径。
   - **`lint-frontend` 的 pnpm 未带源**：`.cnb/checks.yml` 里 `npm install -g pnpm@12.1.0` 与
     `pnpm install` 只靠 `-e npm_config_registry` 注入 → 改为 `--registry=` / `--config.registry=` 显式传源
     （容器路径与本机回退路径两处都改）。
   - **门禁脚本自身长期在「假归档」状态下运行**：`scripts/cnb/check-pr-branch-safeguards.sh` 用
     `: <<'PR-SAFEGUARDS-DISABLED'` 归档一段「已停用」的比对，但 heredoc 只对紧随其后的**那一条命令**生效，
     对后面的 `{ ... } > 日志` 命令组**完全不生效** —— 该段其实一直在跑，并会打印
     `❌ .cnb/dev.yml 与基线不一致`（退出码仍为 0，属「静默判红」）。→ 归档改回注释行形式，
     并把口径写进注释，避免后续再被改回 heredoc。

3. 门禁加固（`scripts/cnb/check-mirror-coverage.sh`，仍是纯 grep / <1s / 零网络），检查项从 4 条扩到 7 条：
   - npm 生效面：`RUN npm ci|install` 必须显式带 `--registry=`（或 `npm_config_registry=` 前缀）；
   - `.npmrc` 落盘：凡有 `npm ci` 的 Dockerfile 必须有一处写 `.npmrc`；
   - apt 系底座：`apt-get update|install` 前必须替换 `/etc/apt/sources.list`；
   - pip：`pip install` 前必须有 `PIP_INDEX_URL` / `-i 国内源`；
   - 宿主机侧顺序：`.cnb/checks.yml` 的首个 npm/pnpm 安装动作必须晚于 `sourced mirror-env.sh`；
   - 每条报错都带**可照抄的修复片段**，不必再翻文档；
   - 反例扫描不再误伤 `sed -i 's|dl-cdn...|镜像|'` 这类加速写法。

4. 门禁清单收口（防止 #163「新脚本忘登记 → 逃检」重演）：`check-pr-branch-safeguards.sh` 的
   「门禁脚本不得被注水」比对清单并入 `check-mirror-coverage.sh` 与本脚本自身。

5. 影响：仅构建期依赖下载路径与门禁口径变化，运行期行为不变；置空对应 build-arg（`NPM_REGISTRY=`）即可回退官方源。
   验证：14 个 Dockerfile 全绿；`check-posix-sh` / `check-base-images` / `check-dev-multistage` /
   `check-dockerfile-from-args` / `check-mirror-coverage` 均通过。

### 2026-09-22（Dockerfile 国内镜像加速全覆盖自检）

1. 起因：用户要求「检查所有 Dockerfile，确保系统源、npm、go 等完成国内镜像加速配置」。
   逐份审计后发现 4 处漏配——这类遗漏不会在静态检查里报错，只会在构建时以网络超时暴露：
   - `tool/builder/Dockerfile`：Go 官方 tarball 直连 `dl.google.com`，无任何镜像；
   - `docker-compose/dev/Dockerfile.backend.dev`：`apk add` 前未替换 `/etc/apk/repositories`；
   - `docker-compose/dev/Dockerfile.frontend.dev`：同上前端侧；
   - `Dockerfile.nginx` 运行时 stage：`nginx:alpine` 底包同样指向 `dl-cdn.alpinelinux.org`，
     但该 stage 的 `apk add supervisor openssl gettext util-linux` 前无源替换。

2. 改动：上述 4 处按仓库既有口径补齐（apk 走中科大 `ALPINE_MIRROR`；
   Go 下载源由 `ARG GO_DOWNLOAD_BASE` 控制，默认阿里云 Go 镜像，置空回退官方源；
   xgo 底座改由 `ARG XGO_IMAGE` 控制）。避免使用 `${VAR:-默认值}` 这种带默认值的
   嵌套展开（历史回归 cnb-iog-1k2u79k4r 中它会被平台文本层展开吃掉），改用显式 shell 兜底分支。

3. 门禁：新增 `scripts/cnb/check-mirror-coverage.sh`（纯 grep、<1s、零网络），
   逐 Dockerfile 逐 stage 断言「`apk add/update` 前必须换源、`npm ci/install` 前必须有
   `NPM_REGISTRY`/`npm_config_registry`、`go mod download|install|build` 前必须有 `GOPROXY`」，
   并反向拦「可执行行直连官方源（dl-cdn / npmjs.org / proxy.golang.org / dl.google.com）」。
   以 `.check-mirror-coverage-cnb` 挂到 PR 与 tag 发布两条线，防止后续改动把加速配置漏掉。

4. 影响：仅构建期镜像拉取与依赖下载路径调整，运行期行为不变；置空对应 build-arg 即可回退官方源。

### 2026-09-22（凭据密钥体系统一：新增 internal/secret，删除重复的 service/credential）

1. 起因：堡垒机与 DNS 账号各自维护一套凭据加密实现，其中 DNS 侧
   （`internal/service/credential`）仍以「主机名派生」作为可预测兜底密钥——
   拿到数据库就能解密全部托管凭据。

2. 改动：新增面板级密钥基础设施 `internal/secret`（主密钥来源：env `GOPANEL_BASTION_KEY`
   → 密钥文件 `data/master.key`（0600，首启自动生成并复用）；AES-256-GCM，
   密文格式 `enc:v2:<keyid>:<b64>`）；堡垒机凭据、DNS 账号凭据与安全码摘要统一经该包处理，
   并按 context 做密钥域分离（跨用途解密必定失败）；删除重复的
   `internal/service/credential` 包。

3. 阶段口径：本项目处于开发阶段，**不保留任何向后兼容**——撤销
   `GOPANEL_BASTION_SALT`、`legacyMasterSecret`（主机名派生）、`enc:v1:` 密文与
   无前缀明文兜底；非当前格式的存量一律按「格式非法」报错（`secret.ErrDecrypt`），
   需重新保存凭据；安全码摘要改由主密钥派生，升级后既有安全码需重置一次。

4. 备注：密钥文件路径由 `data/bastion.key` 改为 `data/master.key`（不再隶属堡垒机模块），
   `.gitignore` 同步忽略 `data/master.key` 与 `data/logs/`。

### 2026-09-22（堡垒机会话底座：会话表 / 录制回放 / 在线管理）

1. 起因：堡垒机此前只有「主机资产台账 + 安全码门禁 + Web SSH 终端」，无会话层抽象，
   缺少会话记录、录制回放、在线会话管理与强制下线能力。

2. 改动：新增 `bastion_session` 表与会话服务（建立/结束/落库、进程内在线注册表、空闲看护）；
   asciinema v2 会话录制（`data/bastion/replay/<日期>/<sid>.cast`）与回放下载；
   在线会话列表、旁观（只读 WebSocket + 一次性票据）、管理员强制下线；
   新增接口 `live-sessions` / `sessions` / `sessions/:id` / `:id/close` / `:id/monitor` /
   `session-monitor` / `:id/replay`；终端改为「登记会话 → 录制 → 泵接 → 收尾」，
   并修掉原 stdout 泵与 ping 协程并发写同一 WebSocket 的隐患。

3. 备注：会话登记失败即不提供终端（fail closed，保审计）；录制失败降级为不录制、不阻断会话；
   强制下线只投递关闭信号，收尾统一由终端主循环完成（单写者）。仅支持 SSH 协议。

### 2026-09-19（dev 线构建节点落点再切回 96C512G）

1. 起因：按要求再次把落点切到带 `96C512G` 容量标签的 ARM64 自托管机（BXY1 / BXY2）。

2. 改动：`.cnb/dev.yml` 的 `runner.tags` 容量标签由 `8C16G` 改为 `96C512G`；
   同步 `.cnb.yml` / `.cnb/dev-produce.yml` / `scripts/cnb/dev-docker-build.sh` /
   `docker/dev/README.md` 文案。

3. 备注：仅换容量标签，其余落点口径（`namespace: group`、不声明 `services` /
   `docker.image`）不变；若再失败，仍按「致命错误打印执行环境落点」那几行
   （hostname / `/.dockerenv` / PID 1）判断是落点问题还是执行形态问题。

### 2026-09-19（dev 线构建节点落点回退为 8C16G）

1. 起因：切到 `96C512G` 后构建仍未跑通（job 内探测不到 docker）。按要求先回退到原容量标签；
   同时「致命错误打印执行环境落点」（上一条）已落地，下次失败可直接看 hostname /
   `/.dockerenv` / PID 1 判定是落点问题还是执行形态问题。

2. 改动：`.cnb/dev.yml` 的 `runner.tags` 容量标签由 `96C512G` 改回 `8C16G`
   （当前清单命中 24.9 / 24.210 两台，均含 linux + arm64；24.210 另有 `host` 标签）；
   同步 `.cnb.yml` / `.cnb/dev-produce.yml` / `scripts/cnb/dev-docker-build.sh` /
   `docker/dev/README.md` 文案。

### 2026-09-19（完善失败日志：致命错误打印执行环境落点）

1. 起因：dev 线 `build-backend` 失败日志只有「引擎探测结论」，没有落点信息——
   要判断 job 落在哪台节点还得问运维；而自托管节点上 job 有可能跑在容器里，
   仅看 `uname` 分不清「节点名」与「容器 ID」。

2. 改动：
   - `scripts/cnb/dev-docker-build.sh`：新增 `fatal_facts()` + `trap … EXIT`，
     任何**非 0 退出**（显式 `die` 或 `set -e` 中断）都打印 hostname、
     `/etc/hostname`、`/.dockerenv` 容器标志与 PID 1 进程；**成功退出不打印**。
   - `.cnb/checks.yml`：`lint-check` / `lint-frontend` 的 fatal 出口统一收敛到
     `cnb_fatal()`（先打印落点再退出）；`check-dev-multistage` / `check-base-images` /
     `check-posix-sh` / `check-dockerfile-from-args` / `check-pr-branch-safeguards`
     五条门禁失败时也打印同一落点行；写法保持 POSIX sh（dash）兼容。

3. 验证：本地触发非法 `BUILD_MODE` 实测落点输出正常；`check-dev-multistage.sh` /
   `check-base-images.sh` / `check-posix-sh.sh` / `check-dockerfile-from-args.sh`
   全部通过（含 18 个 YAML script 块的 dash 解析）。

### 2026-09-19（dev 线构建节点落点由 8C16G 改为 96C512G）

1. 起因：需要 dev 线落到组织里带 `96C512G` 容量标签的 ARM64 自托管机验证节点直连构建。
   当前节点清单中带该标签的是 **BXY1**（`linux/arm64/cnb:arch:arm64:v8/96C512G`，权重 2）
   与 **BXY2**（额外含 `host` / `bxy2`，权重 1），两台均在线。

2. 改动：
   - `.cnb/dev.yml`：`runner.tags` 的容量标签由 `8C16G` 改为 `96C512G`；`namespace: group`
     与「不声明 `services` / `docker.image`」的节点直连口径保持不变；
   - 文案同步更新写死旧标签的位置：`.cnb.yml`、`.cnb/dev-produce.yml`、
     `scripts/cnb/dev-docker-build.sh`（报错提示）、`docker/dev/README.md`。
   - `check-dev-multistage.sh` 只断言 `runner.namespace` 存在与 `tags` 含 `arm64`，
     不含容量标签硬编码，故门禁不受影响（本地已跑通）。
   - 如需进一步只落其中一台，可叠加其独有标签（BXY2 另有 `bxy2` / `host`）。

### 2026-09-19（dev 线改为「自托管节点直连 docker」：删除 nsenter 方案与装包兜底）

1. 问题（fork 的 `master` push，节点 `orange-connector`）：`build-backend` 判红、返回码 1：
   `[cnb-host-docker] 未发现宿主机根目录 /host —— 无法在宿主机上执行 docker`、
   `[cnb-dev-build] 探测结论：job 内未找到引擎 CLI ...`、
   `[cnb-dev-build] 容器引擎 /usr/bin/docker 存在但不可用（info 失败）`。

2. 根因：**对自托管 Runner 的执行形态判断错误**。CNB 官方文档《构建节点》「限制」原文：
   「自定义 Runner 默认不开启 Docker 能力，**构建脚本直接运行在宿主机上**……
     不能使用基于 Docker 镜像的构建环境（`pipeline.docker.image` 等不会生效）」。
   而 dev 线此前的实现假设 job 落在容器里，于是走了两条都走不通的路：
   - 「nsenter 借宿主机命名空间」（`host-docker-env.sh`）：要求平台把宿主机根目录挂进
     任务容器，实测不存在 `/host`；
   - 「缺引擎就用包管理器装」：宿主机直跑时装到节点上（污染构建节点），且装出的
     dockerd 起不来（无 NET_ADMIN / overlay 权限，ISSUE #144）。
   对照：`mahjong` 之所以能跑通，是因为它走的是**官方节点 `cnb:arch:arm64:v8` +
   `services: [docker]`**，与自托管节点不是同一类落点。

3. 修复（dev 线改为节点直连）：
   - `.cnb/dev.yml`：runner 保持 `namespace: group` + `tags: [linux, arm64, 8C16G]`，
     **不声明** `services` / `docker.image`（官方未承诺自托管节点支持 dind，且
     ISSUE #144/#145 实测声明后 Prepare 返回 125）；`prepare-diag` 改为只调用
     `scripts/cnb/prepare-diag.sh`；
   - `scripts/cnb/dev-docker-build.sh`：删除 nsenter 分支、宿主机运行期复核、
     自动装包（`install_engine` / `DEV_ENGINE_INSTALL`）；引擎解析收敛为
     「硬编码 `/usr/bin/docker` 优先 → PATH → 常见路径」+ `docker info` 探活 +
     容器可用性探针，探不到即明确报错；新增显式
     `. scripts/cnb/sourced-guard.sh`（`SH_NEWLINE` 原先经 `host-docker-env.sh`
     间接获得，删脚本后会 unbound variable）；
   - `scripts/cnb/host-engine.sh`：删除「优先宿主机 nsenter」分支，只保留
     节点/容器内 docker CLI 解析（PR / release 的 dind 与之同形）；
   - `scripts/cnb/host-docker-env.sh`：**删除**（nsenter 实现整体退役）；
   - `.cnb/env.yml`：删除 `HOST_DOCKER_IMAGE` / `HOST_DOCKER_SKIP`；
   - `scripts/cnb/prepare-diag.sh`：新增「宿主 / 容器判定」（`/.dockerenv`、
     `/proc/1/cgroup`、`hostname`）、socket 可写性（`-S` / `-w`）、当前用户与所属组、
     `docker version` / `docker info` 摘要；包管理器只记录、不再触发任何安装动作；
   - `scripts/cnb/check-dev-multistage.sh`：3.65 / 3.7 / 3.85 / 3.95 断言改为节点直连，
     并新增反向断言（代码行不得出现 `nsenter` / `host-docker-env` / `HOST_DOCKER_*`、
     不得用包管理器装 docker）；3.6 节「不得声明 services / docker.image」保留；
   - `.cnb/checks.yml`、`.cnb.yml`、`.cnb/dev-produce.yml`、`release-prepare.sh`、
     `check-base-images.sh`、`sourced-guard.sh`、`docker/dev/Dockerfile.lint`：
     注释口径同步为节点直连。

4. 节点侧前置条件（需运维保证）：dockerd 在运行、运行用户可访问
   `/var/run/docker.sock`、节点能拉取基础镜像。诊断依据取同次构建 `prepare-diag` 输出。

5. 验证：本地门禁全绿（`check-dev-multistage` / `check-posix-sh` /
   `check-yaml-script-posix` / `check-base-images` / `check-dockerfile-from-args`）。

6. **验证阶段暴露并修复的两个「从未被执行到」的 bug**（2026-09-19 fork 构建，
   节点直连已生效：`/usr/bin/docker` 命中、`dockerd 28.0.1` 可读、
   `buildx 0.19.3` 可用）：
   - `engine_login` 用了 `--password-stdin` 却**未接管道**，非交互环境下 docker 直接报
     `Error: Cannot perform an interactive login from a non TTY device`（返回码 1）。
     修复：`printf '%s' "$CNB_TOKEN" | run_engine login -u … --password-stdin …`；
     登录失败只告警不中断（凭据可能已存在于节点 `~/.docker/config.json`，
     真实鉴权问题会在推送阶段以明确错误暴露，不假绿）。
   - `run_build` 把公共 `--build-arg` 拼在**子命令之前**
     （`docker --build-arg X=Y buildx build …`），会被 docker 当作全局 flag 而报
     `unknown flag: --build-arg`。修复：删除该封装，改由 `build_image` 自行拼装
     `docker buildx build --build-arg … --platform … --push -t … -f … .`，
     并保留 buildx 缺失时的 `docker build` + `docker push` 回退路径。
   ⚠️ 两点都属「脚本从未走到该分支」才长期潜伏的缺陷，提醒后续改动务必用
   `DOCKER=<替身> BUILD_MODE=artifact` 做一次 argv 演练（本次即以此定位）。

### 2026-09-19（Gate 的「是否被 source」判定：相对/绝对路径归一化）

1. 问题（构建 `cnb-g7u-1k2rmvem4`）：
   `check-posix-sh` 415ms 判红，`sourced-guard.sh 在 sh 下可加载且判定正确` 这条用例挂掉：
   `期望「执行」却判为「被 source」`，后续 stage 全部 skipped。

2. 根因：`cnb_sourced` 的 POSIX sh 分支拿 `"$_caller" != "$_self"` **逐字符**比较。
   而真实场景里两者字面量必然不同 ——
   - 被 source 的脚本内部：POSIX sh 没有 `BASH_SOURCE`，`${BASH_SOURCE:-$0}` 退化成 `$0`，
     而 `$0` 在 `sh -c '<片段>'` 里是**命令字符串**（本仓库统一写 `. scripts/cnb/xxx.sh`，相对路径）；
   - 调用方传入的 `$0`：直接执行时是**绝对路径**（或带 `../` 的深路径）。
   于是「明明直接执行」被判成「被 source」，`host-engine.sh` / `mirror-env.sh` /
   `image-env.sh` 的入口守卫一律误拒（`sourced-guard.sh` 的 `dash -n` 语法检查是过的，
   所以只有这条**运行期**用例能抓到）。

3. 修复：
   - 新增 `cnb_abspath`（`cd <dir> && pwd`，不依赖 `realpath` / `readlink -f`），
     `cnb_sourced` 先把 self / caller 归一化为绝对路径再比较。
   - bash 分支改用 `eval 'printf %s "${BASH_SOURCE:-}"'` 取**真实值**：
     顶层（脚本主体直接调用）时裸 `$BASH_SOURCE` 为空串，但 `${BASH_SOURCE:-}` 会取到 `$0`
     （bash 对该变量的特例）→ `[ -n ... ]` 恒真，反过来把「直接执行」误判成「被 source」。
     `_caller` 也统一归一化后比较（原先只在 POSIX 分支归一化）。
   - 自检补齐回归用例：绝对路径 / `./` 形态 / 裸文件名三种 `$0` 都要判为「执行」，
     且**不依赖当前工作目录**；`_assert` 的期望串改单引号，避免 `$0` 被提前展开。
   - `check-posix-sh.sh` 新增两条运行期断言：相对 self vs 绝对 `$0` 判为「执行」、
     `mirror-env.sh` 直接执行不被误拒（旧实现下第一条必红）。

4. 验证：`dash` / `bash` / `sh` × 仓库根 / 子目录 / 仓库外，自检与整条
   `check-posix-sh` 门禁全绿；其余门禁（base-images / dev-multistage /
   dockerfile-from-args / yaml-script-posix / pr-branch-safeguards）不受影响。

### 2026-09-19（dev 线门禁拿不到引擎：改走宿主机 docker + 门禁专用工具链镜像）

1. 问题（fork 的 `master` push，构建 `cnb-vd8-1k2qop3m9`）：
   `lint-check` **231ms** 判红、后续 stage 全部 skipped：
   `未找到 go，也未找到可用的 docker / podman / nerdctl（需 socket 可达）—— 无法执行 lint-check`。

2. 根因（两层）：
   - dev 的 job 落在自托管节点的**容器**里：容器内没有 go、没有 docker CLI，
     也看不到节点的 `/var/run/docker.sock`（自托管 Runner 默认不注入）。
     而旧探测要求「容器内 CLI **且** socket 存在」→ 必落空；`lint-check` 又是 `stages`
     的第一个，于是整条 dev 流水线秒红。
   - 即便有引擎，`docker run golang:1.26-alpine go vet` 也不成立：本仓库 `go vet`
     会编译 `frontend/embed`（`//go:embed dist`），而 `frontend/embed/dist` 在
     干净检出里不存在（被 `.gitignore` 的 `/dist` 忽略）→ `pattern dist: no matching files found`。

3. 修复：
   - 新增 `scripts/cnb/host-engine.sh`（`cnb_resolve_engine`）：**优先宿主机 docker**
     （复用 `host-docker-env.sh` 的 nsenter 路径，ISSUE #151 起 dev 构建线已在用），
     探不到才回退容器内 CLI；两条都没有仍明确报错（不静默假绿）。
     ⚠️ 在 `set -e` 下调库改为「`set +e` → source → 取返回码 → `set -e`」：
     `host-docker-env.sh` 失败时的 `return 1` 会终止整个调用方脚本
     （现场：日志停在 `[cnb-host-docker] 未发现宿主机根目录` 之后什么都没有）。
     ⚠️ 导出变量不带 `CNB_` 前缀（`GATE_ENGINE_*`）：平台保留该前缀，语义校验会拦；
     共享的换行常量同步改名 `SH_NEWLINE`。
   - 新增 `docker/dev/Dockerfile.lint`：`golang:*-alpine`（自带 Go **与 Node 运行时**）
     + pnpm + `go mod download all` + 前端依赖层；门禁在容器内
     `pnpm build` → `frontend/embed/dist` → `go vet` → `go run ./tool/checkline`。
     构建上下文只放 5 个清单文件（最小上下文）；源码树用 `git archive HEAD` 导出
     （天然不含 node_modules / dist），依赖经 `-v` 挂入，门禁零额外下载。
   - `.cnb/checks.yml`：`lint-check` / `lint-frontend` 的引擎解析与节点 socket 判定
     统一交给 `host-engine.sh`（正文注释同步更新）。
   - `.cnb/release-stages.yml`：4 次 buildx 统一追加 `$BUILDX_ARGS`
     （`release-prepare.sh` 生成 = `--proj-name <repo-slug>`），避免同一 pipeline 内
     连续/并发 buildx 撞 scope 名。
   - 门禁自检同步：`check-dev-multistage.sh` 新增「门禁必须接入 host-engine.sh /
     `set -e` 安全降级 / 工具链镜像存在且走 ARG」断言；
     `check-base-images.sh` 把 `docker/dev/Dockerfile.lint` 纳入一致性清单。

### 2026-09-19（四度修复 CI 门禁：参数经「字符串 + 裸 $VAR」全部丢失）

1. 问题（PR #162 门禁仍红，且**报错为空**）：
   `lint-check` / `lint-frontend` 走到引擎分支后日志只剩一行
   `[lint-...] 宿主机无 go，改用 /usr/local/bin/docker run <image> 执行`，
   docker 一条参数都没收到；dev 线同源表现为 `Unknown shim executable: --`。

2. 根因（把 bash 的「数组」经验换成「空格分隔字符串 + 裸 $VAR 展开」不成立）：
   - `EXTRA_ARGS=""` / `ENTRY_ARGS="--entrypoint="` / `$DOCKER_CMD_SET` 这类变量
     在命令里**裸展开**时，会被平台解析 script 块再剥一层引号 → 展开成空串，
     于是 `docker run --rm <空> -v ...` 变成 `docker run --rm -v ...`（`--entrypoint` 丢失），
     更严重的是整段 argv 直接为空。
   - 反向也走过一次：改成 `'docker' 'run'` 单引号包裹再 `set -- $VAR` ——
     `set --` 只做分词、**不做引号去除**，还原出来是带引号的字面量（dash / bash 一致）。
   - 另外 `set --` 只影响「当前函数」的位置参数：把它包成函数后带不出到调用方
     （dash / bash 一致），调用方 `"$@"` 恒为空（本地均已逐个复现）。

3. 修复：**统一改用 `set --` 位置参数**（引号由 shell 本人解析，不经过平台解析器）：
   - `.cnb/checks.yml`：`lint-check` / `lint-frontend` 的 `EXTRA_ARGS` / `ENTRY_ARGS`
     字符串 → `set -- run --rm [--entrypoint=]` + 逐项 `set -- "$@" ...`，
     执行处统一 `"$ENGINE_BIN" "$@"`；回退分支同样重建位参。
     保留同分支上「`VAR="$(cmd)" || rc=$?` 抵消 set -e」「`info` 真探活后再选路径」
     「`--entrypoint=` 覆盖 node 镜像 ENTRYPOINT」「挂载点用 `$PWD`」等既有修复。
   - `scripts/cnb/host-docker-env.sh`：`HOST_DOCKER_WRAP` → **`HOST_DOCKER_SET`**
     （换行分隔的位参序列）；内部用真实 `set --` 逐元素构造，
     `nsenter ... -- docker` 的裸 `--` 与 `--entrypoint=` 都是独立位参。
   - `scripts/cnb/dev-docker-build.sh`：`DOCKER_CMD_SET` / `BUILD_ARGS_SET` 同改；
     新增 `run_engine` / `run_build` / `run_push` 三个封装收敛全部 docker 调用
     （各自内联展开 → 拼 argv → 执行），涵盖登录 / buildx 探测 / 运行期复核 /
     `info` / 探针 / 构建 / 推送。
   - `.cnb/release-stages.yml`：三个 buildx stage 的 `tags=(...)` bash 数组 → `set --`。
   - 位参序列化用**换行分隔**（元素内不可能有换行），可安全承载空格
     （如 `sh -c "<多词脚本>"`）/ 空值 / 通配符；还原是**内联片段**
     （不是函数）：`IFS="$CNB_NL"` + `set -- $VAR` + 还原 IFS，
     片段与 `CNB_NL` 常量放进共享的 `scripts/cnb/sourced-guard.sh`。
   - `scripts/cnb/check-dev-multistage.sh`：断言从历史实现名
     （`HOST_DOCKER_WRAP` / `ENGINE_WRAP`）改为现行接口名
     （`HOST_DOCKER_SET` / `DOCKER_CMD_SET` / `run_engine`）。

4. 验证（本地真跑，逐参数对拍）：
   - 门禁全绿：`check-posix-sh` / `check-base-images` / `check-dev-multistage` /
     `check-dockerfile-from-args` / `check-pr-branch-safeguards` +
     `node .cnb/tools/resolve-check.js`；
   - 用 python 按平台姿势取出 `.cnb/*.yml` 的全部 `script: |` 块，`dash -n` 全通过；
   - 伪造 `docker` 只打印 argv，分别在 **dash 与 bash** 下跑：
     ① dev 全流程（宿主机模式）② 两个门禁的引擎分支 ③ 两个门禁的回退公网分支
     ④ 门禁的「无引擎回退本机 node/go」分支；
     断言 argv 逐项一致 —— 含 `--entrypoint=` 空值、`nsenter ... -- docker` 裸 `--`、
     多词 `sh -c` 脚本、`--build-arg` 串，且两 shell 输出完全相同。
   - 额外确认「回退公网」不再是死代码（此前 `set -e` 会让它永远不执行）。

### 2026-09-19（修复 CI 门禁：门禁不再调用 node / bash，引擎真探活后再选路径）

1. 问题：本仓库 `lint-frontend` 连续被判红，日志在两种形态间摆动：
   `Error: Cannot find module '/app/bash'` / `ReferenceError: /workspace is not defined ... [eval]:1`
   以及 `docker: invalid reference format ... -v: command not found`。
   说明执行的**不是门禁本身想要的命令**。

2. 根因一（判定条件错）：`.cnb/checks.yml` 用 `command -v node` 判
   「容器内执行 or 用 `docker run` 包一层」。但平台 job 可能是 node 系镜像，
   这一步**必然命中** → 进了容器内分支；而该 job 里
   ①`bash` 不保证存在（→ `Cannot find module '/app/bash'`）、
   ②没有 docker（socket 未挂载，`docker run` 直接 125/127）。
   上一轮已修的「`node:22-alpine` ENTRYPOINT 吞掉 `sh -c`」是同一类问题的另一半。

3. 根因二（探测不等于能力）：引擎只做了「CLI 存在 + socket 文件存在」判断，
   没有真探活；`docker run` 失败时会以 125/127 直接退出，**盖掉**后面的回退分支。

4. 根因三（`-w` 会被忽略）：`-v "$PWD":/app -w /app` 在挂载点与镜像默认 WORKDIR
   不一致时，docker 会忽略 `-w` 并保留镜像 ENTRYPOINT/CMD，把要跑的命令吞掉。

5. 修复（`.cnb/checks.yml`）：
   - `lint-frontend` 判定顺序改为「引擎优先、本机 node 兜底」，全程只用 `sh`：
     引擎必须 `info` 探活通过才采用；不可用则回退**本机** node
     （先 `pnpm`，仅在本机没有 pnpm 时才 `npm i -g pnpm@12.1.0`）；
     两者都没有 → 明确判红（不假绿）；
   - 包裹容器的挂载点改为 `-v "$PWD":$PWD -w $PWD`，与镜像 WORKDIR 天然一致；
   - `lint-check` 同步：引擎先 `info` 探活，不可用则回退本机 go；
   - 文件头补「门禁不得调用 node、不得假设 bash 存在」的口径说明。

6. 验证：
   - 语法/门禁：`check-posix-sh`、`check-yaml-script-posix`、`check-base-images`、
     `check-dev-multistage`、`check-dockerfile-from-args`、`resolve-check`、
     `check-pr-branch-safeguards` 本地全绿；
   - 行为（stub 引擎复现三种环境，bash 与 dash 下都实测）：
     A 有 docker CLI 但 daemon 不可达 + 本机有 node → 回退本机 node，
       真实跑通 `pnpm typecheck` + `pnpm lint`（0 warnings / 0 errors）；
     B daemon 可达 → 走 `docker run`，argv 断言为
       `-v /workspace:/workspace -w /workspace node:22-alpine sh -c '<lint>'`；
     C 无引擎且无 node → 明确判红、不假绿。

### 2026-09-19（修复 CI 门禁：node 镜像自带 ENTRYPOINT 吞掉 `sh -c`，门禁返回 1）

1. 问题（PR #162 门禁三次失败）：`lint-frontend` stage
   `错误信息: 任务执行失败，返回码：1`，日志结尾为：

   ```
   [lint-frontend] 宿主机无 node，改用 /usr/local/bin/docker run node:22-alpine 执行
   Unable to find image 'node:22-alpine' locally
   ...
   Error: Cannot find module '/app/bash'
       at Function.executeUserEntryPoint [as runMain] (node:internal/main/run_main_module:17:47)
   ```

   注意：镜像**拉取成功**（`Status: Downloaded newer image for node:22-alpine`），
   报错来自 **image 内部**——说明不是网络/镜像地址问题，而是「命令没按预期执行」。

2. 根因一（ENTRYPOINT 吞参数）：`node:22-alpine` 的
   `ENTRYPOINT` 是 `docker-entrypoint.sh`，`CMD` 是 `node`。该 entrypoint 的语义是
   「若第一个参数不是镜像内的可执行命令，就在它前面补 `node`」。
   于是 `docker run … node:22-alpine bash -c "<cmd>"` 实际执行的是
   `node bash -c "<cmd>"` —— node 把 `bash` 当成脚本路径，
   在工作目录 `/app` 下拼成 `/app/bash` 去 require，抛出
   `Cannot find module '/app/bash'`。

   为什么 `lint-check` 没这个问题：`golang:1.26-alpine`（官方 golang alpine 镜像）
   **没有 ENTRYPOINT**，命令直接执行，所以那边一直正常。
   这也是「同一个 bug 只在 lint-frontend 暴露」的原因。

3. 根因二（alpine 里没有 bash）：`node:22-alpine` 是 Alpine，
   镜像内**只有 busybox `sh`，没有 bash**。即便覆盖了 ENTRYPOINT，
   `bash -c` 也会以 `bash: not found` 失败。两处必须一起修。

4. 修复（`.cnb/checks.yml` 的 `.lint-frontend-cnb`）：
   - 包裹容器时加 `--entrypoint=` 覆盖镜像自带的 ENTRYPOINT
     （`--entrypoint=` 是「单个 argv 的空值」写法，与 `host-docker-env.sh` 同款；
     本文件由平台 `sh`(dash) 执行，不能写 `--entrypoint ""`，也不能用 bash 数组）；
   - 容器内的解释器由 `bash -c` 改为 `sh -c`（Alpine 与 golang:alpine 都自带 `sh`）；
   - 宿主侧（有 node 时）的 `bash -c` 同样改 `sh -c`，两端语义保持一致。

5. 验证：
   - 本地用 `sh -c` 跑完整 `LINT_CMD`（`pnpm install --frozen-lockfile` +
     `pnpm typecheck` + `pnpm lint`）：全绿，typecheck 0 error、oxlint 0 warning；
   - 以 fake docker 复刻命令拼接，确认最终行为
     `docker run --rm --entrypoint= … node:22-alpine sh -c "<cmd>"`；
   - 门禁回归：`check-posix-sh` / `check-yaml-script-posix`（含 set -e 死代码语义检查）/
     `check-base-images` / `check-dev-multistage` / `check-dockerfile-from-args` /
     `check-pr-branch-safeguards` 本地全绿。


### 2026-09-19（修复 CI 门禁：set -e 下回退逻辑是死代码 + 回退判据误伤）

1. 问题（PR #162 门禁失败）：`lint-frontend` stage
   `错误信息: 任务执行失败，返回码：125`，
   日志在 `[lint-frontend] 宿主机无 node，改用 docker run …` 之后**戛然而止**——
   既没有 docker 的报错输出，也没有「回退公网」的日志。

2. 根因（真缺陷，非镜像地址本身）：`.cnb/checks.yml` 的 lint-check / lint-frontend
   用的是 `set -e` + 命令替换取返回码：
   ```sh
   _run_out="$(docker run ... 2>&1)"
   _run_rc=$?                      # ← 执行不到
   printf '%s\n' "$_run_out"       # ← 执行不到（所以日志没有 docker 报错）
   if [ "$_run_rc" != "0" ]; then  # ← 死代码
     ... 回退公网 ...
   fi
   ```
   `set -e` 下**命令替换失败会立刻以该返回码退出**，因此
   `docker run` 的返回码 125 原样泄漏、已捕获的输出从未打印、
   「镜像拉不到就回退公网」的分支从未执行。这才是「只看到 125、
   看不到原因、也没走回退」的直接原因（Harbor 内网不可达只是触发条件）。

3. 根因（第二处，回退判据过宽）：失败特征串里含裸 `*"not found"*`，
   会把 `container not found` / `executable file not found` 这类**与拉镜像无关**
   的真实门禁失败误判成「镜像拉不到」而回退，掩盖真正的报错。
   收窄为 `*"manifest for"*"not found"*`（只匹配 manifest 缺失）。
   ⚠️ 注意 dash 不支持 `*"a"* *"b"*`（同一模式里两个 glob）写法，会
   `Syntax error: word unexpected`，必须写成 `*"a"*"b"*`。

4. 修复：
   - 两处改为 `_run_rc=0; _run_out="$(cmd 2>&1)" || _run_rc=$?`，
     使回退与输出打印的代码**真正可达**；
   - `check-yaml-script-posix.sh` 增加**语义检查**：在含 `set -e` 的 script 块里，
     扫描 `VAR="$(...)"` 后紧邻 `VAR2=$?` 的写法并判红 ——
     这类问题语法合法，`dash -n` 抓不到，必须文本兜底；
     同时头部补上了这条坑的完整说明。

5. 验证（本地以 fake docker 复刻三种情形）：
   - Harbor 地址 + `dial tcp i/o timeout` → **回退公网并成功**（修复前这段是死代码）；
   - 公网地址 + 同样报错 → 直接以真实返回码失败（主镜像=回退镜像，不做无谓重跑）；
   - 真实门禁失败（`error TS2322`）→ **不触发回退**、返回码 1、报错原样可见；
   - 回归门禁：把上述旧写法放回临时 YAML，`check-yaml-script-posix.sh` 正确判红；
     正确写法不误报。五个门禁脚本本地全绿。

### 2026-09-19（修复 CI 门禁：基础镜像 Harbor 不可达 + 平台 sh 不兼容）

1. 问题（PR #162 门禁二次失败）：`lint-frontend` stage 失败，
   `错误信息: 任务执行失败，返回码：125`，日志结尾为
   `failed to resolve reference "harbor.liumou.site/arm64/node:22-alpine":
   dial tcp 10.18.24.245:443: i/o timeout`。

2. 根因一（镜像来源）：`harbor.liumou.site` 解析到 **10.18.24.245**（10.x 内网地址），
   自托管 dev 节点可达，但 **PR / release 的平台构建机不在该网段**。
   PR 门禁 `lint-frontend` 在节点无 node 时走 `docker run <NODE_IMAGE>`，
   而 `NODE_IMAGE` 仍指向 Harbor —— 于是拉镜像超时、返回码 125 判红。
   （与 ISSUE #159「四处写法一致但 Harbor 缺 tag」是同一类坑：一致性自检过了，
   构建时才因为「不可达 / 不存在」失败。）

3. 根因二（脚本 sh 不兼容，与上一次修复同类但漏了两处）：
   `scripts/cnb/host-docker-env.sh` 与 `scripts/cnb/dev-docker-build.sh`
   仍大量使用 **bash 数组**（`x=()` / `"${x[@]}"` / `x+=(...)`），
   而平台 script 由 `sh`（dash）执行 → `Syntax error: "(" unexpected`。
   上一个 PR 的 `check-posix-sh` 门禁没覆盖到这两个文件。

4. 修复：
   - `.images-cn.build`（唯一取值来源）+ `scripts/cnb/image-env.sh` 默认值 +
     6 个 Dockerfile 的 `ARG *_IMAGE` 默认值，**四处同步**把 `node` / `golang`
     从 Harbor 改为公网官方简名，至此 5 项基础镜像全走 `docker.io`；
   - `host-docker-env.sh`：`HOST_DOCKER_WRAP` 由**数组改为空格分隔字符串**
     （`x=()` / `x+=()` / `"${x[@]}"` 全部去掉），候选镜像去重改用
     `case " $_DEDUP " in *" $_i "*)` 子串匹配；"是否被 source" 判断复用
     `scripts/cnb/sourced-guard.sh`；
   - `dev-docker-build.sh`：`DOCKER_CMD` / `ENGINE_WRAP` / `BUILD_ARGS` / `push_args`
     同样数组改字符串，调用处**有意不加引号展开**（SC2086，分词即参数拆分）；
     `build_image` 内的 `local` 变量改为 `_bi_` 前缀普通变量（POSIX 不保证 `local`）；
   - 门禁 `check-posix-sh.sh` 的 `dash -n` 清单补上这两个文件（漏洞已堵）；
   - 与同分支上「门禁工具链镜像拉取失败时回退公网」的改动**互补而非重复**：
     那处是**运行期兜底**（按报错文本判断是「镜像拉不到」还是「代码没过门禁」，
     前者回退公网、后者原样失败），本次是**根因修复**（地址本身不再指向不可达的 Harbor，
     正常路径根本不会触发回退）。
   - 同步 `.cnb.yml` / `.cnb/env.yml` / `.cnb/checks.yml` / `.cnb/pr.yml` /
     `.cnb/release*.yml` / `.cnb/mirror-check.yml` / `README_docker.md` /
     `docker/dev/README.md` 的注释与说明。

5. 验证：`sh`（dash）与 `bash` 下 `source` 两个 env 脚本、`source` 引擎探测脚本、
   `dash -n` 全部脚本 + 17 个 YAML script 块均通过；
   `check-posix-sh` / `check-base-images` / `check-dev-multistage` /
   `check-dockerfile-from-args` 四个门禁本地全绿。

### 2026-09-19（修复 CI 门禁：脚本在 sh 下 Bad substitution）

1. 问题（PR #162 门禁失败）：`lint-check` 秒红，日志仅一行
   `sh: 40: scripts/cnb/mirror-env.sh: Bad substitution`，
   与本次改动（安装向导 / swagger）无关。

2. 根因：`scripts/cnb/mirror-env.sh` / `image-env.sh` 用
   `[ "${BASH_SOURCE[0]}" != "${0}" ]` 判断「是否被 source」——
   数组下标 `${X[i]}` 是 **bash 专有**语法。流水线 script 块由平台以
   `sh`（debian → dash）执行，dash 直接 `Bad substitution` 并退出
   （`set -e` 下整条 stage 秒失败），镜像加速脚本实际从未生效。

3. 修复：
   - 新增 `scripts/cnb/sourced-guard.sh`：`cnb_sourced` 函数的 POSIX 兼容实现
     （bash 用 `BASH_SOURCE`、zsh 用 `ZSH_EVAL_CONTEXT`、dash 用 `$0` 惯例近似），
     并自带 `selftest`；
   - `mirror-env.sh` / `image-env.sh` 改为 source 该 guard，不再出现 bash 数组下标；
   - 修掉同一类问题的**第二处**：`.cnb/checks.yml` 的 lint-check / lint-frontend
     script 块用了 bash 数组 `EXTRA_ARGS=()` / `"${EXTRA_ARGS[@]}"`，
     `.cnb/release-stages.yml` 用了 `tags=(...)` / `"${tags[@]}"`——
     改完 mirror-env.sh 后，这几处立刻以
     `sh: 37: Syntax error: "(" unexpected` 接着红。全部改为普通字符串
     （`EXTRA_ARGS=""` / `tags="..."`）+ 有意不加引号展开（SC2086），语义等价；
   - 新增门禁 `scripts/cnb/check-posix-sh.sh` + `.check-posix-sh-cnb` stage：
     ① **真的用 sh source 一遍** mirror-env.sh / image-env.sh 并断言关键变量已生效
        （`dash -n` 抓不到运行时 `Bad substitution`，故不只做语法检查）；
     ② 对被 sh 执行的脚本做 `dash -n`；
     ③ 由 `scripts/cnb/check-yaml-script-posix.sh` 抽出所有 YAML `script: |` 块做 `dash -n`；
     已接入 PR / dev / release 三条流水线。

4. 附带修复：门禁包裹容器用的工具链镜像（`NODE_IMAGE` / `GOLANG_IMAGE` 指向的
   `harbor.liumou.site/arm64/*`）在 Harbor 不可达时会让 lint stage 直接红
   （`dial tcp 10.18.24.245:443: i/o timeout` / `failed to resolve reference`）。
   按 ISSUE #159 同一原则（「内网没有的直接使用公网」），
   lint-check / lint-frontend 的 `docker run` 分支新增**仅针对镜像拉取失败**的公网回退
   （用输出特征判定，代码本身没通过门禁仍原样失败，不被回退掩盖）。

5. 验证：`sh`（dash）与 `bash` 两种解释器下，
   直接执行、被 source、绝对路径调用等姿势均通过；
   复现原写法（脚本内 `${BASH_SOURCE[0]}`、YAML 内 `EXTRA_ARGS=()`）后
   门禁均能稳定判红，报错与线上一致。

### 2026-09-19（修复前后端接口不匹配：安装向导 404）

1. 问题（Issue #161）：浏览器 `POST /api/setup/admin` 返回 `404 Not Found`，
   安装向导无法创建管理员。

2. 根因：安装向导路由注册在**裸 `/setup`**（`e.Group("/setup")`），
   而前端 `client.ts` 的 `baseURL` 为 `/api`，实际请求 `/api/setup/admin`；
   同时安全入口中间件只兜 `/api/*`，向导接口脱离 `/api` 也绕过了入口校验。
   前端 `setup.ts` 的 `submitSetupAdmin` / `submitSetupDB` 因此全部 404。

3. 后端修复：
   - `internal/handler/setup/setup.go`：路由收敛到 `/api/setup/{state,admin,db}`，
     由 `server.go` 的 `api` 分组（含 `EntranceGuard`）统一挂载；
   - 新增 `POST /api/setup/db` 兼容接口：数据库连接已前移到启动阶段
     （`config.toml` / `GOPANEL_DB_*`），该接口校验参数后返回生效的类型与库名，
     不再改写连接信息，供仍按「两步提交」调用的调用方使用；
   - 响应统一为 `{code,message,data}` 信封，安装状态位于 `data.installed`；
   - `internal/server/setup_smoke_test.go` 同步到新契约（路径 + 信封解包）。

4. Swagger 注解补全与重新生成：
   - 恢复在「移除 webcore」重构中丢失的接口注解，覆盖 auth / setup / user /
     proxy / upstream / hostnode / certificate / bastion / ssh / dnsaccount /
     store / firewall / port / system / upgrade / docker / cors / config-path /
     config-sync / ip-whitelist / login-lock / safe-entry 等域，共 113 个路径；
   - 文档信息注解（`@title` 等）落回 `cmd/gopanel/main.go`，
     执行 `swag init -g cmd/gopanel/main.go -o docs --parseDependency --parseInternal`
     重新生成 `docs/docs.go`、`docs/swagger.json`、`docs/swagger.yaml`；
   - `internal/response` 新增 `ListEnvelope` 作为分页列表的文档模型；
   - 为守住 checkline「单文件 ≤ 250 行」门禁，把解析工具函数与部分 handler
     拆到同包新文件（`*_util.go` / `*_crud.go` / `*_node.go` / `auth_cookie.go`）。

5. 前端适配：
   - `src/api/setup.ts` 对齐真实接口：新增 `fetchSetupState()`（`GET /api/setup/state`），
     明确 `submitSetupDB` / `submitSetupAdmin` 的返回类型；
   - `src/types/setup/response.ts`：`SetupProgress.Timestamp` 改为可选
     （后端不下发），字段语义与 swagger 对齐。

6. 验证：
   - 真实二进制起服务后全链路通过：`/api/auth/entry` → `/api/setup/state`
     → `/api/setup/db` → `/api/setup/admin` → `/api/setup/state(installed=true)`
     → `/api/progress` → SM2 登录返回 token → `/api/user/info`；
   - 错误语义正确：已安装重复创建 409、弱密码 400、缺参 400、非法用户名 400；
   - 门禁：`go vet ./internal/... ./cmd/gopanel/ ./frontend/embed/ ./tool/...`、
     `go run ./tool/checkline internal cmd frontend/embed`、
     `go test ./internal/... ./cmd/...`、前端 `tsc --noEmit` + `oxlint` + `prettier` 全通过。


### 2026-09-17（新增 -se / -sr：打印与重置安全访问入口 URL）

1. 需求（Issue #128）：支持传参打印当前使用的安全访问入口 URL。
   安全入口启用后登录页只能通过 `/<随机路径>/login` 访问，
   而引导页与 `/api/auth/entry` 都刻意不下发随机路径（防扫描器），
   忘记路径时缺少可用的命令行出口——本次补齐。

2. 新增命令行参数（`cmd/gopanel/entry.go`）：
   - `-se` / `-entry[=URL]`：打印当前安全入口的完整登录地址、相对路径与入口基路径；
     未启用安全入口时打印普通登录地址 `/login`，语义与 webcore 旧参数一致；
   - `-sr` / `-reset-entry[=URL]`：重置随机路径并打印新地址（旧地址立即失效）；
   - 环境变量等价入口：`GOPANEL_ENTRY=1`（查看）、`GOPANEL_ENTRY_RESET=1`（重置）；
   - 可选 `URL` 值 / `GOPANEL_BASE_URL` 作为站点地址前缀（如 `-se=https://panel.example.com`），
     未提供时按「主机名 + 管理后台端口」推断，并兼容编排直填的 `HOST` / `PORT`；
     输出始终附「相对路径」，域名 / 反代部署可直接拼接。
   - 值门禁：这两个参数在 `-h` 帮助与 README 参数表中同步登记；
     位置在「版本分支之后、日志初始化之前」，命令不启动服务、不初始化日志，
     只读 / 写 `system.safe_entry` KV 后退出，容器内可直接 `docker exec` 使用。

3. 排障友好：数据库不可用（未连接 / 未安装）或配置非法时，
   打印连接摘要与排查提示后**以 0 退出**——`docker exec` 的调用方不会把结果误判为进程崩溃；
   该路径同时屏蔽 GORM 默认控制台日志（KV 记录不存在时的 `record not found` 噪声）。

4. 文档与引导页：
   - `README.md` 参数表补齐 `-se` / `-sr` 两行与 `GOPANEL_ENTRY` / `GOPANEL_ENTRY_RESET` /
     `GOPANEL_BASE_URL` 三个环境变量，「安全入口」章节的「历史参数不存在，请直连数据库」改为命令行用法示例；
   - `docs/README.md`、`scripts/check-deploy.sh` 的提示同步为 `./GoPanel -se` / `./GoPanel -sr`；
   - 后端引导页文案（`internal/handler/auth/entry.go`）从「查询数据库记录」改为给出上述命令，
     与前端 `views/error/SafeEntry.tsx` 既有文案对齐。

5. 测试（`cmd/gopanel/entry_test.go`）：参数解析（裸值 / `=URL` / 长名 / 与其它参数混合）、
   命令与环境变量合并与触发判定、站点前缀解析（补协议 / 去尾斜杠 / 裸 `HOST`+`PORT`）、
   两种状态的输出内容、端到端「启用后打印与库一致」「重置后路径变更并落库」、
   配置非法时以 0 退出不 panic；`go vet` / `checkline` / 相关包 `go test` 全绿。

### 2026-09-17（容器导出：编排来源容器改为导出完整原始 yml）

1. 需求（Issue #123 追加）：容器本身就是通过 yml 编排起来的时候，应当导出**完整 yml**，
   而不是把同一编排下的每个容器各导出一份。本次按此调整导出策略。

2. 编排来源识别（`export_source.go`）：读取 compose 自身写入的标签判定，不依赖猜测——
   `com.docker.compose.project` / `com.docker.compose.project.config_files` /
   `com.docker.compose.project.working_dir` / `com.docker.compose.service`；
   兼容短前缀（`compose.project`）与 docker-compose v1 只写 project/service 的情况
   （用「工作目录 + 常见文件名」探测）；`oneoff=True`（`compose run` 临时容器）不参与编排导出。
   标签里的原始文件路径与探测路径都会做存在性校验，只有真实可读的文件才导出，
   因此**容器已删、编排文件已丢**的场景会自动退回逐容器反推。

3. 单容器导出（`GET /manager/docker/container_export?id=`）：
   - 编排来源 → 导出项目**完整原始 yml 原文**（注释、变量引用、profiles、锚点全保留），
     文件名 `<项目名>-<原文件名>.yml`；多文件编排（`-f a.yml -f b.yml`）按顺序合并并在每段
     加来源注释；文件头注明项目名 / 工作目录 / 原始路径 / 恢复方式；
   - 非编排来源 → 仍按 `docker inspect` 反推 `<容器名>-compose.yml`；
   - 响应头 `X-GoPanel-Export-Source: compose|derived` 告知前端本次走的是哪条路径。

4. 全量导出（`GET /manager/docker/container_export_all`）：先按 compose 项目分组，
   **同项目容器合并为一个目录** `compose/<项目名>/`，内含合并后的原始 yml 与 `.env`（存在才带），
   项目下所有容器只覆盖一次、不重复导出；非编排容器仍逐份反推；
   README 清单新增「编排项目（原始 yml，未改写）」区块，列出项目名、覆盖容器数与文件清单。

5. 前端：`requestBlobWithHeaders` 读取响应头，`exportDockerContainer` 返回 `{blob, source}`，
   行内「导出」按来源提示「已导出完整原始 yml」或「已导出反推配置」；全量导出弹窗与 tooltip 文案同步说明。

6. 测试：`export_source_test.go` 覆盖标签识别、短前缀兜底、oneoff 排除、多文件合并与来源标注、
   文件缺失回退、`.env` 归集去重、项目名安全化、同项目分组只出一份、项目条目打包；
   `go test ./internal/service/docker/` 全绿，`go vet`（门禁同款范围）与 `checkline` 行数门禁通过，
   前端 `typecheck` / `lint` / `build` 通过。

### 2026-09-17（新增容器配置导出：单容器 compose YAML + 全量 ZIP）

1. 需求：容器管理需支持把已有容器导出为 yml 文件，并支持全量导出（zip 压缩）。
2. 后端新增 Docker 管理域（`internal/service/docker` + `internal/handler/docker`），
   重新接线新前端依赖的 `/api/manager/docker/*` 接口（此前仅存在于旧 webcore 路由）：
   - `GET  /manager/docker/info` / `containers` / `container_logs` / `images` / `networks` / `volumes`
   - `POST /manager/docker/container_action`（start / stop / restart / remove）
   - `POST /manager/docker/image_remove` / `image_import`（`docker save` 归档流式导入，不留存副本）
3. 新增导出能力：
   - `GET /manager/docker/container_export?id=<容器名|ID>` → 单容器 `<容器名>-compose.yml`
     （`text/yaml`，文件名兼容中文：ASCII 回退名 + `filename*=UTF-8''`）
   - `GET /manager/docker/container_export_all?exclude_self=1` → `gopanel-containers-<时间戳>.zip`
     （每个容器一份 compose YAML + `README.md` 清单，列出文件清单、已跳过容器与需人工确认项）
4. inspect → compose 映射（`export_compose.go` 等，按职责拆分为 compose/volumes/network/resources 四个文件）：
   保留 image / container_name / hostname / user / working_dir / entrypoint / command / environment /
   ports / expose / volumes（含 ro 与 tmpfs size、mode）/ networks / network_mode（host/none/container）/
   restart / privileged / cap_add / devices / security_opt / sysctls / extra_hosts / dns /
   logging / healthcheck（纳秒 → 时长字符串）/ ulimits / stop_signal / stop_grace_period /
   deploy.resources.limits（nano_cpus → cpus、字节 → MiB/GiB）；
   运行时态（IP、创建时间、状态、端口绑定实际落点）不导出；不输出已废弃的 `version` 字段；
   自定义网络声明为 `external: true`，避免全量恢复时改建网络；绑定挂载 / `device:` 等不可完全等价项写入告警清单。
5. 依赖：引入官方新客户端 `github.com/moby/moby/client v0.6.0`（+ `moby/moby/api v1.56.0`、
   `gopkg.in/yaml.v3` 提为直接依赖），替代旧 webcore 时代的 docker 客户端放置位置。
6. 前端：Docker 管理 → 容器 标签页新增「导出」（行内，单容器 YAML）与「全量导出」
   （弹窗可勾选跳过面板自身容器，下载 ZIP）；筛选/刷新栏抽为 `ContainersToolbar.tsx`，
   新增 `exportDockerContainer` / `exportAllDockerContainers` API。
7. 测试：`export_compose_test.go` / `export_zip_test.go` 覆盖字段映射（端口、挂载、资源、健康检查、
   网络模式）、配置缺失降级、ZIP 往返读取、同名容器去重命名、README 清单内容、镜像归档后缀校验与
   `Loaded image` 解析；`go test ./internal/service/docker/` 全绿，前端 `tsc --noEmit` / `oxlint` / `vite build` 通过。

### 2026-09-17（修复 yml 部署无法登录：补齐新前端登录契约接口 + SM2 密码加密 + 安全入口）

1. 现象：external-db.yml 部署下 nginx `/api/` 转发实际是通的（curl 12396/api/auth/entry 返回 404 且带 nginx 头），
   真正断裂在 gin 新后端未注册新前端依赖的接口：`/api/auth/entry` 404 使 AuthContext fallback 到 `#/login`，
   登录请求字段（user/pass 而非 username/password）与响应契约（需返回 token）不符，且前端密码必须经
   SM2 加密传输（sm2.ts：`{p,e,t}` → base64 → sm-crypto doEncrypt C1C3C2 → hex），后端原无 sm2-key。
2. 后端新增接口（`internal/handler/auth`）：
   - `GET /api/auth/entry` 入口状态（installed/setupPath/dbConnected/dbType/dbDatabase/enabled；
     安全入口启用时**不返回** entryPath/loginPath，随机入口只能由用户在浏览器地址栏输入）
   - `GET /api/auth/captcha` 图形验证码（captchaType/captchaName/captchaIdent/captchaID/captchaURL/image）
   - `GET /api/auth/sm2-key` SM2 公钥（X||Y hex）+ 环境密钥（MD5(IP|UA)|秒级时间戳）
   - `GET /api/auth/login-bg`、`GET /api/auth/oauth_providers`、`GET /api/auth/safe-entry-guide`
   - `POST /api/login` 改造：验证码（captchaId 为空跳过）→ SM2 解密（校验 IP/UA 指纹与双时间窗）→
     账号密码 → 会话 + Bearer 令牌 → 回写 SecurityEntrance Cookie（免头校验）；
     `POST /api/logout` 吊销令牌并销毁会话。安全入口校验由中间件统一承担，Login 不再单独校验
3. 安全入口实现（用户点名参考 1Panel 源码，按用户要求调整为「中间件拦截 + 不暴露入口」）：
   - 新增 `internal/middleware/entrance.go`：入口启用后，除白名单（/api/auth/entry、/api/auth/safe-entry-guide）
     外，所有 /api 请求必须携带 `EntranceCode` 头或 `SecurityEntrance` Cookie（均 base64）与随机路径一致，
     不一致直接 401 拦截（不泄露入口）；登录、验证码、SM2 密钥等接口同样被拦
   - `/api/auth/entry` 不再返回 entryPath/loginPath —— 未登录接口暴露入口会使安全入口形同虚设；
     已登录用户可在「系统设置 → 安全入口」查看/复制/重置（走登录鉴权，正常返回 path/loginUrl）
   - 前端：client.ts 拦截器按本地记忆/当前 URL hash 解析入口段并统一携带 EntranceCode 头；
     入口启用但地址无入口段时登录页渲染拦截引导（不显示登录表单）；登录成功后记忆登录路径
   - 新增 `GET/POST /api/manager/safe_entry` 与 `POST /api/manager/safe_entry/reset` 管理接口，
     对齐前端 manager/safe_entry 页（复制地址为 hash 形态 `#/<入口>/login`）。
   入口未启用时中间件直接放行，主链路不受影响。
4. 新增 `internal/auth/sm2.go`（进程内随机密钥对 + SM2DecryptPassword，兼容 sm-crypto 无 04 前缀的 C1，
   互操作经 node + sm-crypto 真实加密验证）、`internal/auth/token.go`（进程内令牌管理，默认 24h）、
   `internal/auth/entrance.go`（头/Cookie 常量）。
5. 配套改造：`internal/middleware/auth.go` 鉴权支持 Bearer 令牌 + 会话 Cookie 双通道；
   `internal/handler/setup/setup.go` 管理员字段对齐 `admin_user/admin_pass` 并新增 `/api/progress`（安装进度轮询）；
   `internal/handler/user` 新增 `/api/user/info`；`internal/server` 装配令牌管理器与 user/safe_entry/progress 路由；
   前端 `client.ts` 拦截器统一携带 `EntranceCode` 头（入口段取自本地记忆/当前 URL hash）、
   `AuthContext.tsx` 从 URL 解析入口并记忆登录路径、登录页无入口段时渲染拦截引导。
6. 验证：`go build ./...` / `go vet` 通过；`go test ./...` 全绿（store/log 仅剩 Windows 环境预存的
   10ms 重试计时、句柄占用与只读路径用例失败）；SM2 往返、错误环境拒绝、过期拒绝、垃圾密文拒绝、令牌生命周期
   用例全过；新增 TestEntranceGuard（无头/错头 401、白名单可达、Cookie 与 Bearer 双通道放行、登录被拦）；
   前端 `tsc --noEmit` 与 `vite build` 通过。
7. 依赖：新增 `github.com/emmansun/gmsm v0.44.1`（直接依赖），`go mod tidy` 已收敛。

### 2026-09-17（修复 PostgreSQL 部署启动失败：DSN host 拼接与 DB_PATH 误绑库名）

1. 现象：容器按 env.1panel / external-db 编排部署 PostgreSQL 时启动即失败，日志反复出现
   `hostname resolving error: lookup 172.18.33.250:5432: no such host`，且连接摘要显示
   `database=/home/gopanel/config/gopanel.db`（把 SQLite 文件路径当成了库名）
2. 根因一（`internal/config/dsn.go`）：PostgreSQL DSN 用 `host=%s` 直接拼入
   `EndpointWithDefault()`（`主机:端口` 合体），pgx 的 keyword/value 格式会把
   `172.18.33.250:5432` 整个当主机名去 DNS 解析 → `no such host`
3. 根因二（`internal/config/bindings.go`）：`GOPANEL_DB_PATH` / `DB_PATH` 无条件优先绑定
   `db.database`，而编排与 env.1panel 把它无条件转发进容器（变量文件注明「仅 DB_TYPE=sqlite
   时使用」），postgres 部署的库名被 SQLite 文件路径覆盖
4. 修复：
   - postgres DSN 拆成独立的 `host=` 与 `port=` 字段（IPv6 字面量去掉方括号）
   - `db.database` 接线改为按生效类型决定候选：sqlite 保持 `DB_PATH` 优先（历史行为），
     mysql / postgres 只取 `DB_NAME` / `DB_DATABASE`，`DB_PATH` 不再参与
5. 测试：更新 `db_dsn_test.go` / `deploy_contract_test.go` 断言，新增
   `TestEnvDBPathIgnoredForNetworkDB`（postgres 忽略 DB_PATH）与 host 自带端口 / IPv6 拆分用例

### ### 2026-09-17（环境变量一致性收敛：代码-镜像-编排-模板-文档五方对齐）

1. 背景：后端 Dockerfile、后端源码、docker-compose 编排与 1Panel 模板声明的环境变量存在多处漂移——文档/编排里的 `GOPANEL_DB_NAME`、`GOPANEL_DB_PORT` 在代码里没有落点；`db.port` 未参与 DSN；连接池/建连超时/失败重试只写在文档与 `env.1panel` 里；`-X main.VERSION` 因符号不存在被静默丢弃，`./GoPanel -version` 恒输出 `dev`
2. 配置层（`internal/config`）：
   - 新增 `env.go` 环境变量名清单（唯一事实来源，避免各文件硬编码字符串）
   - `applyEnvAliases` 显式接线别名：`GOPANEL_DB_NAME` / `GOPANEL_DB_DATABASE` → `db.database`；`GOPANEL_DB_PORT` → `db.port`；`GOPANEL_PORT` → `server.port`；`GOPANEL_ENV` → `sys.env`；裸名 `DB_PATH` 兼容 1Panel 直填
   - 无配置文件（容器形态）时也执行 `Unmarshal`，此前只 `Validate` 导致数据库等连接参数被完全丢弃
   - `DB` 新增 `Port` 字段与 `Endpoint()` / `EndpointWithDefault()`：端口优先级为 `host` 自带端口 > `GOPANEL_DB_PORT` > 按类型默认端口（postgres 5432 / mysql 3306），`GOPANEL_DB_HOST=host:port` 与 `GOPANEL_DB_PORT` 两派写法的语义不再矛盾
3. 连接层（`internal/store`）：拆出 `pool.go` / `retry.go`，真正落地连接池（`GOPANEL_DB_MAX_IDLE` / `MAX_OPEN`）、建连超时（`GOPANEL_DB_CONNECT_TIMEOUT`）与失败重试（`GOPANEL_DB_RETRY` / `RETRY_INTERVAL`），重试仅针对连接类错误；`mariadb` 此前被 DSN 当作 MySQL 之外的类型处理，现已纳入
4. 构建期信息：新增 `internal/bootstrap`，把版本 / 提交 / 构建时间 / 发行包标识收口为 `ldflags -X .../internal/bootstrap.build.*`，`main.go` 启动即 `Apply()` 注入「检查更新」并打印自检日志（版本、发行包、运行模式、监听端口、数据库形态，不含凭据）；`-version` 改读该包，彻底修掉恒为 `dev` 的问题
5. 清理文档虚构的变量：删除 `GOPANEL_CORS*`（代码零引用）、`GOPANEL_ACCESS_LOG`（代码零引用）、`GOPANEL_AGENT_TOKEN` / `GOPANEL_DNS_API_URL` / `GOPANEL_DNS_API_KEY` 的文档条目，并修正 `internal/service/sysconfig/cors.go` 中已过时的 `application.InitCORS` 注释；`GOPANEL_LOG_DIR` / `GOPANEL_LOG_LEVEL` / `GOPANEL_LOG_OUTPUT` 收口为 `internal/log/env.go` 常量
6. 镜像与编排：
   - 移除「框架不读取、仅展示用」的 `GOPANEL_HTTP_PORT` / `GOPANEL_HTTPS_PORT` / `GOPANEL_ROOT` / `GOPANEL_HTTP2` / `GOPANEL_QUIC` / `GOPANEL_GRACE` 与 `GOPANEL_DB_CHARSET` / `GOPANEL_ACCESS_LOG`（Dockerfile、docker-compose 全量编排、dev 编排、1Panel 变量文件），`EXPOSE` 同步收敛为 `12395`
   - `GOPANEL_LOG_OUTPUT` 取值口径统一为 `console,file` / `console` / `file`（此前编排写 `stdout`，与代码解析不一致）；`env.1panel` 的 `LOG_DIR`、`GOPANEL_ENV` 与外部库编排对齐
   - 三个 Dockerfile 的 ldflags 符号改为 `internal/bootstrap.build.*`；dev 构建脚本同步，并新增 `BUILD_PACKAGE` 构建参数
   - 修正 caddy 家族编排里 `GOPANEL_ENV` 的过时注释（该变量现已真实生效）
7. 文档：`README.md` / `README_docker.md` / `docker-compose/README.md` 的参数表与变量表按代码实况重写（删除不存在的 CLI 参数与变量，补齐数据库端口/连接池/重试/日志目录/构建期信息变量），`config.yaml` 统一为 `config.toml`
8. 测试：新增 `internal/config/config_env_test.go`、`internal/config/db_dsn_test.go`、`internal/store/store_env_test.go`（连接池/超时/重试解析与类型不支持立即失败）、`internal/bootstrap/bootstrap_test.go`

### 2026-09-17（修复 DB_TYPE 等无前缀环境变量被静默忽略，完善启动自检日志）

1. 现象：容器设置 `DB_TYPE=postgres`（`docker-compose/env.1panel` 的写法）后仍反复报
   `连接数据库失败 error=不支持的数据库类型: ""` 并退出，日志只有类型为空这一条线索，
   既看不出变量是否传进容器，也看不出实际生效的连接参数
2. 根因：`internal/config` 用 viper 的 `AutomaticEnv` 只映射带 `GOPANEL_` 前缀的变量
   （`GOPANEL_DB_TYPE` → `db.type`），而编排/1Panel 变量文件用的是不带前缀的 `DB_TYPE`、
   `DB_HOST`、`DB_NAME`；此前只有 `DB_PATH` 被显式接线，其余 `DB_*` 全部被静默忽略 →
   `db.type` 为空。同时 `AutomaticEnv` 在「键从未出现在配置里」时不参与 `Unmarshal`，
   导致无配置文件（容器形态）时 `GOPANEL_DB_TYPE`、`GOPANEL_PORT` 同样不生效（#112 起存在）
3. `internal/config` 修复与增强：
   - 新增 `envBindings` 接线表，显式打通 `GOPANEL_*` 与无前缀 `DB_*`
     （`DB_TYPE`/`DB_HOST`/`DB_PORT`/`DB_USER`/`DB_PASSWORD`/`DB_NAME`/`DB_DATABASE`/
     `DB_PATH`/`DB_FILE`/`DB_PREFIX`/`DB_DEBUG`/`DB_CHARSET`，另含 `GOPANEL_PORT`、
     `GOPANEL_ENV`、`GOPANEL_LOG_*`），替代不可靠的 `AutomaticEnv`；
     同一配置键多候选变量取首个非空值，`GOPANEL_` 组在前 → 实现「带前缀优先」
   - `db.type` 留空改为回退 `mysql`（保持历史 DSN default 分支行为），不再出现
     `不支持的数据库类型: ""` 这种无法定位的报错；取值非法时错误信息列出可选值
     与对应环境变量名（`DB_TYPE` / `GOPANEL_DB_TYPE`）
   - 类型归一化收敛到 `NormalizeDBType`（`mariadb`→mysql、`postgresql`/`pgsql`→postgres、
     `sqlite3`→sqlite），`config` 与 `store` 不再各写一套类型判断
   - `DB` 新增 `port` / `file` / `options.charset`；`host` 未带端口时按 `db.port` 补全，
     仍未设置则用类型默认端口（MySQL 3306 / PostgreSQL 5432），更正此前把
     `127.0.0.1:5432` 误判为「host 无端口」而拼成 `127.0.0.1:5432:5432` 的隐患
   - 无配置文件分支也走 `Unmarshal`，修正 `GOPANEL_PORT` 等变量不生效的问题
   - 新增 `RedactDSN` / `MaskSecret` / `DB.Summary` / `Config.Summary` / `EnvSnapshot`：
     日志所需的一切连接与变量信息均脱敏（密码只留 `****(len=N)`）
4. `internal/store`：
   - `Open` 支持连接重试：`GOPANEL_DB_RETRY` / `DB_RETRY`（默认 5）与
     `GOPANEL_DB_RETRY_INTERVAL` / `DB_RETRY_INTERVAL`（默认 3s），
     数据库容器晚于后端就绪时不再「首次失败即退出 → 重启循环」；重试期间打 warn，
     最终失败以 error 级输出「重试次数 + 脱敏连接摘要 + 底层错误」
   - 驱动选择复用 `config.NormalizeDBType`，类型不支持立即报错、不进入重试
5. 入口 `cmd/gopanel/main.go`：
   - 日志初始化提前到配置加载之前：配置读取失败也能输出完整原因与自检信息
   - 新增「服务启动自检」：版本、配置文件路径与是否存在（`config_hint` 给下一步建议）、
     监听端口、**脱敏的数据库连接摘要**、运行模式
   - 新增「启动环境变量自检」：列出全部启动相关变量，未设置的显示 `(unset)`，
     密码只显示长度；配置或连接失败时额外打印一次，一眼分辨「没传进容器」与
     「传了但键名/优先级不对」
   - 日志统一走 `logger`（zap，JSON），不再与标准库 `slog` 文本 handler 混用；
     参数解析阶段（日志未就绪）的未知参数提示改走 stderr
6. 前端（`frontend/management`）：
   - 新增 `probeBackend()`：入口状态查询失败时探测 `/healthz`，区分「接口报错」与
     「后端进程未启动」；后端未启动时反代会用 `index.html` 兜底返回 200，
     页面只会一直转圈/空白，现在会在登录页给出可执行的排查指引
   - `AuthContext` 新增 `backendHint`，登录页据此展示告警；index.html 增加首屏兜底
     占位（JS 未加载/后端未就绪时不再白屏），前端挂载时移除该占位
   - `frontend/embed/dist/index.html` 占位页补同样的排查指引（此前是完全空白 HTML）
7. 文档：`README.md` / `README_docker.md` / `docker-compose/env.1panel` /
   `docker-compose.external-db.yml` / `config/config.toml.sample` 同步
   「带前缀与不带前缀均生效，带前缀优先」、类型回退与非法取值提示、
   连接重试参数、两条启动自检日志及其排障用法
8. 测试：`internal/config/config_test.go` 新增无前缀 `DB_*` 生效、`GOPANEL_` 优先、
   空类型回退、非法类型错误可定位、类型归一化、脱敏、环境变量快照、配置摘要共 8 项；
   `internal/store/store_test.go` 新增类型拒绝、SQLite 建连、失败信息脱敏与重试间隔、
   重试参数取值共 4 项；`cmd/gopanel/main_test.go` 覆盖参数解析、配置路径解析、
   真值字面量与自检脱敏
9. 验证：`go build ./...`、`go vet`、相关包 `go test` 全绿（`internal/service/sshmanager`
   的 `TestSSHDConfigParseAndGet` 缺少 `testdata` 文件属既有失败，与本次改动无关）；
   前端 `tsc --noEmit`、`oxlint --max-warnings 0`、`prettier --check`、`vite build` 通过

### 2026-09-17（后端启动参数改为环境变量优先，容器不再依赖命令行传参）

1. 现象：容器日志反复出现 `flag provided but not defined: -c` + Usage，后端进程随即退出，重启循环
2. 根因：入口 `cmd/gopanel/main.go` 只用 `flag` 注册了 `-config` 与 `-version`，而镜像 `CMD` 与多份编排传的是 webcore 风格的 `-c`（甚至 `-p`）。`flag` 解析未知参数会直接打印 Usage 并终止，容器拿不到配置文件路径即启动失败
3. 修复（环境变量优先）：
   - `main.go` 重写参数解析并拆出 `run()`（返回退出码，defer 正常生效，便于测试）
   - 环境变量优先于命令行：`GOPANEL_CONFIG` / `GOPANEL_CONFIG_FILE` 优先于 `-config`/`-c`；兼容旧名 `GOPANEL_CONF_DIR`（按目录拼 `config.toml`）；`GOPANEL_VERSION=1/true/yes/on` 等价 `-version`
   - 命令行只识别 `-c=` / `-config=` / `-version`（值必须用 `=`）：旧编排里的裸 `-c config/config.yaml`、webcore 遗留 `-p` / `-host` 等参数被忽略并打 warn 日志，不再因未知 flag 直接退出
   - 传目录（`-c config`）时自动补默认文件名，避免把目录当文件读
4. `internal/config`：补齐 `GOPANEL_CONFIG` / `GOPANEL_CONF_DIR` 等常量；`GOPANEL_DB_PATH` / `DB_PATH` 显式映射到 `db.database`（过去只写在文档与编排里，代码未接线）；无配置文件时也执行 `Validate` 以保证默认端口生效
5. 容器与编排：
   - `Dockerfile.backend` / `Dockerfile` / `Dockerfile.allinone` / `docker/prebuilt/Dockerfile.backend` / `docker-compose/dev/Dockerfile.backend.dev` 去掉 `CMD ["-c", ...]`，改由 `ENV GOPANEL_CONFIG=config/config.toml` 提供；allinone 的 supervisord 同样不再传 `-c`
   - 移除 `docker-compose` 各编排中的 `command` 传参（dev 三套、sqlite/mysql 示例），`env.1panel` 新增 `GOPANEL_CONFIG`
6. 文档：`README.md` / `README_docker.md` / `docker-compose/README.md` / `config/*.sample` 统一为「环境变量 > 命令行参数 > 配置文件 > 内置默认值」，参数表新增 `-config` 行并说明 `-c` 为短别名
7. 测试：新增 `cmd/gopanel/main_test.go`（参数解析、环境变量优先、目录补全、真值解析）与 `internal/config/config_test.go`（文件缺失走环境变量、环境变量覆盖文件、默认值回落）

### 2026-09-16（彻底移除旧前端模板实现，只保留 React + Go 前后端分离）

1. 背景：上一轮已把登录 / 登出 / 仪表盘 / 安装向导改为 JSON，但 `cloud`、`manager`、`task`、`user`、`tool` 等模块仍有约 70 处 `ctx.Render(name, data)` 走模板渲染。这些页面的 React 版本早已覆盖且 JSON 输出正常，模板渲染对前端零影响，属于**浏览器直访才触发的死代码**，且阻碍删除 `template/`（144 文件）与 `public/assets/backend`（1910 个 jQuery 资源）
2. 新增视图适配层 `backend/pkg/view`，把历史 handler 的模板语义原样映射为 JSON，**不改变任何业务返回的数据内容**：
   - `View(ctx, name, data)` ← 原 `ctx.Render(name, data)`：`data` = `ctx.Stored()`（原模板全部变量）+ `form`（`StructToForm` 写入的待编辑实体，字段名与输入框 `name` 一致）；错误对象转为 `{code:500,message}`，非空字符串作为 `message`
   - `Reload(ctx, url)`：写操作成功后的「回到列表页」语义（原 302）
   - `SetupFormatRenderers(e)`：JSON 请求（`Accept: application/json`）下覆盖 echo 的格式化渲染器，使 `ctx.Redirect` 输出 `{code,message,data:{redirect}}` 而非裸 302；浏览器请求仍保持真实 302
3. 全量替换：`application/handler/**` 共 33 个文件的 70 处 `ctx.Render` 改为 `view.View`；删除已无意义的「JSON 响应中间件」（`application/handler/json_response.go` 内的 `jsonRenderer` / `jsonContext` / `JSONResponseMiddleware` 与配套单测），仅保留 `handler.JSONResponse` 作为 swagger 注解类型引用
4. 浏览器直访兜底：注册全局 `HTTPErrorHandler`，404 且请求格式非 JSON 时返回 SPA 入口 `index.html`，由 React 路由接管（前后端分离后前端路由为 hash 模式，与后端历史路径一一对应）；XHR 请求仍得到标准 JSON 信封，不会拿到 HTML。`favicon.ico` 一并改由前端产物提供（webcore 默认路径指向已删除的 `public/assets/backend/images`）
5. 删除死资源与构建引用：
   - 删除 `template/`（144 个模板文件）与 `public/assets/`（34MB / 1910 个 jQuery 资源），`public/` 仅保留 `upload/`（上传目录）与其 `embed.go`
   - 清理捆绑引用：`Dockerfile.backend` / `Dockerfile.allinone` / `docker-compose/dev/Dockerfile.backend.dev` 去掉 `COPY public/ template/`；`.cnb.yml` 后端镜像 `ifModify` 去掉 `public/**`、`template/**`；`.gitignore` 去掉 `public/assets/backend/combined`；`go:generate go-bindata` 参数去掉仓库根 `public/assets/...` 与 `template/...`；删除仅服务于旧模板/旧资源的 `sass_compile.sh`、`tool/minify/cleanCSS.sh`
   - 水印默认值 `/public/assets/backend/images/gopanel-gear.png` → `/gopanel-gear.png`（图片迁至 `frontend/management/public/`，同时新增 `favicon.ico` / `logo.png` / `nopreview.jpg`）
6. 前端适配（`frontend/management`）：
   - 新增 `src/utils/view.ts`：`ViewData` / `pickForm` / `isReload` / `reloadURL`，统一解析后端「视图」信封的三种形态
   - 表单页改为读取 `res.form`（原先直接读响应根对象的 PascalCase 字段，模板移除后字段不再出现在根上）：告警通知账号编辑、OAuth 应用编辑、用户编辑、角色编辑、任务分组编辑；任务编辑 / 云备份编辑 / 云存储编辑沿用既有 `res.form`
   - 个人中心：`ProfileForm` / `PasswordForm` 补齐保存成功提示，并按后端 `needCheckU2F` 决定是否展示两步验证码输入框（新增 `getNeedCheckU2F()`）
7. 测试：新增 `backend/pkg/view/view_test.go`（列表视图透出 `ctx.Stored()` 全量变量、表单视图映射 `form`、错误视图转非 200 + `message`、`Reload` 语义、JSON 下 `Redirect` 输出 `redirect`）与 `application/handler/frontend_fallback_test.go`（浏览器导航返回 SPA 入口、XHR 不返回 HTML）
8. 验证：`go build ./...`、`go vet ./...`、`go test ./...` 全绿；前端 `tsc --noEmit`、`oxlint --max-warnings 0`、`vite build` 均通过

### 2026-09-16（修复登录恒报 Missing captchaId：登录校验的验证码字段名与前端不一致）

1. 现象：登录 `POST /api/login` 恒返回 400 `Missing captchaId`（`code.CaptchaIdMissing`），但验证码图片渲染正常、用户输入的验证码也正确，`/api/auth/captcha` 返回 200 且带完整验证码数据
2. 根因：登录校验调用 `captchabiz.VerifyCaptcha(ctx, \`backend\`, \`code\`)` 时漏传第 4 个参数 `captchaIdent`，webcore 于是回退到「直接读取表单里的 `captchaId` 字段」这条旧路径；而前端登录页是按 `/auth/captcha` 下发的 `data.captchaIdent`（`captchaId`）约定回传验证码ID的。两边对「字段从哪来」的假设不一致，服务端读不到值即判为空，校验在进入验证码比对之前就以 `Missing captchaId` 直接拒绝
3. 修复：`application/handler/index/index.go` 的登录入口改用 `verifyLoginCaptcha`（内部经 `verifyCaptchaWithIdent` 调用 `captchabiz.VerifyCaptcha`）并显式传入 `loginCaptchaIdent`；该常量与 `/auth/captcha` 下发的 `captchaIdent` 同源——`application/handler/index/auth_api.go` 的 `CaptchaInfo` 现在显式把 `data.captchaIdent` 对齐到该常量，避免上游默认值与登录校验两侧再次写岔
4. 前端：`frontend/management/src/api/auth.ts` 的 `LoginParams` 改为索引签名，验证码ID 的键名由调用方按 `captchaIdent` 动态传入（不再写死 `captchaId`）；`AuthContext` 新增 `setCaptchaIdent` 并据此拼装登录请求体；`views/Login/index.tsx` 每次刷新验证码时把 `info.captchaIdent` 同步给上下文。后端换字段名时前端无需改代码
5. 测试：`application/handler/index/auth_api_test.go` 新增 `TestLoginCaptchaIdentMatchesFrontend`（字段名一致才能读到验证码ID，写错即读不到）与 `TestVerifyLoginCaptchaUsesCaptchaIdent`（`/auth/captcha` 下发的 `captchaIdent` 必须与登录校验使用的字段名一致）；把调用点改成漏传 `captchaIdent` 会直接编译失败（签名强制），把 `/auth/captcha` 的字段名改岔则测试如期报错
6. 验证：`go build ./...`、`go vet ./...`、`go test ./application/handler/...` 全绿，`gofmt` 无输出；前端 `prettier --check`、`oxlint --max-warnings 0`、`tsc --noEmit`、`vite build` 全部通过

### 2026-09-15（消除"新增/编辑"双路由冗余，修复 SPA 新增与详情接口 404）

1. 背景：前端 React SPA 的新增与编辑共用一个页面与一个接口（不传 `id` 即新增），而后端仍保留 `*_add` 与 `*_edit` 两套路由，且 `*_edit` 只认"已存在的 id"。结果是后端有一批 `*_add` 路由前端从不调用（冗余），同时前端调用的 `*_edit` 在"新增"场景下必然失败——两边都坏了
2. 统一约定：`*_edit` 成为唯一入口，`id` 缺省或为 `0` 时委托给对应的 `*_add`，两条路径行为完全一致；`*_add` 保留为历史兼容路由，不再作为前端入口。涉及资源：任务、任务分组、用户、角色、元数据（KV 早已支持）、OAuth 应用、告警对象、告警专题、云存储、云备份
3. 补齐前端调用但后端从未注册的接口（此前直接 404）：
   - `GET /task/view` — 任务详情页，新增 `View` handler，返回任务与运行状态（`Running` / `NextTime`，取自 cron 运行时条目，与列表口径一致）
   - `GET /manager/verification_detail` — 验证码"查看发送内容"，新增 `VerificationDetail` handler 与 `repository.Verification.Detail`（同一验证码多次投递时取最近一条正文）
   - `GET /manager/oauth_app/edit` — OAuth 应用编辑，原先只注册了 `/edit/:id` 路径参数形式，前端以 `?id=xx` 调用必然 404；现同时提供查询参数与路径参数两种形式，`oAuthEdit` 也相应兼容两种取参
4. 顺带修复：验证码列表与详情 SQL 中 `b.to` 是 SQL 保留字（TO）未加反引号转义，SQLite 下报 `near "to": syntax error`，导致列表接口整体失败。抽出 `sendingLogSelect` 常量统一转义，列表与详情共用
5. 路由注册改为可测试：`application/handler/task/init.go` 抽出 `registerTaskRoutes`，`application/handler/manager/init.go` 补齐 `/oauth_app/edit` 查询参数形式
6. 测试：`application/handler/task/route_test.go` 新增 `TestTaskRoutesCoverFrontendSPA`（断言前端调用的全部任务域路径都已注册，并保留历史 `*_add`），`application/handler/manager/route_test.go`（新增/编辑 handler 均存在）、`backend/repository/verification_test.go`（详情取最近正文、不串号、不存在 id 返回空行不报错）；回归测试已验证能真正抓回缺陷（临时移除 `/task/view` 后测试如期失败）
7. 验证：`go build ./...`、`go vet ./...`、`go test ./...` 全绿，`gofmt` 无输出；前端 `tsc --noEmit` 通过


### 2026-09-15（堡垒机支持导出主机清单，可与批量导入互为往返）

1. 需求：上一版补上了「上传本地配置批量导入主机」，但主机清单只能进不能出，迁移到其他面板 / 备份 / 直接交给 `ssh` 命令使用都缺手段。新增「导出清单」能力：按列表当前筛选条件把受管主机导出为 SSH 配置或逐行清单
2. 新增接口 `GET /manager/bastion/host_export`（`backend/handler/bastion_export.go`）：查询参数 `format`（`ssh_config` / `inventory`）、`keyword` / `group` / `status`（与主机列表筛选口径一致）、`include_password` / `include_private_key` / `include_passphrase`（是否导出凭据）、`security_code`（安全码）；返回 JSON 信封中的文件内容与建议文件名，带 `download=Y` 且不含私钥时直接以附件（`Content-Disposition: attachment`）下发文本
3. 导出格式（`backend/service/bastion/export.go`、`export_entry.go`）：
   - `ssh_config`：每台主机一个 `Host` 块，写 `HostName` / `Port` / `User`；分组与备注以注释保留；文件头标注来源与格式，可直接放进 `~/.ssh/config` 或经 `Include` 引入
   - `inventory`：逐行 `地址[:端口] 用户 名称 分组 备注`，与导入解析口径完全一致，导出结果可被再次导入（IPv6 地址自动加 `[]`，端口为 22 时省略）
   - 选中哪些主机就导出哪些：查询直接复用 `repository.SshHost.List`（`Size: -1` 不分页），筛选条件与列表页一致
4. 凭据导出（默认关闭）：默认导出内容**不含任何凭据**，并给出「需逐台补充凭据」告警；显式勾选后才以明文写入——密码写入 `ssh_config` 注释（ssh 客户端无密码字段，供 `sshpass` 或人工转换使用），口令同样以注释提示，私钥则**单独成文件**（`keys/id_<主机名>`）并在配置块内写好 `IdentityFile` 路径，因此勾选私钥时以 **zip 包**（清单 + `keys/` 目录）下发，避免把私钥塞进配置文件注释里
5. 安全约束：勾选导出凭据且已开启安全码防护时，必须先通过安全码校验（`security_code` 参数校验通过则顺带标记本次会话已过门禁，否则复用会话门禁结果），未通过返回 403；接口响应不回传凭据给列表等其他接口，私钥文件名做字符清洗并自动加序号防止同名互相覆盖；解密失败不阻断整份导出，只跳过该条凭据并附逐条告警
6. 前端（`frontend/management/src/views/manager/bastion/ExportModal.tsx`）：堡垒机页工具栏新增「导出清单」按钮，弹窗内选择格式、按需勾选凭据（含安全码输入）与下载说明；`api/bastion.ts` 新增 `exportBastionHosts`，`encoding=base64` 时前端解码为 zip 落盘，纯文本则直接下载；导出沿用列表的筛选条件
7. 测试：`backend/service/bastion/export_test.go`（默认不含凭据 + 告警、逐行清单往返解析、勾选导出密码、私钥单独成文件与路径稳定、分组/关键字筛选、空结果、非法格式、IPv6 加括号）、`backend/handler/bastion_export_test.go`（接口信封与格式校验、附件下载头、安全码门禁三态、私钥 zip + base64 载荷）
8. 文档同步：`README.md`（服务器运维 → 堡垒机「批量导出」）与 `docs/README.md`（一之七 堡垒机 → `导出清单`）

### 2026-09-15（堡垒机支持上传本地 SSH 配置批量导入主机清单）

1. 需求：SSH 主机管理（堡垒机）此前只能逐台手工录入，接入一批服务器时效率低。新增「导入清单」能力：上传本地 SSH 配置或自建清单，一次性完成主机清单导入
2. 新增接口 `POST /manager/bastion/host_import`（`backend/handler/bastion_import.go`）：`multipart/form-data`，支持上传文件（字段 `file`）或直接粘贴内容（字段 `content`）；文件扩展名白名单 `.conf/.config/.cfg/.txt/.csv/.list/.hosts`，单文件上限 1MB；返回逐条处理结果（新增 / 更新 / 跳过 / 失败与原因）
3. 支持的清单格式（`backend/service/bastion/import_parse.go`、`import_parse_inventory.go`）：
   - `ssh_config`：解析 `~/.ssh/config` 的 `Host` 块，识别 `HostName`/`Port`/`User`；通配符与 `!` 排除规则（`Host *`、`Host jump-*`）不构成具体主机，直接忽略；一个 Host 行可声明多台别名，各自成条；未声明 `HostName` 时以别名充当地址（SSH 客户端本身支持别名解析）；`ProxyJump`/`IdentityFile` 不支持，写入备注提示人工确认
   - `inventory`：逐行主机清单，字段以空白或逗号分隔，顺序为 `地址[:端口] [用户] [名称] [分组] [备注]`，`#` 之后为注释；缺省端口 22、缺省用户 root、缺省名称取地址
   - `auto`：默认按内容自动识别（含 `HostName`/`Host ` 等关键字判为 ssh_config）
4. 导入选项（`backend/service/bastion/import_types.go`、`import_apply.go`）：统一登录用户、统一凭据（密码 / 私钥 + 口令）、分组策略（沿用清单 / 统一归入指定分组 / 不设置分组）、统一备注；选项先按原始值校验再规范化，避免非法格式被默认值静默覆盖
5. 合并策略：库中同名主机默认**跳过**（不修改既有数据）；勾选「覆盖更新」后，仅当地址 / 端口 / 用户 / 认证方式存在差异时才更新，避免无意义写库；同一份清单内的重名主机只导入第一条。凭据仍沿用 `buildModel` 的 AES-GCM 加密落库，接口不回传任何凭据明文
6. 清单通常不含凭据：新增 `HostInput.AllowEmptyCredential`，导入时允许在无密码 / 私钥的情况下落库（仅登记地址与用户），接口返回告警提示需后续补录；正常「添加主机」仍强制要求凭据，校验口径不受影响
7. 前端（`frontend/management/src/views/manager/bastion/ImportModal.tsx`）：堡垒机页工具栏新增「导入清单」入口，弹窗内拖拽 / 选择文件、指定解析格式与统一凭据、分组策略与覆盖开关，导入后以表格逐条展示处理结果；`api/bastion.ts` 新增 `importBastionHosts`（FormData 上传，超时放宽至 120s）
8. 测试：`backend/service/bastion/import_parse_test.go`（格式识别、ssh_config 解析与通配符跳过、别名回退、清单解析、`host:port` 拆分含 IPv6、选项应用）、`import_service_test.go`（导入落库、同名跳过 / 覆盖更新、清单内去重、无凭据导入、空内容报错）、`backend/handler/bastion_import_test.go`（接口信封、非法参数 400、粘贴内容导入、扩展名白名单）
9. 文档同步：`README.md`（服务器运维 → 堡垒机批量导入说明）与 `docs/README.md`（一之七 堡垒机 → `导入清单`）

### 2026-09-14（验证码接口统一小写响应信封，修复登录页验证码无法渲染）

1. 现象：登录页拿到的 `/auth/captcha` 响应是 `{"Code":1,"State":"Success","Info":null,"Data":{...}}`，前端按 `{code, message, data}` 约定解包不到任何字段，验证码图片渲染不出来。根因是该接口用 `ctx.Data().SetData(...)` 输出，走的是 webcore 的 `echo.RawData` **大写信封** `{Code, State, Info, Data}`（唯一使用该信封的一批接口）
2. 修复：`application/handler/index/auth_api.go` 的 `CaptchaInfo` 改用 `backend/pkg/response` 的 `response.OK` / `response.Error`，输出与其余业务接口一致的小写信封 `{code, message, data}`；验证码参数异常（`GetCode() != Success`）时返回 500 并把 `Info` 作为 message，不再静默返回空 Data。同一批接口一并统一：`SM2Key`（`/auth/sm2-key`）、`LoginBackground`（`/auth/login-bg`）
3. 前端 `frontend/management/src/api/auth.ts`：`/auth/captcha` 关闭 GET 时间戳参数（`joinTime: false`），避免带 `_t` 的缓存键与图片刷新时间戳互相干扰；`CaptchaInfo` 注释补全三个易混字段的用途（`captchaID` 提交回传、`captchaIdent` 为回传字段名、`captchaURL` 为图片地址）
4. 前端 `frontend/management/src/views/Login/index.tsx`：验证码图片地址改为优先使用后端下发的 `captchaURL`（服务端即知图片真实路径，前端不再自行拼接 `/api/captcha/<id>.png`，仅在缺失时回退拼接）；新增接口失败 / `captchaID` 缺失 / `onError` 图片加载失败三种场景的兜底——渲染「加载验证码」重试按钮并提示，不再出现空白或路径错误的图片
5. 前端 `frontend/management/src/views/captcha/Default.tsx`：验证码展示页原先请求的 `/api/captcha/default`（依赖隐藏表单名，无 captchaID）与登录页口径不一致，改为与登录页相同——先调 `/auth/captcha` 生成 captchaID 并写 cookie，再按 `captchaURL` 渲染刷新
6. 说明：SSR 模板与 jQuery 体系（`template/backend/captcha/**`、`public/assets/backend/js/behaviour/general.js` 的 `App.captchaUpdate`）读取的是服务端渲染的 `$.Data` / 大写信封，本次不改动，仍按原样工作
7. 新增 `application/handler/index/auth_api_test.go`：断言 `/auth/captcha`、`/auth/sm2-key` 返回小写信封（`code=200`、`message` 非空、业务字段平铺在 `data` 内）且响应体不含 `"State"` / `"Info"` 等旧字段
8. 接口文档同步：`docs/swagger.json` / `docs/swagger.yaml` / `docs/docs.go` 中 `/auth/captcha` 的响应说明补全 data 字段语义

### 2026-09-14（安装向导账号规则简化：用户名宽松、密码严格）

1. 安装向导的管理员用户名放宽为「纯字母 / 纯数字 / 字母数字混排 + `_ - . @`」：新增 `application/handler/setup/credential.go` 的 `ValidateSetupUsername`（非空、无空格、≤ 32 字符、字符白名单），不再复用 webcore 的 `com.IsUsername`（其正则 `^[\w\p{Han}]+$` 只允许字母/数字/下划线/汉字，会拒掉 `admin.name`、`admin-01` 这类常见写法；该校验仍保留在用户注册/用户管理等其它入口）
2. 组合强度要求收敛到密码：新增 `ValidateSetupPassword`（长度 8~64，且至少包含「字母 / 数字 / 符号」中的两类），纯字母或纯数字密码被拒；`createFounder` 原先「用户名走 `com.IsUsername`、密码只校验长度」的不对称校验被替换为上述两条规则，校验统一上提到 `runAdminInstall`，`POST /setup/admin`（分步）与 `POST /setup`（旧组合接口）共用同一口径
3. `model.SetupAdminRequest` / `model.SetupLegacyRequest` 的绑定规则由 `validate:"username,username"` 改为 `validate:"required,max=32"`，避免绑定层用 webcore 的严格规则提前拦截、与 handler 层规则冲突（密码仍为 `required,min=8,max=64`）
4. 前端新增 `frontend/management/src/utils/credential.ts`（`validateUsername` / `validatePassword` / `passwordCategories`，与后端规则一一对应），安装向导「设置管理员」步骤改为自定义 validator 校验并输出规则提示（用户名「支持纯字母、数字及其混排，可使用 _ - . @」、密码「至少 8 位，且需包含字母、数字、符号中的至少两类」），同时补 `autoComplete` 属性
5. SSR 模板 `template/backend/setup.html` 同步补齐两处规则提示文案（原表单只有 `required`，无字符限制，与新的前后端规则保持一致）
6. 补充单元测试 `application/handler/setup/credential_test.go`：用户名放行 `admin` / `123456` / `admin.name` / `admin-01` / `admin@local`，拒绝空值、空格、斜杠、shell 元字符、引号、超长；密码放行 `admin123` / `admin@123`，拒绝纯字母/纯数字/纯符号与不足 8 位；并校验错误 zone 分别为 `username` / `password`（前端据此定位输入框）
7. swagger 注释同步：`POST /setup/admin` 的 `admin_user` / `admin_pass` 参数说明补充长度与组合要求

### 2026-09-13（项目邮箱统一 + 账号邮箱字段移除）

1. 项目联系邮箱统一为 `liumou.site@qq.com`，版权头与作者标注署名统一改为 `坐公交也用券`（原 `Wenhui Shen` / `Hank Shen`，共 78 处：Go 源文件版权头、`LICENSE`、`public/assets/backend/js/behaviour/page/datetime.js`，年份区间保留）；文档/配置/测试中的示例邮箱同步替换（README CLI 示例、Caddyfile 注释、Caddyfile 测试夹具、SMTP 发件人与表单占位、证书表单 ACME 邮箱占位、开发者文档示例数据）。此项覆盖上一条目第 6 点「原作者 Copyright 行原样保留」的约定
2. 账号体系彻底移除邮箱字段，安装向导不再收集管理员邮箱：删除 `model.SetupAdminRequest.AdminEmail`（含 `required,email` 校验）、`POST /setup/admin` 的 `admin_email` 参数与前端表单字段；创建创始人不再调用 webcore 的 `User.Register`（其强制要求非空邮箱），改为仓库内 `createFounder` 参照其实现直接落库（仅去掉 email 取值与校验）
3. 旧接口 `POST /setup` 不再复用 webcore 的 `request.Setup`（其 `AdminEmail` 必填，SSR 表单已无该字段，提交会被校验拦截），改用仓库内 `model.SetupLegacyRequest`（无邮箱字段）；数据库取值规范化抽为 `normalizeDBRequest` 供 `POST /setup`、`POST /setup/db` 与旧接口共用
4. 个人资料 `/user/edit`、用户管理 `/manager/user_add`、`/manager/user_edit` 与 `/user/info` 响应同步移除邮箱字段及校验；新增用户不再调用 webcore 的 `User.Add`（同样强制邮箱），改为仓库内 `addUserWithoutEmail` 落库；SSR 模板（`user/edit.html`、`manager/user_edit.html`、`setup.html`）删除邮箱表单项
5. 前端同步清理：`SetupAdminParams`、`UserProfile`、`ProfilePayload`、`UserInfo`、`ManagerUser` 移除 email 字段，安装向导/个人资料/用户编辑表单删除邮箱项，用户列表删除 E-mail 列
6. CLI 静默安装不再要求 `--adminEmail`：webcore 的 `init` 子命令校验强制非空邮箱，`main.go` 默认填入项目联系邮箱兜底（显式传 `--adminEmail` 可覆盖；该值仅随账号落库，程序内不展示、不使用），README 安装示例同步移除该参数
7. 保留项：第三方库（`public/assets/backend/js` 下 CodeMirror、select2、markdown-it 等）版权头与其示例中的邮箱属上游归属，不予改动；CHANGELOG 历史条目按记录保留原文

### 2026-09-13（启动参数生效修复 + 去 nging 残留）

1. 修复监听端口不生效：`-port` / `GOPANEL_PORT` / `server.port` 此前只被自研参数层解析（仅用于启动自检日志），从未传给 webcore，导致容器只设 `GOPANEL_PORT` 时实际监听框架默认端口 **9999**（健康检查与前端反代全部失败；dev 编排因显式传 `-p 12395` 才正常）。新增 `application/listen_port.go`，在 `webcore.Start` 之前把最终端口以 `-p` 形式注入 `os.Args`（命令行已显式指定 `-p` / `--port` / `-port` / `-p12395` 时跳过）；启动自检日志新增 `listen_port_source`（cli/env/config/default）
2. 修复日志输出目标不生效：`logger.Init()` 只读取环境变量，导致命令行 `-log-output` 与 `config.yaml` 的 `server.log-output` 无效；新增 `logger.SetOutput()`（重建 zap core，复用已打开的日志文件写入器）并在启动自检前按最终配置生效
3. 排查并文档化全部启动参数的生效状态：`-c`、`-port`、`-log-level`、`-log-output`、`-cors*`、`-llm`/`-lld`、`-se`/`-sr`、`-ul`、`-rp`/`-ru` 与服务管理参数均已接线；`-host` / `-http-port` / `-https-port` / `-root` / `-http2` / `-quic` / `-grace` 仅参与启动自检日志、不影响运行行为（webcore 不支持独立站点端口、站点根目录、HTTP/2 开关与 QUIC，优雅退出超时固定 5s），README 新增「参数生效状态」与「容器内不存在内置默认站点」说明
4. 清除运行时显示的上游旧名：`main.go` 覆盖 webcore 的 `SoftwareName` / `SoftwareTitle` / `OfficialHomepage` / `Short` / `Welcome`（默认均为 `Nging`），启动 LOGO、欢迎语、后台页面标题与导航品牌、通知/邮件署名、备份文件名前缀统一为 GoPanel
5. 修正安装向导中的上游残留：SQLite 默认文件名 `nging.db` → `gopanel.db`、SMTP 发信人示例 `nging@admpub.com` → `noreply@example.com`、终端页 meta 作者 `nging@coscms.com` → `gopanel`；默认库名不再取 `license.ProductName()`（框架内固定为 `nging`，且该值同时参与授权/版本检查 URL 拼接）改为项目常量 `gopanel`
6. 版权头描述行统一：73 个 Go 源文件与 `LICENSE` 中的 `Nging is a toolbox for webmasters` 改为 `GoPanel is a web hosting control panel (a fork of Nging)`，**原作者 Copyright 行原样保留**（AGPL 归属与许可条款不变）
7. 删除已完成使命的历史脚本 `scripts/update_module_path.py`（原用于把 `github.com/admpub/nging/v5` 批量替换为本项目模块路径，仓库中已无该引用）
8. 补充保留项（与程序名无关，属框架或第三方约定，勿改）：webcore 表名 `nging_*`、OAuth2 标识 `nging`、会话名 `NGINGSID`、框架事件名 `nging.*`、webcore 类型名 `NgingCloudBackup` / `NgingCloudStorage` / `NgingFile` / `NgingUserRole`、依赖包 `github.com/nging-plugins/*`、升级 SQL 文件名 `preupgrade.3_0.nging.sql`、i18n 文案键 `applyNgingRule`、`license.productName`（影响授权与版本检查 URL）
9. 兑现数据库环境变量承诺：`GOPANEL_DB_*`（TYPE / HOST / PORT / USER / PASSWORD / NAME / PATH / CHARSET / PREFIX / DEBUG，以及连接池与重试 MAX_IDLE / MAX_OPEN / CONNECT_TIMEOUT / RETRY / RETRY_INTERVAL）此前只存在于文档与编排、后端从未实现，导致容器设置了环境变量仍连接 `config.yaml` 中的地址（如默认 127.0.0.1:3306）。现已在配置解析完成后按「环境变量 > config.yaml」覆盖 db 段（兼容不带前缀的 `DB_*`，便于 1Panel 等平台直填；`GOPANEL_DB_PORT` 在 host 未带端口时追加）；连接池与建连超时、失败重试真正落地（MySQL DSN `timeout` / Postgres `connect_timeout`）；数据库连接失败时启动日志输出脱敏后的实际连接配置（密码以 `******` 占位）、被覆盖字段清单与排查提示
10. 安装提交拆分解耦：`POST /setup` 一次提交数据库与管理员全部字段的原设计，导致「数据库已通过环境变量连接」的场景必须靠隐藏字段回填等 hack 适配。现拆分为两个独立接口——`POST /setup/db`（提交数据库配置并连接，已连接时可跳过）与 `POST /setup/admin`（设置管理员并执行安装，前置校验数据库须已连接），请求结构拆分为 `model.SetupDBRequest` / `model.SetupAdminRequest`；原 `POST /setup` 保留为组合入口（SSR 表单与旧 API 兼容），内部复用同一套 `applyDBConfig` / `runAdminInstall` 逻辑。前端安装向导改为四步分步提交（环境检测 → 数据库[已连接时显示连接概要并跳过表单] → 设置管理员[含进度轮询] → 完成），并补充后端必填的「管理员邮箱」字段

### 2026-09-19
1. 新增证书「云平台自动签发」：走标准 ACME 协议 + **DNS-01** 验证签发证书（`backend/service/ssl/acme/`），证书来源新增 `acme`（`ssl_certificate` 新增 `ca` / `ca_endpoint` / `dns_account_id` / `acme_email` / `last_renewed` / `last_error` 字段）；**不锁死 Let's Encrypt** —— 内置 Let's Encrypt（含 Staging）/ ZeroSSL / Google Trust Services，并支持「自定义 ACME 目录」填写国内云厂商托管 ACME 或自建/代理网关地址，规避服务器直连境外 CA 的网络问题。补齐 #65 中「ACME 自动签发未实现」的能力缺口
2. 新增云平台 DNS 解析适配层（`backend/service/ssl/acme/provider*.go`）：阿里云 DNS（RPC v1.0 HMAC-SHA1 签名）、DNSPod（`dnsapi.cn` + login_token）、Cloudflare（API v4，支持 API Token 与 Global Key 两种认证）、华为云 DNS（SDK-HMAC-SHA256 签名）、NameSilo（XML API），均只依赖各家开放 API 最小面、不引入厂商 SDK；创建/删除 TXT 记录幂等（同值记录复用），清理使用独立上下文避免残留
3. 新增自动续签调度器（`backend/service/ssl/renewer.go`）：按「到期前 **7 天** / **3 天**」两档节点续签，7 天节点失败后由 3 天节点兜底重试（可关闭兜底），检查周期默认 60 分钟（5 分钟~24 小时可调）；仅云平台证书参与自动续签，单张证书两次自动续签设有 6 小时最小间隔防止持续失败时高频打 CA；设置落库 `nging_kv`（`system.ssl_renew`），重启不丢失
4. 新增「立即检查」手动触发入口与续签失败可观测性：`last_error` 记录最近一次失败原因（新签失败不落库、仅回写已存在证书），列表以「上次续期失败」标签标出，概览卡片新增「云平台签发 / 自动续签中 / 失败数」与各节点的到期证书数统计
5. 新增 DNS 账号「证书平台」维度（`dns_account` 新增 `cert_provider` / `cert_endpoint`）：账号可直接作为 ACME 签发的渠道凭据来源，前端表单按平台动态渲染，列表新增证书平台列
6. 新增后端接口：`/manager/certificate/cas`（可用 CA 列表）、`/manager/certificate_issue_acme`（云平台签发）、`/manager/certificate_renew_acme`（云平台续期）、`/manager/certificate/renew_settings`、`/manager/certificate_renew_settings_save`、`/manager/certificate_renew_check`；`/manager/dns/providers` 增加 `cert_providers` 返回
7. 前端「SSL 证书」页新增「自动续签」设置卡片（节点单选 3/7 天、启用开关、失败兜底重试开关、检查周期与节点命中文案、立即检查按钮）与失败告警；签发/编辑表单新增「证书来源」选择（私有 CA / 云平台自动签发），云平台签发时按需渲染 CA、ACME 目录地址、DNS 账号与邮箱字段，列表面板新增 ACME CA 标签、自动续签标识与失败标识
8. 私钥与账号密钥保护：证书私钥仍不入库、以 `0600` 落盘 `data/ssl/keys/`；ACME 账号密钥按 CA 目录地址隔离存放于 `data/ssl/acme/accounts/`（`0600`），同一 CA 复用账号避免重复注册触发 CA 速率限制；签发的证书私钥统一使用 ECDSA P-256
9. 修正上一版引入的缺陷：云平台签发失败时不再写入 `ssl_certificate` 脏记录（原实现会把未落库的空记录 `Update` 进库），改为仅在有主键时回写失败原因
10. 补充单元测试：DNS 记录名拆分与父域候选推导、各厂商适配器构建与未知厂商拒绝、阿里云 RPC 签名串（空格编码 `%20`、含 Signature、无 `+`）、目录地址转安全文件名、SAN 归一化去通配符；云平台签发成功落库与私钥落盘、IP/缺账号/自定义 CA 缺目录地址的参数校验、失败不落库、续签节点窗口命中与自动续签开关、私有 CA 与手工证书不参与自动续签、两档节点集合推导、设置 KV 持久化与缓存恢复
11. 文档同步：README 的 SSL 证书章节补充「云平台自动签发（ACME / Let's Encrypt）」与「自动续签」两节（含三种证书来源对照、DNS-01 优势、自定义 ACME 目录用法、节点与周期说明），DNS 章节补充「证书平台可指定」，并修正功能列表中与实现不符的描述

### 2026-09-13（安全入口引导页）
1. 未登录访问端口显示安全入口引导页：启用安全入口后，直接访问 `/`、`/login` 不再返回 `404 page not found`，改为渲染引导页，说明「管理入口已受保护」并给出查看 / 重置安全入口的操作步骤（`backend/service/safeentrydeploy` 探测部署方式，容器内给出 `docker exec` 命令），引导页全程不输出随机路径，状态码仍固定 `404`（与普通 404 一致，端口扫描器无法据此判断入口是否启用）
2. 引导页支持内容协商：浏览器（`Accept: text/html`）得到后端直接渲染的自包含 HTML（不依赖前端构建产物，前后端分离部署、前端未就绪时同样可读）；XHR / fetch（`X-Requested-With` 或 `Accept: application/json`）得到同内容 JSON，前端新增 `/error/safe-entry` 页面（`frontend/management/src/views/error/SafeEntry.tsx`）渲染，前端不可达时回退通用文案
3. 前端请求客户端（`api/client.ts`）新增 `requestOptions.expect404`（预期内 404 交由调用方解析响应体，不触发全局 401 跳转与报错）与 `requestOptions.jsonResponse`（显式附加 `Accept` / `X-Requested-With` 要求后端返回 JSON）；注意 echo 默认把 `*/*` 映射为 HTML，因此后端显式忽略 `*/*` 并优先识别 `application/json` 与 `X-Requested-With`
4. 新增单测覆盖引导页内容协商、命令按部署方式生成、HTML 转义，以及「安全入口中间件改写 → 引导页」完整链路（校验状态码 404、不泄露随机路径、正常随机路径仍可访问）

### 2026-09-18

1. 新增「自动更新检查」（参考 ip-switching 项目的实现思路）：新增 `backend/service/upgrade` 服务，检测策略为「配置 `GOPANEL_UPGRADE_TOKEN` 时优先调 CNB Releases 接口（可同时拿到版本号 + 发布说明），否则回退 git smart-HTTP（无需认证，仅版本号）」，并通过 `GOPANEL_UPGRADE_REPO` / `_WEB_HOST` / `_API_HOST` / `_DOWNLOAD_BASE` / `_PROXY` / `_DISABLED` 支持私有仓库、镜像站与代理场景
2. 版本来源统一：新增 `application/version` 包作为版本号唯一事实来源（与 `main.go` 的 `VERSION`、`frontend/management/package.json` 一致），运行期以构建注入的 `GOPANEL_VERSION` 为准（Dockerfile.backend / allinone / dev 与二进制流水线均补齐注入），修复此前容器内「版本号恒为 dev」的问题
3. 更新方式按部署形态自动判定并在界面给出对应引导：**binary**（systemd + 二进制）→ 弹窗内下载升级包、重启面板后自动替换；**docker**（容器内运行）→ 引导拉取新镜像并重建容器；**manual**（无可用附件 / 非 Linux）→ 引导到发布页面手动下载
4. 新增「下载 → 校验 → 落盘 → 重启生效」的升级链路（区别于 ip-switching 的「下载即自杀替换」）：下载完成后写入程序同目录的 `GoPanel.update`（同一文件系统内才能原子改名），进程启动最早期由 `main.go` 的 `upgrade.ApplyPending()` 完成替换；校验包含体积下限与 ELF 文件头（防止用错误页/空文件覆盖自身），替换为「先备份再原子改名」（旧程序保留为 `GoPanel.bak`，失败自动回滚）
5. 新增「忽略此版本」能力：忽略清单持久化在配置目录 `upgrade_ignore.json`（删除即重置），忽略的版本不再提示更新，可在弹窗内取消
6. 补齐升级链路的最后一步：新增 `POST /manager/system/upgrade_restart`（重启面板并生效）与 `upgrade.RestartProcess()`，
   二进制部署下载完成后可在弹窗内直接点「重启面板并生效」；重启用 `syscall.Exec` 原地替换进程映像
   （命令行为空沿用原 argv、环境变量与监听端口原地继承、进程号不变），systemd 不视为退出、不触发 `Restart=` 策略，
   也避免了「重启走 webcore 未有公开 API / 直接 kill 可能被 systemd 判定失败」的问题；容器内运行时不提供该按钮，改为提示镜像地址
7. 新增接口 `/manager/system/upgrade_check`（检查更新）、`/manager/system/upgrade_ignore` / `upgrade_unignore`（忽略 / 取消忽略）、`/manager/system/upgrade_download`（下载升级包，异步）、`/manager/system/upgrade_progress`（进度轮询）、`/manager/system/upgrade_restart`（重启并生效）、`/manager/system/about`（关于信息），统一响应信封并附 swagger 注解
8. 前端新增 `src/api/upgrade.ts` 与「检查更新」弹窗（`views/Dashboard/UpgradeModal.tsx`），仪表盘「欢迎回来」卡片右上角提供入口：展示当前/最新版本、更新方式、更新内容、下载进度条与「待重启生效」提示，长耗时检查/下载设置独立超时并给出后端原始错误
9. 补充单元测试（版本号比较与归一化、git info/refs 与 Releases 响应解析、忽略清单持久化与损坏回退、附件命名与地址拼接、下载内容校验、流式下载进度、待替换升级包识别与替换回滚、配置环境变量取值）
10. 新增「SSL 证书」模块：证书独立成实体（`ssl_certificate` 表），支持面板内置私有 CA 一键签发、有效期/序列号/SHA-256 指纹跟踪、被引用站点数统计、一键续期与证书链导出，解决 #65 中「私有证书签发有透传无管理、证书绑死在单个站点上无法复用」的问题
11. 内置私有 CA（`backend/service/ssl/ca.go`）：首次使用时自动生成 4096 位根证书并落盘（`data/ssl/ca.crt`，私钥 `0600`），根证书可在界面下载导入浏览器/系统信任区，内网自签站点不再告警；站点证书有效期 1 年，支持通配符与 IP SAN，密钥位数可选 2048/3072/4096
12. 私钥不再落库：私钥以 `0600` 权限写入 `data/ssl/keys/<id>.key`，证书链写入 `data/ssl/certs/<id>.crt`，数据库只保存元数据与证书链；接口一律不回传私钥
13. 反向代理接入托管证书：`reverse_proxy` 新增 `ssl_cert_id` 引用证书（替换原先"PEM 明文粘贴进表单并落库"的 `ssl_cert` / `ssl_key` 字段），渲染 Caddyfile 时按「引用托管证书 → 写出文件并引用路径 / 未引用走 `tls internal`」两档输出；引用不存在的证书时创建接口返回 400，渲染时回退内置自签并记 error 日志
14. 新增「云平台 DNS 账号」：`dns_account` 表托管阿里云 DNS / DNSPod / Cloudflare / 华为云 DNS / NameSilo 凭据，AccessKey Secret 与 API Token 复用堡垒机的 AES-GCM 加密体系密文落库，界面只显示脱敏预览，编辑留空即沿用原值；补齐 #65 中「云平台 DNS 账号配置未实现、只有 dns-go 环境变量」的能力缺口
15. 新增后端接口：`/manager/certificate`（列表）、`/manager/certificate/status`（概览+CA 状态）、`/manager/certificate/options`（站点引用的下拉）、`/manager/certificate_view`、`/manager/certificate_issue`、`/manager/certificate_edit`、`/manager/certificate_renew`、`/manager/certificate_delete`、`/manager/certificate/ca`（根证书下载）、`/manager/certificate/download`（证书链下载），以及 `/manager/dns/accounts`、`/manager/dns/providers`、`/manager/dns/account_add`、`/manager/dns/account_edit`、`/manager/dns/account_delete`
16. 前端新增「SSL 证书」页面（概览卡片 + 私有 CA 卡片 + 证书表格 + 签发/编辑表单）与 DNS 页新增「云平台 DNS 账号」面板（按厂商动态渲染 AccessKey/Secret/Token/地域字段）；反向代理表单的 SSL 证书由「粘贴 PEM 文本域」改为「引用托管证书下拉」，列表新增证书列（引用证书名 / 内置自签 / 未启用）
17. 修正 README 中与代码不符的功能描述：移除「HTTPS 证书：Let's Encrypt 自动签发」与「动态域名 DDNS 支持阿里云/DNSPod/Cloudflare/华为云/Namecheap」两处沿袭上游的残留（当前均无对应实现），改为按实际能力描述「私有 CA 签发 + 托管证书复用」与「DNS 账号凭据托管 + dns-go 解析记录联动」
18. 修正 `Dns.tsx` 提示文案中的旧变量名：`NGING_DNS_API_URL` / `NGING_DNS_API_KEY` → `GOPANEL_DNS_API_URL` / `GOPANEL_DNS_API_KEY`（#62 重命名遗漏）
19. 补充单元测试：CA 生成与幂等复用、私钥权限、站点证书签发（SAN/链/签名校验）、密钥位数解析、序列号续期复用、指纹格式、证书 CRUD 与引用保护、站点渲染（引用证书/证书缺失回退/内置自签）、代理引用校验与证书名回填、DNS 账号加密落库/脱敏/凭据沿用/停用拦截/厂商校验

### 2026-09-17
1. 全量清理遗留的旧 nging 命名：所有环境变量由 `NGING_*` 统一为 `GOPANEL_*`（启动参数、DB 连接、日志、宿主机挂载点、防火墙实现、堡垒机密钥、节点令牌、dns-go 联动、构建版本等，含 viper 的 `SetEnvPrefix`），后端各包内的环境变量常量同步更新
2. 收敛环境变量清单：新增 `application/env.go` 登记全部运行期环境变量（启动参数清单仍在 `cliconfig_load.go` 的 `specs()`），并说明 backend 子包因避免 import cycle 各自定义常量的约定与对应关系
3. 容器内工作目录 `/home/nging` 统一为 `/home/gopanel`（Dockerfile 系列、supervisord、全部 compose 编排与文档），配置命名卷 `nging-config` 改为 `gopanel-config`，dev 编排的项目名 / 容器名 / 网络名 / 本地镜像名统一为 `gopanel-dev-*`
4. 默认值去 nging 化：数据库默认库名 `nging` → `gopanel`（含 compose 的 `DB_NAME` / `MYSQL_DATABASE` / `POSTGRES_DB` 等）、示例密码 `nging123456` → `gopanel123456`、SQLite 默认文件名 `nging.db` → `gopanel.db`（宿主机与文档路径同步为 `/home/gopanel/config/gopanel.db`）
5. Caddy 编排服务名与上游默认值统一：`nging` / `nging-caddy` 服务改名 `gopanel` / `gopanel-allinone`，`GOPANEL_UPSTREAM` 默认值由 `gopanel-backend:12395` 改为 `gopanel:12395`，与容器名保持一致
6. 前后端用户可见命名同步：前端 localStorage 键（`gopanel-admin-token` / `gopanel-admin-user` / `gopanel-admin-login-path`）、配置导出文件名 `gopanel-config-*.yaml`、升级会话 nonce 与上传缓存目录、水印图片资源 `gopanel-gear.png`、后台模板中的程序名文案
7. 工具与构建配置更名：`tool/nging-builder` → `tool/gopanel-builder`（含 `GoPanelVersion` / `GoPanelLabel` 字段）、`tool/nging-upgrade*.sh` / `tool/nging-installer` / `tool/nging-plugins-update` 一并改名，`.gvt` 下的 hook 与镜像配置文件改名，GitHub workflow 与 `tower.yml` 中的构建示例参数同步
8. 文档全量对齐：README / README_docker / docker-compose/README / docs 中的环境变量表、容器路径、数据库默认值、编排服务名与示例命令全部改为新命名，并补充「环境变量统一 `GOPANEL_` 前缀」的命名约定说明
9. 明确保留项（与程序名无关，属框架或第三方约定）：AGPL 版权头、第三方依赖 `nging-plugins/*` 与 `admpub/nging` 上游引用、webcore 框架数据库表名 `nging_*`、OAuth2 标识 `nging`、升级 SQL 文件名 `preupgrade.3_0.nging.sql`

### 2026-09-13
1. 新增「服务启动自检」日志：启动时一次性输出版本、Go 版本、工作目录、配置目录与配置文件（含是否存在）、运行模式、管理后台端口、默认站点端口、日志输出目标与级别、访问日志开关、是否运行在容器内、数据库是否就绪；端口被占用时直接给出 `监听端口不可用` 错误，容器部署排障时 `docker logs` 第一屏即可定位「配置没生效 / 数据库没连通 / 端口没监听」
2. 新增逐请求「HTTP访问」日志（`backend/pkg/accesslog`）：以 Pre 中间件形式注册在所有路由之上（与安全入口改写互不影响），记录**客户端原始请求路径**、方法、状态码、耗时、响应字节数、客户端 IP、Host、User-Agent 与 `request_id`，状态码 5xx 记 error、4xx 记 warn；此前请求被拒绝或未命中路由时可能完全没有日志，导致无法判断「请求到底有没有到后端」
3. 日志默认改为 **stdout + 文件双输出**（`GOPANEL_LOG_OUTPUT` 留空即双写），此前默认只写文件会让容器终端一片空白；同时把 admpub 侧全局日志（standard server 等未走桥接的组件）target 收敛为 stdout，修掉 webcore 重建 file target 后写入 nil writer 引发的启动期 panic（`fmt.Fprintf: invalid memory address`）
4. 请求未携带 `/api` 前缀时输出 `请求未携带 /api 前缀` 告警（含 path 与 referer），用于快速识别「前端/网关漏转发 /api 路径」导致的接口 404；`/auth/entry` 响应新增 `requestID` 字段，前端错误提示可与后端日志逐条对齐
5. 前端容器镜像与编排补充 `GOPANEL_LOG_OUTPUT` / `GOPANEL_ACCESS_LOG` 环境变量（默认 `stdout` / `on`），纠正 `Dockerfile.frontend` 中与实际默认值不符的 `BACKEND_URL` 注释
6. 新增部署自检脚本 `scripts/check-deploy.sh`：一次性验证「后端直连 / 前端代理 / 容器状态 / 日志输出」四项，并对每类失败给出具体排查方向；README 补充「部署自检与排障」章节（curl 验证、日志关键字、request_id 关联、常见根因对照），README_docker 补充日志与访问日志说明
7. 补充访问日志与启动自检单元测试（开关取值、路径与查询串解析、改写前后路径一致性、关闭时不干扰请求链路、配置文件存在性判断、端口可用性探测）

### 2026-09-16
1. 重构反向代理与上游资源的耦合：**后端节点成为唯一事实来源**，移除 `upstream.address/port` 单节点兼容字段（模型、仓储、服务、前端表单与列表同步调整）；`upstream_node` 详情、渲染、探活统一以节点表为准，一次消掉 `replaceNodes` / `renderProxy` / `ProxySvc.View` 三处各自实现的"节点缺失回退兼容字段"分支
2. 新增 `UpstreamDials` / `UpstreamDialMap` / `UpstreamViews` 作为「上游 → dial 列表」的唯一出口，渲染与展示共用；上游列表与代理列表新增 `dial` / `node_count` 字段，并改为批量查询（`ListByUpstreamIds` / `ListByProxyIds` / `CountByProxyIds`），消除列表与详情中的 N+1 查询
3. 补齐事务边界：新增 `databases.WithTx` 与事务内仓储 `repository.UseTx`，`ProxySvc.Create/Update/Delete`、`UpstreamSvc.Create/Update/Delete` 的跨表写入（代理 + 绑定、上游 + 节点、级联解除绑定）全部包进单个事务，中途失败不再留下孤儿绑定或孤儿节点
4. 补上域名资源的唯一性约束：新增 `ReverseProxy.DisplayDomain`（域名缺省回退监听端口、非默认端口写入 `域名:端口`）、`DomainKey`（小写化 / 多域名排序归一）与 `ProxyEndpointKey`（域名 + 端口 + 路径），新增 `bizerror.ErrDomainConflict`，同端点重复创建返回 400；此前同域名同端口可建任意多条代理
5. 消歧 `caddySite`：重命名为通用的 `ParsedSite`，nginx / caddy1 / caddy2 三种解析器统一输出该 DTO，落库逻辑只消费它；站点命名统一为 `站点名 = 域名 + 非根路径`（缺域名回退监听端口、再回退 localhost），并统一 nginx 多 `server_name` 与 caddy 多 host 的拆分策略（每个域名一个站点），消除 caddy1 取原始地址、caddy2 取 host 造成的导出重复站点
6. 修复"导出 → 再导入"不闭环：`renderProxy` 完整消费代理字段（监听端口写入站点地址、路径用 `handle_path`、SSL 补 `tls`、负载均衡写 `lb_policy`、状态写 `# status:` 指纹），`importSite` 回填监听端口、事务化写入并重置扫描缓存；导出改为幂等（内容一致不重写、正文一致仅状态变更才刷新、其余情况绝不覆盖本地改动），新增 `unchanged_files` 统计
7. 修复两处真实缺陷：`handle_path` 参数不再重复追加 `*`（此前导入再导出会产出 `/api**` 非法配置）、多端口站点在 caddy2 解析阶段按路由去重（此前同一站点会被重复导入）
8. 补充单元测试（dial 唯一出口与 IPv6 地址拼装、域名键归一与端点冲突、增删改事务回滚与级联清理、列表批量 dial、渲染全字段、导出 → 导入 → 再导出内容稳定、多 `server_name` 拆分、站点命名与端口回填），并同步更新前端 API 类型与上游 / 代理管理页面

### 2026-09-15
1. 新增「端口监控」：列出主机监听端口（TCP 仅取 LISTEN 态，UDP 无连接态全部纳入），展示端口号、协议、监听地址、进程号、进程名、进程路径、启动命令与所属用户，支持按协议（tcp/udp）与关键字（端口 / 地址 / 进程 / 路径 / 用户）筛选
2. 新增防火墙放行状态联动：复用防火墙模块的规则列表，按「端口 + 协议」匹配规则，在端口列表上标注「已放行 / 未放行 / 已拒绝 / 防火墙未启用 / 无防火墙」，并统计对外暴露但未放行的端口数量（暴露未放行会高亮风险提示）
3. 采集实现为纯标准库解析 `/proc/net/{tcp,tcp6,udp,udp6}`，再经 socket inode 关联 `/proc/<pid>/fd` 得到所属进程，不依赖 ss / netstat / lsof，静态编译即可跨发行版使用；容器部署时读取宿主机 `/proc`（`GOPANEL_HOST_ROOT`，默认 `/host`）并将进程路径还原为宿主机视角
4. 新增后端接口 `/manager/port/list`（列表 + 汇总 + 防火墙状态）与 `/manager/port/detail`（单端口详情 + 命中的防火墙规则），统一响应信封并附 swagger 注解；新增前端菜单「端口监控」页面（汇总卡片 + 筛选 + 表格 + 详情抽屉）
5. 补充端口模块单元测试（IPv4/IPv6 十六进制解析、监听态过滤、进程关联、宿主机前缀剥离、uid 归属、协议与关键字筛选、汇总统计、防火墙端口匹配与放行状态判定、模拟 /proc 结构端到端采集、接口信封与参数校验）
1. 新增「主机监听端口监控」：仪表盘展示本机监听端口列表，每条记录关联端口号、协议（tcp / tcp6 / udp / udp6）、监听地址与该端口的持有进程（进程号、进程名、可执行文件路径、命令行）
2. 端口数据来源为 `/proc/net/{tcp,tcp6,udp,udp6}` 中的监听状态条目，进程关联通过遍历 `/proc/<pid>/fd` 匹配套接字 inode 实现，不依赖 lsof / ss / netstat，纯标准库、无新增依赖
3. 新增接口 `/manager/system/ports`：支持 `protocol`（tcp / tcp6 / udp / udp6 / all，tcp 与 udp 同时包含对应 IPv6 项）协议筛选与 `keyword` 关键字过滤（端口号 / 协议 / 监听地址 / 进程号 / 进程名 / 进程路径 / 命令行），响应含协议分布与统计（TCP/UDP、IPv4/IPv6、已关联/未关联进程数量）
4. 端口列表带 5 秒短时缓存（采集需遍历全部进程，避免高频刷新重复开销）并提供强制失效入口；容器内挂载宿主机根目录（`GOPANEL_HOST_ROOT`）时优先采集 `<挂载点>/proc`，可直接查看宿主机端口
5. 仪表盘新增「监听端口」面板：支持协议下拉筛选与关键字搜索（服务端筛选，列表与统计口径一致）、未关联进程数量提示、进程路径过长省略并可悬浮查看完整路径与命令行
6. 补充端口相关单元测试（/proc/net 地址与监听项解析、IPv4/IPv6 识别、采集根目录选择、进程号枚举、inode 与进程关联及缓存、协议与关键字匹配、统计口径、短时缓存、真实监听端口端到端关联、接口信封与筛选参数），并同步更新 README / 开发文档 / Swagger

### 2026-09-14
1. 新增「服务路径配置」：nginx / caddy 的配置目录与站点(html)目录均支持自定义，取值优先级为「自定义配置 > 自动探测 > 内置默认值」，自定义值落库 `nging_kv` 重启不丢失
2. 路径自动探测：未自定义时按候选清单逐个探测，**存在即采用**（nginx 配置目录依次尝试 `/etc/nginx/nginx.conf`、`/etc/nginx/conf.d`、`/etc/nginx`、`/usr/local/nginx/conf`；站点目录与 caddy 各路径同理），候选全部不存在时回退内置默认值，保证首次部署可用
3. 新增接口 `/manager/config_path`（GET 查询 / POST 保存）、`/manager/config_path/reset`（恢复自动探测）、`/manager/config_path/detect`（立即探测），返回生效路径、来源标识与候选清单；自定义路径保存时自动创建目录，不可用时直接报错
4. 配置同步适配生效路径：`config_sync/scan` 与 `config_sync/import_local` 扫描 nginx 与 caddy 各自的生效配置目录，支持 `kind=nginx|caddy` 只同步其中一套并在结果中返回 `targets`；`config_sync/export_local` 输出到面板托管的 caddy 目录（自定义优先，否则 `data/caddy`）
5. 节点配置下发（`/agent/config`）按 `type`（nginx/caddy）写入节点上对应的生效配置目录，未给出时按文件名归类（`*.conf` → nginx，其余 → caddy）
6. 补充服务路径单元测试（优先级、自动探测、取消自定义与重置、服务类型分类、同步目标过滤、按类型导入导出、接口信封与非法目录校验），并同步更新 README / 开发文档 / Swagger

### 2026-09-13
1. 新增二进制安装方式：tag 发布流水线构建 linux-amd64 / linux-arm64 / linux-arm-softfloat 三个二进制并上传为 CNB Release 附件，新增 `scripts/install.sh`（仅做架构判断、按版本拼接下载链接、下载后把参数透传给主程序执行，不含任何服务管理逻辑）
2. 新增 systemd 服务注册管理：主程序通过 `gitee.com/liumou_site/glsm/v2` 实现服务注册与启停，新增 `-install`（注册开机自启并启动，已注册则更新配置后重启）、`-uninstall`（停止并删除）、`-service <status|start|stop|restart>`（不带值等同 status）、`-sudo-pass`（非 root 用户的 sudo 密码）、`-service-user`（服务运行用户，默认 root）参数；服务名固定 `gopanel.service`，工作目录为二进制所在目录
3. 新增 `Dockerfile.bin`：buildx 单次三架构构建二进制并以 `-o type=local` 导出，镜像内构建前端产物后经 go:embed 嵌入，无需额外工具链
4. CNB 流水线 tag_push 新增 `build-binaries` 与 `upload-release-assets` 阶段：自动创建 Release（不存在时）并按文件名上传二进制附件，供安装脚本按版本直链下载
5. 补充服务管理单元测试（操作优先级与归一化、路径补全、参数取值、参数透传），同步更新 README（安装脚本用法、下载文件名与架构对照、systemd 服务管理）
1. 新增「堡垒机」：远端 SSH 主机集中托管，支持通过密码或密钥（含私钥口令，兼容 OpenSSH / PEM）添加主机，提供分组、备注与连通性检测（使用托管凭据实际拨号并在目标机执行探活命令，回写在线状态与失败原因）
2. 堡垒机凭据安全：密码 / 私钥 / 口令以 AES-256-GCM 加密后落库（主密钥取自 `GOPANEL_BASTION_KEY`），接口一律不回传明文，列表仅以 `has_password` / `has_key` 标识是否已配置；编辑时凭据留空表示沿用原值
3. 堡垒机安全码防护：开启后连接（检测）主机前需校验安全码，关闭或修改安全码同样需要校验（防止会话被劫持后绕过）；安全码仅保存加盐迭代摘要、无法找回，校验通过后本次会话 30 分钟内免重复输入，进程重启即失效
4. 补充堡垒机单元测试（凭据加解密往返与兼容、安全码哈希与门禁会话、SSH 认证方法与拨号错误翻译、主机 CRUD 与校验、接口信封与安全码门禁）
5. 新增数据表 `ssh_host`，随启动自动迁移
6. 新增「仪表盘宿主机信息」：仪表盘首页展示当前宿主机运行环境（操作系统与内核、CPU 型号与核心数、主机名、默认出口 IP 与网卡、各网卡 IPv4、容器/物理机、开机与面板运行时长）
7. 新增实时性能数据展示：系统负载（1/5/15 分钟并按核心数折算百分比）、CPU 使用率、内存与交换分区、各挂载点硬盘使用率与总使用率、网络累计收发流量，默认每 5 秒自动刷新并支持手动刷新
8. 新增后端接口 `/manager/system/environment`、`/manager/system/metrics`、`/manager/system/overview`（统一响应信封，支持 swagger 注解）
9. 宿主机信息采集实现纯标准库读取 /proc 与 /etc/os-release，不引入 CGO 与新依赖；指标带短时缓存，磁盘列表自动过滤虚拟文件系统与容器单文件 bind 挂载并按设备去重
10. 补充宿主机信息单元测试（环境字段、指标完整性、负载折算、内存解析、df 解析与磁盘过滤去重、接口信封），并同步更新 README

### 2026-09-12
1. 新增「SSH 管理」：宿主机 SSH 一站式管理，支持密钥管理（authorized_keys 增删/启停、在线生成 ed25519/RSA/ECDSA 密钥对）、登录日志查看（解析 /var/log/secure、/var/log/auth.log 与二进制 wtmp，支持按账号/IP、成功失败、时间范围筛选）、root 登录权限管理（PermitRootLogin 三档：禁止 / 仅密钥 / 允许，含 PasswordAuthentication 状态展示）与登录白名单管理（AllowUsers / DenyUsers，支持 user@来源 限定）
2. SSH 配置改写安全策略：原地改写 sshd_config（保留注释与原格式）、写入前自动备份 sshd_config.gopanel.bak、临时文件 + rename 原子写入，改写后可一键重载 sshd
3. 容器部署支持管理宿主机 SSH：挂载宿主机根目录与 /var/log 后（GOPANEL_HOST_ROOT=/host）自动经 nsenter 作用于宿主机，与防火墙模块行为一致
4. 补充 SSH 模块单元测试（sshd_config 解析与改写、authorized_keys 读写与指纹、密钥对生成、认证日志与 wtmp 解析、root 登录与白名单往返、接口信封与参数校验）
5. 移除用户注册功能：删除后端 `/register` 路由与处理器、前端注册页与登录页注册入口，后台账号统一由管理员在「用户管理」中创建
6. 下线邀请码功能：移除后台邀请码接口、菜单与权限项，以及前端邀请码列表/编辑页面
7. 同步更新文档：README、docs/README.md、docs/developer.md 说明「仅管理员创建用户」，并清理安全入口与 IP 白名单中的 `/register` 路径
8. 新增「防火墙管理」：自动探测 firewalld / ufw / nftables / iptables，支持查看状态、规则增删与启停
9. 容器部署支持管理宿主机防火墙：挂载宿主机根目录（`GOPANEL_HOST_ROOT=/host`）后自动经 nsenter 作用于宿主机；镜像内置 util-linux，各 compose 编排内联挂载与特权配置（默认注释）
10. 补充防火墙单元测试（各实现规则解析与参数校验），同步更新 README / README_docker / docker-compose 文档

### 2024-09-29
1. MySQL数据管理: 支持设置null值；修复提交未修改索引信息时的判断问题

### 2024-09-25
1. 修复云备份编辑时显示选择的SFTP账号不正确
2. 修改云备份在进行备份操作前如果出现错误导致备份状态未恢复

### 2024-09-05
1. 修复执行计划任务停止操作时导致程序崩溃(此bug由2024-08-19第1项功能修改时引入)

### 2024-08-23
1. 优化下拉选择组件(select2,selectPage)输入中文搜索时的处理

### 2024-08-19
1. 优化计划任务 CPU 占用
2. MySQL 数据库管理工具中修改账号密码功能支持选择认证插件
3. 验证码模板文件如果不存在，支持自动使用 default 模板
4. 优化执行系统命令功能的输出格式并增加查询 Linux 服务的一键命令链接

### 更早(略)...