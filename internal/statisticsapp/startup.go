// startup.go 统计端启动自检与启动日志。
//
// 容器部署里最典型的两个现象——「起来了但没有任何日志」「有日志但服务访问不了」——
// 都由这里的输出回答，排障时先看这三类日志：
//  1. 启动自检：版本 / 配置文件 / 端口 / 数据库 / 统计页资源来源，一次写全；
//  2. 监听就绪：服务真正开始接受连接后立刻输出监听地址与探活地址
//     （server.Run 改成「先绑定后 Serve」，绑定失败会带着原因报错）；
//  3. 分步耗时：数据库连接与迁移耗时，外部库连不上时这一段最费时间。
package statisticsapp

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// startupReport 启动自检报告：字段即「容器里先要看清的几件事」。
type startupReport struct {
	Version     string // 构建版本
	Commit      string // 构建提交
	ConfigFile  string // 实际解析到的配置文件路径
	ConfigFound bool   // 配置文件是否存在（false = 完全由环境变量驱动）
	Port        int    // 统计端监听端口
	DBSummary   string // 数据库摘要（类型 + 地址 / 文件）
	Assets      string // 统计页资源来源：embed / disk:<dir> / missing
}

// assetsSource 报告统计页资源的来源：磁盘产物优先（本地源码热更新），其次嵌入产物。
// 「缺产物」不是致命错误（接口照常可用），但必须在启动日志里点名，否则页面 404
// 会被误判成服务没起来。
func assetsSource(embedded fs.FS, dir string) string {
	if strings.Compare(dir, ``) != 0 {
		// #nosec G304 -- 目录来自编译期常量（frontend/statistics/dist），非外部输入
		if info, err := os.Stat(filepath.Join(dir, `index.html`)); err == nil && !info.IsDir() {
			return `disk:` + dir
		}
	}
	if embedded != nil {
		if _, err := fs.Stat(embedded, `index.html`); err == nil {
			return `embed`
		}
	}
	return `missing`
}

// startupConfigView 统计端生效配置快照：只保留启动排障需要的字段，
// 密码只输出长度，绝不打印明文或完整 DSN。
type startupConfigView struct {
	ConfigFile           string `json:"config_file"`
	ConfigExists         bool   `json:"config_exists"`
	DBType               string `json:"db_type"`
	DBHost               string `json:"db_host"`
	DBPort               string `json:"db_port"`
	DBDatabase           string `json:"db_database"`
	DBUser               string `json:"db_user"`
	DBPassword           string `json:"db_password"`
	DBPrefix             string `json:"db_prefix"`
	StatisticsPort       int    `json:"statistics_port"`
	StatisticsShare      bool   `json:"statistics_share"`
	StatisticsRemoteURL  string `json:"statistics_remote_url"`
	StatisticsCNBRepo    string `json:"statistics_cnb_repo"`
	StatisticsGitHubRepo string `json:"statistics_github_repo"`
	LogDir               string `json:"log_dir"`
	LogLevel             string `json:"log_level"`
	LogFileLevel         string `json:"log_file_level"`
	LogMaxSizeMB         int    `json:"log_max_size_mb"`
	LogOutput            string `json:"log_output"`
	SysEnv               string `json:"sys_env"`
}

