// GoPanel 启动编排（gin 版）。
//
// 用法：
//
//	gopanel                             # 配置文件默认 /etc/gopanel/config.toml，缺失时由环境变量驱动
//	gopanel -c /etc/gopanel/config.toml # 指定配置文件
//	gopanel -p=8080                     # 临时指定监听端口（调试用，不落盘）
//	gopanel -version                    # 输出版本
//	gopanel -upgrade                    # 检查更新并下载升级包（重启后生效）
//	gopanel -node-join=<地址> -node-token=<令牌>  # 把本机注册为某主节点的子节点
//	gopanel uninstall                   # 卸载系统服务（等价 -uninstall，子命令写法）
//
// 职责边界：传参解析在仓库根 main.go（入口 = 传参 + 调用本包启动编排，
// 详见根 main.go / cli_flags.go 头注释）；本文件是启动编排的唯一实现
// （run / runCommandModes / selfcheck 同包），只接收解析结果 Options。
//
// Swagger 接口文档（swag init -g internal/app/main.go -o docs --parseDependency --parseInternal）：
// 数据结构拆分到 internal/model/<域> 子包后，注解里的类型以「包别名.类型」书写，
// 需 --parseDependency 让 swag 跟随 import 解析到子包（--parseInternal 覆盖内部包）。
// 文档信息注解集中在本文件，各接口的 @Summary/@Router 注解就近写在各 handler 上，
// 生成产物为 docs/docs.go、docs/swagger.json、docs/swagger.yaml。
//
// @title GoPanel API Documentation
// @version 5.2.11
// @description GoPanel 管理后台 API 接口文档。所有业务接口统一以 /api 为前缀，响应为统一信封 {code, message, data}（code=200 表示成功，data 为业务数据）。
// @host localhost:12395
// @BasePath /
// @schemes http https
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description 登录后获取的 Token，格式：Bearer {token}
package app

