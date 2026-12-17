// Package statisticsapp 统计端启动编排。
//
// 统计端与面板从此是**两个入口、两个二进制**：
//   - 面板：仓库根 main.go（go build -o GoPanel .），管理端 + 全部业务接口；
//   - 统计端：cmd/statistics（go build -o GoPanel-statistics ./cmd/statistics），
//     只有公共统计页 + /api/statistics/*，没有登录、没有业务域。
//
// 传参解析在各自入口 main.go（入口 = 传参 + 调用内部包启动编排）：
// 面板在仓库根 main.go / cli_flags.go，统计端在 cmd/statistics/main.go；
// 本包只接收入口解析好的 Options 做启动编排。
//
// 本包刻意不导入 internal/app：统计端启动不再经过面板的命令行分支、访问管控、
// 任务中心与商店装配，配置仍共用同一套 config 结构（[db] / [statistics] 段）。
package statisticsapp

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/server"
	statsvc "cnb.cool/liumou178/GoPanel/internal/service/statistics"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// assetsDir 统计站前端磁盘产物目录（存在时优先读取，本地源码运行热更新）。
const assetsDir = "frontend/statistics/dist"

// Options 统计端启动选项：入口 cmd/statistics/main.go 传参解析的结果载体
// （帮助 / 版本分支在入口处理，本包只做启动编排）。
type Options struct {
	// ConfigPath 配置文件路径（-c / -config，缺省走 resolveConfigFile 的
	// 「GOPANEL_CONFIG > /etc/gopanel > 工作目录 config/」链路）
	ConfigPath string
}

// spaAssets 统计站 SPA 产物，由 cmd/statistics 注入（nil 时只提供接口）。
var spaAssets fs.FS

// serveHTTP 启动 HTTP 服务（单测替换为立即返回的实现：不打端口、不等信号）。
// 生产路径恒为 server.Run —— 先绑定后 Serve，绑定失败会带原因写日志。
var serveHTTP = func(engine *gin.Engine, addr string) error {
	return server.Run(&server.Server{Engine: engine}, addr, nil)
}

// startRepoCollector 启动仓库收藏 / Fork 指标后台采集（单测替换为 no-op，避免访问外网）。
var startRepoCollector = func(svc *statsvc.Service) func() {
	return statsvc.NewRepoCollector(svc).Start()
}

// SetAssets 注入统计站前端产物（cmd/statistics 传 frontend/statistics.Assets()）。
func SetAssets(assets fs.FS) {
	if assets != nil {
		spaAssets = assets
	}
}

// Run 以统计端形态运行，进程退出码即返回值。
// 参数解析在入口 cmd/statistics/main.go（传参是入口 main.go 的职责）。
func Run(opts Options) {
	os.Exit(run(opts))
}

// dbFailureHint 按实际数据库类型生成排查提示。
//
// 以前这里是一段写死同时提到 sqlite 和外部库的文案：PostgreSQL 用户看到
// 「sqlite 检查 …」会误以为自己连错库。数据库类型已经在 cfg.DB.Type 里
// 归一化，直接按类型给出对应提示。
func dbFailureHint(dbType string) string {
	switch dbType {
	case config.DriverSQLite:
		return `sqlite 检查 GOPANEL_DB_DATABASE 指向的数据文件目录是否可写`
	case config.DriverPostgres:
		return `postgres 检查 host / port / 库名 / 用户 / 密码 / 网络与 GOPANEL_DB_RETRY；库名为空时设置 GOPANEL_DB_DATABASE（如 gopanel_statistics）`
	case config.DriverMySQL:
		return `mysql 检查 host / port / 库名 / 用户 / 密码 / 网络与 GOPANEL_DB_RETRY；库名为空时设置 GOPANEL_DB_DATABASE`
	default:
		return `检查 host / port / 库名 / 网络与 GOPANEL_DB_RETRY`
	}
}

