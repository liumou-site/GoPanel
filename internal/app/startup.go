// startup.go 启动自检日志。
//
// 两条自检日志（`服务启动自检` + `启动环境变量自检`）走 DBInit 通道：
// 既进终端，也写入 db-init.log（与主日志同目录，默认 /var/log/gopanel，每次启动覆盖）。
// 排障时只读这一个文件就能确认「最终生效的数据库类型 / 主机 / 库名」
// 与「全部环境变量取值」，是「配置不生效」类问题的第一排障入口（Issue #113）。
package app

import (
	"fmt"
	"os"
	"runtime"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
)

// logStartupConfig 输出启动配置摘要（脱敏）：版本、配置文件、端口、数据库连接、运行模式。
// 与 logStartupSnapshot 一起构成「服务启动自检」，首启时第一屏即可判断配置是否符合预期。
// 这是主日志初始化后的第一条自检日志：版本与运行平台随这一条输出，
// 排障时确认「跑的是哪个版本、什么平台」只看首行即可。
func logStartupConfig(cfg *config.Config) {
	info := bootstrap.Snapshot()
	logStatus := logger.Status()
	logger.DBInit("服务启动自检",
		zap.String("version", info.Version),
		zap.String("package", info.Package),
		zap.String("commit", info.Commit),
		zap.String("build_time", info.BuildTime),
		zap.String("goos", runtime.GOOS),
		zap.String("goarch", runtime.GOARCH),
		zap.String("config", cfg.ConfigFile),
		zap.Bool("config_exists", cfg.ConfigFound),
		zap.String("config_hint", configHint(cfg.ConfigFound)),
		zap.String("addr", fmt.Sprintf(":%d", cfg.Server.Port)),
		zap.String("db", cfg.DB.Summary()),
		zap.String("env", cfg.Sys.Env),
		zap.String("log_output", logStatus.Output),
		zap.String("log_dir", logStatus.Dir),
		zap.String("log_file", logStatus.FilePath),
		zap.Bool("log_file_active", logStatus.FileReady),
		zap.Int("log_max_size_mb", logger.FileMaxSizeMB()),
	)
}

// configHint 针对配置文件缺失场景给出可操作提示（默认模板生成失败时的兜底说明）。
func configHint(found bool) string {
	if found {
		return "配置文件已加载，环境变量仍可覆盖其中同名键"
	}
	return "配置文件缺失（默认生成失败），全部配置来自环境变量；主配置为 " +
		config.EtcConfigFile + "，也可设置 GOPANEL_CONFIG 指定路径"
}

// logStartupSnapshot 输出启动相关环境变量的自检快照（敏感值脱敏）。
// 仅列出参与启动的变量，未设置的显式标记 (unset)——
// 用于快速区分「变量没设置」与「设置了但优先级 / 键名不对」。
func logStartupSnapshot() {
	logger.DBInit("启动环境变量自检（未设置的显示 (unset)，敏感值已脱敏）",
		zap.Any("vars", envMap()))
}

// envMap 把环境变量快照转成 map，便于在单个 JSON 字段内聚合展示（避免日志行过长）。
func envMap() map[string]string {
	snapshot := config.EnvSnapshot()
	out := make(map[string]string, len(snapshot))
	for _, item := range snapshot {
		out[item.Key] = item.Value
	}
	return out
}

// logSetupEntryHint 首次部署的向导入口提示：未初始化时在控制台直接给出
// 向导地址。部分设备「装完进不了引导页」常常只是打开了错误地址（多网卡
// 记错 IP / 端口与实际监听不符 / 反代残留旧端口），控制台一眼可辨；
// 若地址正确仍打不开，再沿防火墙 / 安全入口的日志线索往下查。
// 初始化状态查询失败也留痕——它会让安装向导的接口表现异常。
func logSetupEntryHint() {
	installed, err := user.New().AnyExists()
	switch {
	case err != nil:
		logger.DBInitError(`查询初始化状态失败（安装向导可能不可用）`, zap.Error(err))
	case installed:
		logger.DBInit(`面板已初始化，跳过安装向导提示`)
	default:
		logger.DBInit(`面板尚未初始化，等待安装向导创建管理员`)
		_, _ = fmt.Fprintln(os.Stdout, `面板尚未完成初始化：请用浏览器打开以下地址进入安装向导`)
		printAccessURLs(os.Stdout)
	}
}