import (
	"fmt"
	"os"
	"strings"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	settingsstoredata "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	lxcapi "cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	nerdctlapi "cnb.cool/liumou178/GoPanel/internal/service/container/nerdctlapi"
	desktopsvc "cnb.cool/liumou178/GoPanel/internal/service/desktop"
	"cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	settingsstore "cnb.cool/liumou178/GoPanel/internal/service/settings/store"
	storeSvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"
	"cnb.cool/liumou178/GoPanel/internal/service/upgrade"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// SPA 资源注入（spaAssets / SetAssets）见 assets.go。
// 统计端是独立入口（cmd/statistics → internal/statisticsapp），本包不再包含
// 「同一进程切换成统计端」的分支。

// Main 是服务启动的唯一入口实现：接收入口 main.go 解析好的参数（Options），
// 装配依赖、启动服务，进程退出码即返回值。
//
// 由仓库根 main.go 调用（go build -o GoPanel .）：传参解析与 help / 端口生效
// 在根包完成（见根 main.go 头注释），本函数只做启动编排。
func Main(opts Options) {
	os.Exit(run(opts))
}

// runCommandModes 处理「跑完就退出」的命令行分支（-version / 排障命令 /
// 服务管理 / 更新检查）并返回是否已处理。
//
// 分支顺序本身就是设计约束（见各段注释），因此抽成函数只为让 run 的语句数
// 保持在 funlen 上限内，顺序与语义与原内联写法完全一致。
func runCommandModes(opts Options, confFile string) (bool, int) {
	if opts.Version || envBool(config.EnvVersion) {
		printVersionInfo()
		return true, 0
	}

	// ---------- 4. 安全访问入口查询 / 重置（-se / -sr，需要读库） ----------
	// 放在版本分支之后、日志初始化之前：本命令只打印「地址」，
	// 不启动服务，也不应因日志目录不可写而失败（排障场景）。
	entryOpts := entryOptionsOf(opts, entryFromEnv())
	if entryRequested(entryOpts) {
		return true, runEntryCommand(confFile, entryOpts)
	}

	// ---------- 4.2 后台密码重置（-rp，需要读库） ----------
	// 同样的排障命令定位：改完密码即退出，不启动服务、不初始化日志
	if passwordRequested(opts) {
		return true, runPasswordCommand(confFile, passwordOptionsOf(opts))
	}

	// ---------- 4.21 宿主机终端安全码重置（-rsc，需要读库） ----------
	// 安全码只存摘要，网页端修改必须验旧码 —— 忘记时只能从这里恢复：
	// 不带值 = 清除（终端回落 IP 白名单），带值 = 直接重置为新安全码
	if terminalSecurityResetRequested(opts) {
		return true, runTerminalSecurityResetCommand(confFile, terminalSecurityResetOptionsOf(opts))
	}

	// ---------- 4.25 节点注册（-node-join / -node-token，需要读库） ----------
	// 在子节点上执行的接入命令，与面板「本机接入」表单写同一份数据。
	// 与 -rp 的差别：失败必须返回非零码——本命令由主节点给出的命令直接调用，
	// 静默成功会让「已接入」的假象一路带到排障现场。
	if opts.NodeJoinInvalid {
		_, _ = fmt.Fprint(os.Stderr, nodeJoinUsage)
		return true, 2
	}
	if nodeJoinRequested(opts) {
		return true, runNodeJoinCommand(confFile, nodeJoinOptionsOf(opts))
	}

	// ---------- 4.3 系统服务管理（-install / -uninstall / -service，基于 glsm） ----------
	// 注册/卸载/启停 gopanel.service：不读配置、不连数据库、不初始化主日志，
	// 在任何环境都能给出明确结果（非 Linux root 时明确报错）。
	// 位置同样关键：排在 logger.Init 与配置加载之前——配置损坏、数据库不可达、
	// 端口已被占用时恰恰最需要卸载/启停能力，不能被启动链路的前置条件绑死。
	// 每一步的结构化日志由 service.log 承接（主 logger 此刻尚未就绪）。
	if opts.Install || opts.Uninstall || strings.Compare(opts.ServiceAct, "") != 0 || opts.ServiceInvalid {
		return true, runServiceCommand(opts)
	}

	// ---------- 4.4 更新检查 / 升级（-upgrade，命令行版「自动检查更新」） ----------
	// 检查不需要数据库（升级配置全部来自环境变量与构建期注入），与 -version 同属
	// 「不依赖配置 / 数据库」的命令；下载会写程序同目录的 GoPanel.update，由下次
	// 启动的 ApplyPendingAndRestart 完成替换。放在服务管理之后、日志初始化之前：
	// 本命令自带 stdout 报告，不要求主日志目录可写。
	if upOpts, err := upgradeOptionsFor(opts); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return true, 1
	} else if strings.Compare(upOpts.action, ``) != 0 {
		return true, runUpgradeCommand(upOpts)
	}

	// 未命中任何命令分支：继续常规服务启动流程
	return false, 0
}

