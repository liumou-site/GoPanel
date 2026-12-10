// paths.go 命令行工具的配置文件定位与 SQLite 路径重锚。
//
// 与 internal/app/configfile.go 同一优先级，但**不做缺失时生成默认配置**：
// 命令行工具不应在未安装的机器上顺手写出 /etc/gopanel/config.toml。
package apikeycli

import (
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// resolveConfigFile 解析配置文件：GOPANEL_CONFIG > --config > 缺省探测。
// 与 internal/app 的同名逻辑保持同一优先级，但这里不做「缺失时生成默认配置」：
// 命令行工具不应在未安装的机器上顺手写出 /etc/gopanel/config.toml。
func resolveConfigFile(cliValue string) string {
	path := strings.TrimSpace(cliValue)
	if value := strings.TrimSpace(os.Getenv(config.EnvConfigFile)); strings.Compare(value, "") != 0 {
		path = value
	}
	if strings.Compare(path, "") == 0 {
		if fileExists(config.EtcConfigFile) {
			path = config.EtcConfigFile
		} else if fileExists(config.DefaultConfigFile) {
			path = config.DefaultConfigFile
		} else {
			path = config.EtcConfigFile
		}
	}
	if strings.Compare(filepath.Ext(path), "") == 0 {
		// #nosec G703 -- 路径来自命令行 / GOPANEL_CONFIG，操作者已持有本机权限；
		// 这里只判断「传的是不是目录」，不读取目录内容。
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			path = filepath.Join(path, filepath.Base(config.DefaultConfigFile))
		}
	}
	return path
}

// anchorSQLitePath 把相对 SQLite 路径重锚到配置里的安装目录（install_dir），
// 未配置时退回可执行文件所在目录，保证在任意 cwd 执行命令都读写服务同一个库。
func anchorSQLitePath(cfg *config.Config) {
	if cfg == nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(cfg.DB.Type)) {
	case "", "sqlite", "sqlite3":
	default:
		return
	}
	path := strings.TrimSpace(cfg.DB.Database)
	if strings.Compare(path, "") == 0 || filepath.IsAbs(path) {
		return
	}
	if fileExists(path) {
		return
	}
	dir := strings.TrimSpace(cfg.InstallDir)
	if strings.Compare(dir, "") == 0 || !filepath.IsAbs(dir) {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dir = filepath.Dir(exe)
	}
	cfg.DB.Database = filepath.Join(dir, path)
}

// fileExists 判断路径是否存在且为普通文件。
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil && !info.IsDir()
}
