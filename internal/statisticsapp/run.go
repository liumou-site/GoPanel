// Package statisticsapp 统计端独立运行入口。
//
// 统计端与面板从此是**两个入口、两个二进制**：
//   - 面板：仓库根 main.go（go build -o GoPanel .），管理端 + 全部业务接口；
//   - 统计端：cmd/statistics（go build -o GoPanel-statistics ./cmd/statistics），
//     只有公共统计页 + /api/statistics/*，没有登录、没有业务域。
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

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// assetsDir 统计站前端磁盘产物目录（存在时优先读取，本地源码运行热更新）。
const assetsDir = "frontend/statistics/dist"

// usageText 统计端入口帮助文本。
const usageText = `GoPanel 统计端（公共统计页 + /api/statistics/*）

用法：
  GoPanel-statistics                    # 配置文件默认 /etc/gopanel/config.toml，
                                        # 缺失时完全由环境变量驱动
  GoPanel-statistics -c=config/config.toml
  GOPANEL_CONFIG=config/config.toml GoPanel-statistics
  GoPanel-statistics -version

数据库与监听端口来自与面板相同的配置键：
  [db] type / host / port / user / password / database / file
  [statistics] port（默认 12396，环境变量 GOPANEL_STATISTICS_PORT）
`

// spaAssets 统计站 SPA 产物，由 cmd/statistics 注入（nil 时只提供接口）。
var spaAssets fs.FS

// SetAssets 注入统计站前端产物（cmd/statistics 传 frontend/statistics.Assets()）。
func SetAssets(assets fs.FS) {
	if assets != nil {
		spaAssets = assets
	}
}

// Run 解析入口参数并以统计端形态运行，进程退出码即返回值。
func Run() {
	os.Exit(run(os.Args[1:]))
}

// run 统计端启动流程：参数 → 日志 → 配置 → 数据库 → HTTP 服务。
func run(args []string) int {
	if hasExactArg(args, `-h`, `--help`, `help`) {
		_, _ = fmt.Fprint(os.Stdout, usageText)
		return 0
	}
	if hasExactArg(args, `-version`, `--version`) || envTruthy(config.EnvVersion) {
		_, _ = fmt.Fprintln(os.Stdout, bootstrap.Version())
		return 0
	}

	// 构建期信息（版本 / 发行包 / 提交）供日志与 -version 使用
	bootstrap.Apply()

	// 日志先于配置初始化：配置读取失败也要能在容器输出里看到原因
	logger.Init()
	defer logger.Sync()
	defer logger.SyncDBInit()
	defer logger.CloseDBInit()

	confFile := resolveConfigFile(cliConfigPath(args))
	cfg, err := config.Load(confFile)
	if err != nil {
		logger.DBInitError(`加载统计端配置失败`,
			zap.String(`config`, confFile),
			zap.Error(err),
			zap.String(`hint`, "检查配置文件语法与 db.type 取值（sqlite / mysql / mariadb / postgres），"+
				"或改用环境变量 GOPANEL_DB_TYPE 等配置"),
		)
		return 1
	}
	applyLogConfig(cfg.Log)
	ensureSQLiteDir(cfg.DB)

	info := bootstrap.Snapshot()
	logger.DBInit(`统计端启动自检`,
		zap.String(`version`, info.Version),
		zap.String(`commit`, info.Commit),
		zap.String(`config`, cfg.ConfigFile),
		zap.Bool(`config_exists`, cfg.ConfigFound),
		zap.Int(`port`, cfg.Statistics.Port),
		zap.String(`db`, cfg.DB.Summary()),
	)

	db, err := store.Open(cfg.DB)
	if err != nil {
		logger.DBInitError(`连接数据库失败`, zap.Error(err))
		return 1
	}
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		logger.DBInitError(`数据库迁移失败`, zap.Error(err))
		return 1
	}

	logger.Info(`以统计端形态启动（公共统计页 + /api/statistics/*）`,
		zap.Int(`port`, cfg.Statistics.Port))
	if spaAssets == nil {
		logger.Warn(`统计前端产物未注入：只提供接口，公共统计页返回 404`)
	}

	engine := server.NewStatisticsSite(server.StatisticsSiteOptions{
		Assets:    spaAssets,
		AssetsDir: assetsDir,
	})
	if err := server.Run(&server.Server{Engine: engine}, fmt.Sprintf(`:%d`, cfg.Statistics.Port), nil); err != nil {
		logger.Error(`统计端服务退出异常`, zap.Error(err))
		return 1
	}
	return 0
}

// cliConfigPath 从命令行读取 -c= / -config= 的配置文件路径。
//
// 与面板入口同口径：只接受 `=` 形式，空格分隔写法忽略（避免旧编排里的
// `-c config/config.yaml` 被误当作有效路径）。
func cliConfigPath(args []string) string {
	for _, arg := range args {
		for _, prefix := range []string{`-c=`, `-config=`} {
			if strings.HasPrefix(arg, prefix) {
				return strings.TrimSpace(strings.TrimPrefix(arg, prefix))
			}
		}
	}
	return ""
}

// resolveConfigFile 解析配置文件路径：GOPANEL_CONFIG 优先，其次命令行参数，
// 最后按存在性选 /etc/gopanel/config.toml 或工作目录 config/config.toml。
func resolveConfigFile(cliValue string) string {
	path := strings.TrimSpace(cliValue)
	if value := strings.TrimSpace(os.Getenv(config.EnvConfigFile)); value != `` {
		path = value
	}
	if path == `` {
		switch {
		case fileExists(config.EtcConfigFile):
			path = config.EtcConfigFile
		case fileExists(config.DefaultConfigFile):
			path = config.DefaultConfigFile
		default:
			path = config.EtcConfigFile
		}
	}
	if filepath.Ext(path) == `` {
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
	if os.Getenv(logger.EnvLogDir) == `` && cfg.Dir != `` {
		logger.SetLogDir(cfg.Dir)
	}
	if os.Getenv(logger.EnvLogLevel) == `` && cfg.Level != `` {
		logger.SetLevel(cfg.Level)
	}
	if os.Getenv(logger.EnvLogFileLevel) == `` && cfg.FileLevel != `` {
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
	if err != nil || driver != config.DriverSQLite {
		return
	}
	dir := filepath.Dir(strings.TrimSpace(cfg.Database))
	if dir == `` || dir == `.` {
		return
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		logger.Warn(`SQLite 数据目录创建失败（交由数据库初始化报错）`,
			zap.String(`dir`, dir), zap.Error(err))
	}
}

// hasExactArg 判断参数列表中是否存在某个精确匹配的开关。
func hasExactArg(args []string, names ...string) bool {
	for _, arg := range args {
		for _, name := range names {
			if arg == name {
				return true
			}
		}
	}
	return false
}

// envTruthy 解析布尔型环境变量（1/true/yes/on）。
func envTruthy(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case `1`, `true`, `yes`, `on`:
		return true
	default:
		return false
	}
}