// run 执行启动流程并返回退出码（让 defer 正常生效，也便于测试）。
// 参数解析在根 main.go（入口职责），本函数只接收解析结果 app.Options。
func run(opts Options) int {
	// ---------- 1. 注入构建期信息（版本 / 发行包），供「检查更新」与程序信息使用 ----------
	bootstrap.Apply()

	// ---------- 2. 环境变量优先：覆盖命令行参数 ----------
	// 主配置固定 /etc/gopanel/config.toml：缺失时在此生成（版本 / 服务管理等
	// 子命令同样受益——装完即有配置，-install 打印的访问地址能取到 HTTPS 协议头）
	confFile := ensureMainConfig(resolveConfigFile(opts.Config))
	if handled, code := runCommandModes(opts, confFile); handled {
		return code
	}

	// 初始化主日志（环境变量驱动）；数据库连接与迁移日志双写主日志 + db-init.log
	// 必须先于配置加载：配置读取失败也要能在日志与输出里看到完整原因与自检信息
	logger.Init()
	defer logger.CloseDBInit()
	defer logger.SyncDBInit()
	defer logger.SyncUpgrade()
	defer logger.Sync()

	// ---------- 4.5 应用待生效升级包（服务已安装 / 已运行环境的更新路径） ----------
	// 只放在服务启动路径：-version / -install 等子命令不触发升级替换。
	// 存在升级包时落盘替换并原地加载新程序映像（同 PID 自重启），
	// 面板内重启与 systemctl restart 一次操作即完成升级；失败按旧版本继续。
	// 在 logger.Init 之后、配置/数据库加载之前：替换与失败日志能落盘留痕。
	if upgrade.ApplyPendingAndRestart() {
		return 0 // exec 成功则不会执行到这里，防御性返回
	}

	cfg, ok := applyStartupConfig(confFile)
	if !ok {
		return 1
	}
	// 容器引擎默认端点来自 [container_engine]，KV 中已保存的设置优先。
	containersettings.SetRuntimeDefaults(cfg.ContainerEngine.Endpoint, cfg.ContainerEngine.Type)
	// 标准 nerdctl 只提供 CLI，不监听 Docker API。面板内置的适配桥必须在任何
	// 引擎探测 / 容器请求之前启动，/run/gopanel/nerdctl.sock 才会出现在设置页
	// 的引擎候选列表里；PATH 上没有 nerdctl 时 Start 静默跳过。
	if err := nerdctlapi.Start(); err != nil {
		logger.Error(`启动 nerdctl 适配桥失败`, zap.Error(err))
	}
	defer nerdctlapi.Stop()
	// 标准 LXC 同样没有 Docker API，用独立 socket 暴露容器生命周期适配。
	// 宿主机没有 lxc-* 命令时 Start 静默跳过，不影响其他引擎。
	if err := lxcapi.Start(); err != nil {
		logger.Error(`启动 LXC 适配桥失败`, zap.Error(err))
	}
	defer lxcapi.Stop()
	// GitHub 加速默认值来自 [github_accel]，系统设置保存的 KV 优先。
	settingsstore.SetGithubAccelDefaults(settingsstoredata.GithubAccelSettings{
		Enabled:                cfg.GithubAccel.Enabled,
		MirrorAPIURL:           cfg.GithubAccel.MirrorAPIURL,
		Mirrors:                cfg.GithubAccel.Mirrors,
		ProbeIntervalMinutes:   cfg.GithubAccel.ProbeIntervalMinutes,
		DownloadTimeoutSeconds: cfg.GithubAccel.DownloadTimeoutSeconds,
		RaceDownload:           cfg.GithubAccel.RaceDownload,
	})

	// 自动生成主 Caddyfile（幂等，已存在则不覆盖）：面板托管的 caddy 配置目录，
	// 独立 Caddy 容器模式把该目录挂载为 /etc/caddy 并以 --watch 运行，
	// 面板站点导出即自动生效，无需手动复制配置文件
	configsync.EnsureMainCaddyfile()

	db, err := store.Open(cfg.DB)
	if err != nil {
		logger.DBInitError(`连接数据库失败`, zap.Error(err))
		// 排障最关键的一条：把「没设置的变量」与「实际生效的连接摘要」一起打出来
		logStartupSnapshot()
		return 1
	}
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		logger.DBInitError(`数据库迁移失败`, zap.Error(err))
		return 1
	}
	// 按库中策略重放容器出站隔离规则：面板重启后 DOCKER-USER 可能被清空。
	containersvc.Svc.ReconcileContainerEgress()

	// ---------- 4.5 注入安全入口「是否已完成初始化」判定 ----------
	// 安全入口中间件（EntranceGuard）在启用且已初始化时拦截所有 /api 请求
	// （白名单除外）。未注入本判定时 safeentry.Installed() 恒为 true，
	// 首次部署（尚未创建管理员）时会把安装向导 /api/setup/*、验证码、SM2
	// 密钥等接口一并 401 拦截，管理员将被锁在系统外无法完成初始化。
	// 判定口径与安装向导一致：存在任意用户即视为已初始化；
	// 数据库异常时按已初始化处理（fail-closed，不放行未知请求）。
	safeentry.SetSafeEntryInstallChecker(func() bool {
		installed, err := user.New().AnyExists()
		if err != nil {
			// fail-closed（按已初始化处理）是安全语义，但必须留痕：这正是
			// 「装完之后安装向导的接口全部 401、被锁在系统外」这一类问题的
			// 唯一线索——数据库异常时向导接口会被入口拦截，控制台看不到
			// 这行就只能从浏览器 401 干猜。
			logger.Error(`安装状态查询失败，安全入口按已初始化处理（fail-closed）`,
				zap.Error(err))
			return true
		}
		return installed
	})
	// 首次部署的向导入口提示（未初始化时控制台直接给出向导地址）
	logSetupEntryHint()

	// ---------- 5. 中心商店仓库源预置（仅首次，用户删除后不再自动重建） ----------
	// 建表后先本地落库，再由每日自动更新循环在后台拉取内容：
	// 无外网时同步失败只记日志，不阻塞服务启动。
	storeSvc.StoreSvc.EnsureOfficialRepo()
	// 存量官方应用补默认自定义网络：改了规范的存量应用等不到用户手点「同步仓库」，
	// 这里按本地库里的描述重写一次（幂等，只改本地库，见 store_network_migrate.go）
	storeSvc.StoreSvc.BackfillOfficialRepoNetwork()
	// 每日应用源更新放在本地补写之后启动，避免首次同步与补写并发改同一批描述
	storeSvc.StoreSvc.StartDailySync()
	// 应用版本 tag 每日同步（落库 store_app_tag）：安装向导读本地快照并展示
	// 「最后一次更新」，不必每次进页面都请求镜像站 / Git 平台
	storeSvc.StoreSvc.StartAppTagDailySync()

	// ---------- 5.2 安装统计数据上报（默认开启，见 datashare_boot.go） ----------
	bootDataShare(cfg)

	// ---------- 5.5 后台自动检查更新（周期经 GOPANEL_UPGRADE_INTERVAL 配置，缺省 6h） ----------
	upgrade.UpgradeSvc.StartAutoCheck()

	// 默认监听所有接口：:port 等价于绑定 0.0.0.0 与 ::（宿主机所有网卡均可访问）。
	// 如需仅本机访问，可结合宿主机防火墙规则限制 12395 端口的来源网段。
	// ---------- 5.8 写入 PID 文件（Linux 标准 /run/gopanel.pid，与 unit PIDFile= 同路径）----------
	// 写在 HTTP 服务启动之前：只有常驻服务进程持有 PID 文件，
	// -version / -install 等子命令不产生；失败仅告警不阻断启动
	if pidPath, err := AcquirePIDFile(); err != nil {
		logger.Warn(`PID 文件写入失败（不影响功能）`, zap.Error(err))
	} else {
		defer ReleasePIDFile() // 优雅退出（systemctl stop / kill）时清除
		logger.Info(`PID 文件已写入`, zap.String(`path`, pidPath), zap.Int(`pid`, os.Getpid()))
	}

	// 远程桌面：面板按需拉起的 x11vnc 随进程退出回收（管理员自建实例不受影响）
	defer desktopsvc.Shutdown()

	// SPA 资源：嵌入产物（入口经 SetAssets 注入），磁盘 spaAssetsDir 存在时叠加为优先读取
	// （本地源码运行改完前端立即生效，见 server.WithAssetsDir）。
	srv := server.New(cfg, server.WithAssets(spaAssets), server.WithAssetsDir(spaAssetsDir))
	if srv.RBACErr != nil {
		// 授权体系装载失败不能带病启动：继续运行只会让全部登录态请求 403，
		// 或在没有策略时错误放行。直接退出，由 systemd 保留失败状态与日志。
		logger.Error("RBAC 初始化失败，拒绝启动", zap.Error(srv.RBACErr))
		return 1
	}
	if err := server.Run(srv, fmt.Sprintf(":%d", cfg.Server.Port), initPanelTLS(cfg)); err != nil {
		logger.Error("服务退出异常", zap.Error(err))
		return 1
	}
	return 0
}
