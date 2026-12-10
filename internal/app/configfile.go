// configfile.go 配置文件路径解析与 SQLite 相对路径重锚。
//
// 从 cli.go 独立成文件的原因：cli.go 触及 .gvt 门禁的单文件 300 行上限，
// 而这一段是「配置文件到底读哪儿、库文件到底 open 哪儿」的自成一体的主题——
// 配置路径只依赖环境变量与命令行值，SQLite 重锚只依赖可执行文件位置，
// 与命令行语法解析（cli.go 的 parseArgs）无关，拆开后各自都留有余量。
//
// 这两件事的共性：都在「systemd / 手工 cd 到别的目录」这类
// 工作目录不可信的场景下决定程序读写哪份文件，是
// 「配置不生效」「数据看起来丢了」类问题的第一现场。
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// resolveConfigFile 解析最终使用的配置文件路径：环境变量优先，其次命令行参数。
// GOPANEL_CONFIG 直接给出文件路径；
// 传目录（如 `-c config`）时自动补默认文件名，避免把目录当文件读取。
// 显式路径都未给出时按「存在性」选择缺省配置源：
// /etc/gopanel/config.toml 优先，安装目录 config/config.toml 回退
// （/etc 不可写的安装形态与开发态）；两者都不存在时仍指向
// /etc/gopanel/config.toml（安装脚本生成配置的目标位置）。
func resolveConfigFile(cliValue string) string {
	path := strings.TrimSpace(cliValue)

	if value := firstEnv(config.EnvConfigFile); strings.Compare(value, "") != 0 {
		path = value
	}

	if strings.Compare(path, "") == 0 {
		path = pickDefaultConfigFile(configExistsProbe)
	}
	if strings.Compare(filepath.Ext(path), "") == 0 {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			path = filepath.Join(path, filepath.Base(config.DefaultConfigFile))
		}
	}
	return path
}

// configExistsProbe 缺省配置源探测（包级变量供单测注入，避免用例依赖真机文件系统）
var configExistsProbe = configFileExists

// pickDefaultConfigFile 在未显式指定配置时选择缺省配置源：
// /etc/gopanel/config.toml 存在 → 用它；安装目录相对路径存在 → 回退；
// 都不存在 → 指向 /etc/gopanel/config.toml（缺省目标位置）。
func pickDefaultConfigFile(exists func(string) bool) string {
	if exists(config.EtcConfigFile) {
		return config.EtcConfigFile
	}
	if exists(config.DefaultConfigFile) {
		return config.DefaultConfigFile
	}
	return config.EtcConfigFile
}

// configFileExists 判断路径是否存在且为普通文件（缺省配置源探测用）
func configFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil && !info.IsDir()
}

// defaultConfigWriteProbe 默认配置文件写入探测（包级变量供单测注入）
var defaultConfigWriteProbe = config.WriteDefaultConfig

// ensureMainConfig 配置文件缺失时生成默认主配置（幂等），返回实际应加载的路径。
//
// 主配置固定在 /etc/gopanel/config.toml：缺省解析落到该路径而文件不存在时，
// 启动前按默认模板自动生成（与 install.sh 生成内容同源：HTTPS 默认开启、
// 默认 sqlite，数据文件写安装目录绝对路径）。该目录不可创建（/etc 只读、
// 非 root）时回退安装目录相对路径 config/config.toml，仍失败则维持原路径，
// 由 Load 按环境变量驱动继续（与「无配置文件形态」一致）。
func ensureMainConfig(path string) string {
	if configExistsProbe(path) {
		return path
	}
	if err := writeDefaultConfigFor(path); err == nil {
		_, _ = fmt.Fprintf(os.Stdout, "已生成默认配置文件：%s（HTTPS 默认开启；编辑后重启面板生效）\n", path)
		return path
	}
	if strings.Compare(path, config.EtcConfigFile) == 0 {
		if err := writeDefaultConfigFor(config.DefaultConfigFile); err == nil {
			_, _ = fmt.Fprintf(os.Stdout, "%s 不可写，已生成默认配置文件：%s\n",
				config.EtcConfigFile, config.DefaultConfigFile)
			return config.DefaultConfigFile
		}
	}
	return path
}

