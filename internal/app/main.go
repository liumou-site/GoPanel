// GoPanel 启动编排（gin 版）。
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

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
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

// run 执行启动流程并返回退出码（让 defer 正常生效，也便于测试）。
// 参数解析在根 main.go（入口职责），本函数只接收解析结果 app.Options。
func run(opts Options) int {
	// ---------- 0. 升级看门狗模式（辅佐进程，见 upgrade/watchdog.go） ----------
	// 在日志 / 配置 / 数据库初始化之前分流：新版本起不来时看门狗
	// 不依赖任何启动产物即可完成健康监控与自动回滚。
	if handled, code := upgrade.RunRequestedWatchdog(); handled {
		return code
	}

	// ---------- 1. 注入构建期信息（版本 / 发行包），供「检查更新」与程序信息使用 ----------
	bootstrap.Apply()

	// ---------- 2. 环境变量优先：覆盖命令行参数 ----------
	// 主配置固定 /etc/gopanel/config.toml：缺失时在此生成（版本 / 服务管理等
	// 子命令同样受益——装完即有配置，-install 打印的访问地址能取到 HTTPS 协议头）
	confFile := ensureMainConfig(resolveConfigFile(opts.Config))
	// 配置路径先固定为绝对路径：下面会按 install_dir 切换工作目录，相对路径
	// （如开发态 config/config.toml）必须在原目录下解析，否则会读到另一份配置。
	confFile = absoluteConfigPath(confFile)
	// 安装目录来自配置：提前锚定工作目录，任意目录启动都读写同一份 data/...
	prepareInstallDir(confFile)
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
	// 容器健康自愈：仅对显式开启策略的容器生效，默认关闭。
	containersvc.Svc.StartAutoHeal()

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
	// 每日应用源更新循环（首次同步在后台完成，失败只记日志不阻塞启动）
	storeSvc.StoreSvc.StartDailySync()
	// 应用版本 tag 每日同步（落库 store_app_tag）：安装向导读本地快照并展示
	// 「最后一次更新」，不必每次进页面都请求镜像站 / Git 平台
	storeSvc.StoreSvc.StartAppTagDailySync()

	// ---------- 5.1 补写升级审计记录（库就绪后执行） ----------
	// 应用升级记录（启动应用路径写库失败时补写）+ 看门狗自动回滚记录
	upgrade.RecordPendingApply()
	upgrade.RecordPendingWatchRollback()

	// ---------- 5.2 安装统计数据上报（默认开启，见 datashare_boot.go） ----------
	bootDataShare(cfg)

	// ---------- 5.5 后台自动检查更新（周期经 GOPANEL_UPGRADE_INTERVAL 配置，缺省 6h） ----------
	upgrade.UpgradeSvc.StartAutoCheck()
	// 闲时自动更新调度器（升级页可配置开关与检测窗口，默认 00:00-06:00 自动应用更新）
	upgrade.GlobalAutoApplyScheduler.Start()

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
