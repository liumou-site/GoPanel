// defaults.go 默认主配置生成（首次运行 / 首次安装时自动落盘）。
//
// 主配置固定在 /etc/gopanel/config.toml（见 EtcConfigFile）：无论是 install.sh
// 安装还是裸二进制 -install / 前台运行，配置文件缺失时都由程序在启动前按
// 同一份模板生成，保证「装完即有配置」与两种安装形态的默认值一致。
// 生成内容与 scripts/install.sh 的模板同源：HTTPS 默认开启、默认 sqlite、
// 数据文件写绝对路径（不受工作目录影响）。
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// defaultConfigTemplate 默认主配置模板（第一个 %s = 安装目录，%d = 监听端口，
// 第二个 %s = sqlite 数据文件路径）。
// 与 scripts/install.sh 生成的配置保持同源：HTTPS 默认开启、默认 sqlite、
// 安装目录与数据文件均写绝对路径（不受启动工作目录影响）。
const defaultConfigTemplate = `# GoPanel 主配置（首次运行自动生成；手工编辑后重启面板生效）
# 取值优先级：环境变量（GOPANEL_*）> 命令行参数 > 本文件 > 内置默认值
# 布尔开关显式写 false 才会关闭

# 应用安装目录（绝对路径）：所有 data/... 相对路径以此为基准，启动时自动
# 切换到该目录；留空则沿用启动时的当前工作目录
install_dir = "%s"

[server]
port = %d
# HTTPS 直出（默认开启）：首次启动自动生成自建 CA 并签发服务端证书，
# 证书源可在后台「系统设置 → HTTPS」切换；改 false 并重启即回 HTTP
tls_enable = true
# HTTPS 下会话 Cookie 仅经加密通道传输
cookie_secure = true

[db]
# 默认 sqlite，无需外部数据库；改 mysql / postgres 时补 user/password/host/database
type = "sqlite"
database = "%s"
prefix = ""
debug = false

[db.options]
charset = "utf8mb4"

[sys]
env = "prod"
`

// WriteDefaultConfig 配置文件缺失时按模板生成默认主配置（幂等：已存在不覆盖）。
// installDir 写入顶层 install_dir，sqliteFile 写入 [db].database；两者为空时分别
// 留空 / 用内置相对路径默认值——调用方一般传可执行文件真实所在目录与其下的
// data/gopanel.db 绝对路径，避免任意工作目录启动读错库文件与数据目录。
// 文件权限 0600：配置改用 mysql / postgres 时会写入数据库口令，不对外开放读。
func WriteDefaultConfig(path, sqliteFile, installDir string) error {
	if defaultConfigFileExists(path) {
		return nil
	}
	if dir := filepath.Dir(path); strings.Compare(dir, "") != 0 && strings.Compare(dir, ".") != 0 {
		if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- 配置目录需被服务账号与外部工具读取，保持 0755
			return fmt.Errorf("创建配置目录 %s 失败: %w", dir, err)
		}
	}
	if strings.Compare(sqliteFile, "") == 0 {
		sqliteFile = DefaultSQLiteFile
	}
	content := fmt.Sprintf(defaultConfigTemplate, installDir, DefaultPort, sqliteFile)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("写入默认配置 %s 失败: %w", path, err)
	}
	return nil
}

// defaultConfigFileExists 路径存在且为普通文件（默认配置生成的幂等判断用）
func defaultConfigFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil && !info.IsDir()
}