// writeDefaultConfigFor 组装安装目录与 sqlite 绝对路径后生成默认配置。
// 两者都取「可执行文件真实所在目录」（软链解析后的安装目录）：install_dir 让
// 任意工作目录启动都切到同一处，数据文件写其下的 data/gopanel.db；运行期数据
// 目录一并就位（store 层建库依赖目录存在）。
func writeDefaultConfigFor(path string) error {
	dir := executableDirProbe()
	sqliteFile := ""
	if strings.Compare(dir, "") != 0 {
		sqliteFile = filepath.Join(dir, `data`, `gopanel.db`)
		if err := os.MkdirAll(filepath.Dir(sqliteFile), 0o755); err != nil { // #nosec G301 -- 数据目录沿用安装约定 0755，服务账号需可读写
			// 数据目录创建失败不阻断配置生成：路径留空时按内置相对默认值写入
			sqliteFile = ""
		}
	}
	return defaultConfigWriteProbe(path, sqliteFile, dir)
}

// executableDirProbe 可执行文件真实所在目录探测（软链解析后，即安装目录；
// 包级变量供单测注入，避免用例依赖真机路径）
var executableDirProbe = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe)
}

// absoluteConfigPath 把配置文件路径固定为绝对路径：启动期会切到安装目录，
// 相对路径必须先按原工作目录解析，否则 chdir 之后会指向另一份配置文件。
func absoluteConfigPath(path string) string {
	if strings.Compare(path, "") == 0 || filepath.IsAbs(path) {
		return path
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

// prepareInstallDir 在日志 / 数据库 / 排障命令之前加载配置并锚定安装目录。
// 配置加载失败时不切换，交给后续 applyStartupConfig 按原有路径输出完整错误
// 与自检信息（此时日志链路已就绪）。
func prepareInstallDir(confFile string) {
	cfg, err := config.Load(confFile)
	if err != nil {
		return
	}
	if err := applyInstallDir(cfg); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
	}
}

// applyInstallDir 按配置的安装目录锚定进程：切换到该目录，并注入给
// util.PanelWorkDir，使 TLS 证书、compose、文件管理边界等按安装目录定位。
// 代码中大量 data/... 相对路径（日志、密钥、SSL、上传等）也因 chdir 落到同一处，
// 从任意目录启动都得到一致效果。
//
// 配置未写 install_dir 时保持原有 cwd 语义（开发态 / 无配置文件形态）；
// 路径非法或目录不存在时不切换，错误由调用方输出，避免带病运行。
func applyInstallDir(cfg *config.Config) error {
	dir := ""
	if cfg != nil {
		dir = strings.TrimSpace(cfg.InstallDir)
	}
	if strings.Compare(dir, "") == 0 {
		util.SetPanelWorkDir("")
		return nil
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("install_dir 必须是绝对路径: %q", dir)
	}
	dir = filepath.Clean(dir)
	if err := os.Chdir(dir); err != nil {
		return fmt.Errorf("切换到安装目录 %s 失败: %w", dir, err)
	}
	util.SetPanelWorkDir(dir)
	return nil
}

// anchorSQLitePath 排障命令（-se / -sr / -rp）的 SQLite 相对路径重锚，使命令
// 在任意工作目录下都读写服务正在使用的同一个库。
//
// 配置里的 sqlite 路径是相对路径（install.sh 生成的 /etc/gopanel/config.toml
// 写 file = "data/gopanel.db"，语义相对**安装目录**——服务模式由 systemd 的
// WorkingDirectory 保证）。排障命令常在任意目录执行（如 cd /var/log/gopanel
// 后排查），相对路径会解析到错误位置，SQLite 报
// 「unable to open database file: out of memory (14)」（SQLITE_CANTOPEN）。
//
// 规则：绝对路径 / 当前目录下已存在 → 维持原样（开发态、已 cd 到安装目录）；
// 否则优先按配置里的 install_dir 重锚，未配置时再退到「可执行文件真实所在目录」
// （软链解析后的安装目录），避免向当前目录散落一个新的空库文件（会被误判为「数据丢了」）。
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
	if _, err := os.Stat(path); err == nil {
		return
	}
	dir := strings.TrimSpace(cfg.InstallDir)
	if strings.Compare(dir, "") == 0 || !filepath.IsAbs(dir) {
		dir = executableDirProbe()
	}
	if strings.Compare(dir, "") == 0 {
		return
	}
	cfg.DB.Database = filepath.Join(dir, path)
}