// startupConfigViewOf 把 config.Config 的生效值转成可日志输出的快照。
// 环境变量覆盖已经由 config.Load 合并完成，这里看到的就是最终要用的值。
func startupConfigViewOf(cfg config.Config, status logger.ChainStatus) startupConfigView {
	host, port := cfg.DB.DSNHostPort()
	return startupConfigView{
		ConfigFile:           cfg.ConfigFile,
		ConfigExists:         cfg.ConfigFound,
		DBType:               cfg.DB.Type,
		DBHost:               host,
		DBPort:               port,
		DBDatabase:           cfg.DB.Database,
		DBUser:               cfg.DB.User,
		DBPassword:           config.MaskSecret(cfg.DB.Password),
		DBPrefix:             cfg.DB.Prefix,
		StatisticsPort:       cfg.Statistics.Port,
		StatisticsShare:      cfg.Statistics.Share,
		StatisticsRemoteURL:  cfg.Statistics.RemoteURL,
		StatisticsCNBRepo:    cfg.Statistics.CNBRepo,
		StatisticsGitHubRepo: cfg.Statistics.GitHubRepo,
		LogDir:               status.Dir,
		LogLevel:             logger.Level(),
		LogFileLevel:         logger.FileLevel(),
		LogMaxSizeMB:         logger.FileMaxSizeMB(),
		LogOutput:            status.Output,
		SysEnv:               cfg.Sys.Env,
	}
}

// logStartupConfig 输出最终生效配置（环境变量 + 配置文件合并后的值）。
// 只输出环境变量自检时，用户明明设置了 GOPANEL_DB_DATABASE 却只看到 (unset)，
// 无法判断是变量没传进来、还是被配置文件 / 默认值覆盖；这里给出最终值。
func logStartupConfig(cfg config.Config) {
	logger.DBInit(`统计端配置生效（已合并环境变量与配置文件，敏感值已脱敏）`,
		zap.Any(`config`, startupConfigViewOf(cfg, logger.Status())),
	)
}

// logStartupReport 输出启动自检（双写主日志与 db-init.log）。
func logStartupReport(r startupReport) {
	logStatus := logger.Status()
	logger.DBInit(`统计端启动自检`,
		zap.String(`version`, r.Version),
		zap.String(`commit`, r.Commit),
		zap.String(`config`, r.ConfigFile),
		zap.Bool(`config_exists`, r.ConfigFound),
		zap.Int(`port`, r.Port),
		zap.String(`db`, r.DBSummary),
		zap.String(`assets`, r.Assets),
		zap.String(`log_output`, logStatus.Output),
		zap.String(`log_dir`, logStatus.Dir),
		zap.String(`log_file`, logStatus.FilePath),
		zap.Bool(`log_file_active`, logStatus.FileReady),
	)
}

// logStartupEnv 输出统计端启动环境变量自检（未设置显式标记，敏感值脱敏）。
// 统计端容器排障时最常见的断点不是「配置写错」，而是「变量没传进来」；
// 把 unset 与脱敏后的实际值一次写全，才能和启动自检里的空字段对上。
func logStartupEnv() {
	snapshot := config.EnvSnapshot()
	vars := make(map[string]string, len(snapshot))
	for _, item := range snapshot {
		vars[item.Key] = item.Value
	}
	logger.DBInit(`统计端启动环境变量自检（仅原始环境变量；未设置显示 (unset)，敏感值已脱敏；最终生效值见上一条配置快照）`,
		zap.Any(`vars`, vars),
	)
}

// logDBReady 数据库连接 + 迁移完成（耗时写进日志：外部库不可达时最想知道的数字）。
func logDBReady(openCost, migrateCost time.Duration) {
	logger.Info(`数据库就绪`,
		zap.Duration(`open`, openCost.Round(time.Millisecond)),
		zap.Duration(`migrate`, migrateCost.Round(time.Millisecond)),
	)
}

// logServing 监听前的最后一条日志：把监听地址与探活地址写明白——
// 「服务访问不了」时先对这两项：进程是否真在监听、外部访问是否被防火墙拦截。
// 注意这里是「准备监听」：绑定结果由 server.Run 紧接着输出（失败会带原因报错）。
func logServing(port int) {
	logger.Info(`统计端准备监听`,
		zap.String(`addr`, fmt.Sprintf(`0.0.0.0:%d`, port)),
		zap.String(`healthz`, fmt.Sprintf(`http://127.0.0.1:%d/healthz`, port)),
		zap.String(`hint`, `监听全部网卡；外部能否访问取决于宿主机防火墙规则`),
	)
}