// run 统计端启动流程：日志 → 配置 → 数据库 → HTTP 服务。
func run(opts Options) int {
	// 构建期信息（版本 / 发行包 / 提交）供日志与启动报告使用
	bootstrap.Apply()

	// 日志先于配置初始化：配置读取失败也要能在容器输出里看到原因
	logger.Init()
	defer logger.Sync()
	defer logger.SyncDBInit()
	defer logger.CloseDBInit()

	confFile := resolveConfigFile(opts.ConfigPath)
	cfg, err := config.Load(confFile)
	if err != nil {
		logger.DBInitError(`加载统计端配置失败`,
			zap.String(`config`, confFile),
			zap.Error(err),
			zap.String(`hint`, "检查配置文件语法与 db.type 取值（sqlite / mysql / mariadb / postgres），"+
				"或改用环境变量 GOPANEL_DB_TYPE 等配置"),
		)
		logStartupEnv()
		return 1
	}
	applyLogConfig(cfg.Log)
	ensureSQLiteDir(cfg.DB)

	info := bootstrap.Snapshot()
	logStartupReport(startupReport{
		Version:     info.Version,
		Commit:      info.Commit,
		ConfigFile:  cfg.ConfigFile,
		ConfigFound: cfg.ConfigFound,
		Port:        cfg.Statistics.Port,
		DBSummary:   cfg.DB.Summary(),
		Assets:      assetsSource(spaAssets, assetsDir),
	})

	logStartupConfig(*cfg)

	openAt := time.Now()
	db, err := store.Open(cfg.DB)
	if err != nil {
		logger.DBInitError(`连接数据库失败`, zap.String(`db`, cfg.DB.Summary()), zap.Error(err),
			zap.String(`hint`, dbFailureHint(cfg.DB.Type)))
		logStartupEnv()
		return 1
	}
	store.SetDefault(db)
	migrateAt := time.Now()
	if err := store.Migrate(db); err != nil {
		logger.DBInitError(`数据库迁移失败`, zap.String(`db`, cfg.DB.Summary()), zap.Error(err))
		return 1
	}
	logDBReady(migrateAt.Sub(openAt), time.Since(migrateAt))

	logger.Info(`以统计端形态启动（公共统计页 + /api/statistics/*）`,
		zap.Int(`port`, cfg.Statistics.Port))

	statsSvc := statsvc.NewWithRepos(cfg.Statistics.CNBRepo, cfg.Statistics.GitHubRepo)
	stopCollector := startRepoCollector(statsSvc)
	defer stopCollector()
	engine := server.NewStatisticsSite(server.StatisticsSiteOptions{
		Assets:    spaAssets,
		AssetsDir: assetsDir,
		Service:   statsSvc,
	})
	logServing(cfg.Statistics.Port)
	if err := serveHTTP(engine, fmt.Sprintf(`:%d`, cfg.Statistics.Port)); err != nil {
		logger.Error(`统计端服务退出异常`, zap.Error(err))
		return 1
	}
	logger.Info(`统计端已退出（HTTP 服务正常关闭）`)
	return 0
}

// resolveConfigFile 解析配置文件路径：GOPANEL_CONFIG 优先，其次入口 main.go
// 解析出的命令行参数，最后按存在性选 /etc/gopanel/config.toml 或工作目录 config/config.toml。
func resolveConfigFile(cliValue string) string {
	path := strings.TrimSpace(cliValue)
	if value := strings.TrimSpace(os.Getenv(config.EnvConfigFile)); strings.Compare(value, ``) != 0 {
		path = value
	}
	if strings.Compare(path, ``) == 0 {
		switch {
		case fileExists(config.EtcConfigFile):
			path = config.EtcConfigFile
		case fileExists(config.DefaultConfigFile):
			path = config.DefaultConfigFile
		default:
			path = config.EtcConfigFile
		}
	}
	if strings.Compare(filepath.Ext(path), ``) == 0 {
		// #nosec G703 -- 配置文件路径来自运维显式指定的 CLI 参数 / GOPANEL_CONFIG，
		// 不是外部请求可控输入；这里按设计允许指向任意目录下的配置文件。
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			path = filepath.Join(path, filepath.Base(config.DefaultConfigFile))
		}
	}
	return path
}

// fileExists 判断路径是否为普通文件。
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil && !info.IsDir()
}

// applyLogConfig 应用配置文件 [log] 段（环境变量优先，与面板入口同口径）。
func applyLogConfig(cfg config.LogConfig) {
	if strings.Compare(os.Getenv(logger.EnvLogDir), ``) == 0 && strings.Compare(cfg.Dir, ``) != 0 {
		logger.SetLogDir(cfg.Dir)
	}
	if strings.Compare(os.Getenv(logger.EnvLogLevel), ``) == 0 && strings.Compare(cfg.Level, ``) != 0 {
		logger.SetLevel(cfg.Level)
	}
	if strings.Compare(os.Getenv(logger.EnvLogFileLevel), ``) == 0 && strings.Compare(cfg.FileLevel, ``) != 0 {
		logger.SetFileLevel(cfg.FileLevel)
	}
	if cfg.MaxSizeMB > 0 {
		logger.SetFileMaxSizeMB(cfg.MaxSizeMB)
	}
	logger.Reload()
}

// ensureSQLiteDir 为 SQLite 数据文件补齐父目录。
// 容器里工作目录是 /app/data，默认相对路径 data/gopanel.db 的父目录
// 不一定存在；显式绝对路径（编排里用 /app/data/gopanel.db）同样受益。
func ensureSQLiteDir(cfg config.DB) {
	driver, err := config.NormalizeDBType(cfg.Type)
	if err != nil || strings.Compare(driver, config.DriverSQLite) != 0 {
		return
	}
	dir := filepath.Dir(strings.TrimSpace(cfg.Database))
	if strings.Compare(dir, ``) == 0 || strings.Compare(dir, `.`) == 0 {
		return
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		logger.Warn(`SQLite 数据目录创建失败（交由数据库初始化报错）`,
			zap.String(`dir`, dir), zap.Error(err))
	}
}

// hasExactArg / envTruthy / usageText 已随传参解析上移到入口
// cmd/statistics/main.go（传参是入口 main.go 的职责）。
