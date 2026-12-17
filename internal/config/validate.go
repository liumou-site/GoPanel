// validate.go 配置校验与默认值补齐。
//
// 职责：类型归一化 → 连接字段兜底 → 端口兜底 → 访问管控条目校验。
// 不读环境变量（环境变量接线见 bindings.go）。
package config

import (
	"fmt"
	"net"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Validate 校验关键配置项并补齐可推断的默认值。
//
// 数据库类型不再要求必填：空值按 DefaultDBType（sqlite）处理，
// 既能被环境变量 GOPANEL_DB_TYPE 驱动，也支持无配置文件启动。
func (c *Config) Validate() error {
	if err := validateInstallDir(c); err != nil {
		return err
	}
	normalized, err := NormalizeDBType(c.DB.Type)
	if err != nil {
		return err
	}
	c.DB.Type = normalized
	c.DB.normalize()

	if c.Server.Port == 0 {
		c.Server.Port = DefaultPort
	}
	if err := validateTerminalAllowIPs(c.Terminal.AllowIPs); err != nil {
		return err
	}
	if err := validateDesktop(&c.Desktop); err != nil {
		return err
	}
	if err := validatePathGuardDirs(&c.PathGuard); err != nil {
		return err
	}
	return validateStatistics(&c.Statistics)
}

// validateInstallDir 校验并规范化应用安装目录：留空表示沿用进程当前工作目录
// （开发态 / 无配置文件形态）；显式配置必须是绝对路径——相对路径会随启动目录
// 漂移，与「任意目录启动效果一致」的目标相悖，故直接拒绝启动。
func validateInstallDir(c *Config) error {
	dir := strings.TrimSpace(c.InstallDir)
	if strings.Compare(dir, "") == 0 {
		c.InstallDir = ""
		return nil
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("install_dir 必须是绝对路径: %q", dir)
	}
	c.InstallDir = filepath.Clean(dir)
	return nil
}

// validateStatistics 补齐安装统计的默认值并校验上报地址。
//
// 端口只在统计端独立入口（cmd/statistics）里有意义，但两个入口共用同一份
// 配置结构，故一律补齐：显式写 0 / 负数视为未配置（回退默认端口）。
// 明确报错——两个监听抢同一端口时必有一个起不来，且报错会落在启动很久之后
// （端口已被占），此处 fail-fast 更好查。
func validateStatistics(st *Statistics) error {
	if st.Port <= 0 {
		st.Port = DefaultStatisticsPort
	}
	if st.Port == DefaultPort {
		return fmt.Errorf("statistics.port 不能与 server.port 相同（两者都需要独立监听）")
	}
	st.CNBRepo = strings.TrimSpace(st.CNBRepo)
	if strings.Compare(st.CNBRepo, ``) == 0 {
		st.CNBRepo = DefaultCNBRepo
	}
	st.GitHubRepo = strings.TrimSpace(st.GitHubRepo)
	if strings.Compare(st.GitHubRepo, ``) == 0 {
		st.GitHubRepo = DefaultGitHubRepo
	}
	st.RemoteURL = strings.TrimRight(strings.TrimSpace(st.RemoteURL), `/`)
	if strings.Compare(st.RemoteURL, ``) == 0 {
		return nil
	}
	parsed, err := url.Parse(st.RemoteURL)
	if err != nil || strings.Compare(parsed.Hostname(), ``) == 0 || (!strings.EqualFold(parsed.Scheme, `http`) && !strings.EqualFold(parsed.Scheme, `https`)) {
		return fmt.Errorf("statistics.remote_url 非法（应为 http(s):// 开头的统计端地址）: %q", st.RemoteURL)
	}
	return nil
}

// validateDesktop 校验远程桌面配置并补齐地址类默认值。
//
// 与终端白名单同口径 fail-fast：地址写错（少了端口、显示号写成 :0.0）时
// 直接拒绝启动，避免面板起到一半才在连接时暴露「连不上」。
func validateDesktop(d *Desktop) error {
	d.Display = strings.TrimSpace(d.Display)
	if strings.Compare(d.Display, ``) == 0 {
		d.Display = `:0`
	}
	if !validDesktopDisplay(d.Display) {
		return fmt.Errorf("desktop.display 条目 %q 非法（应为显示号，如 :0）", d.Display)
	}
	var err error
	if d.VNCAddr, err = normalizeDesktopAddr(d.VNCAddr, `127.0.0.1:5900`, `desktop.vnc_addr`); err != nil {
		return err
	}
	if d.GuacdAddr, err = normalizeDesktopAddr(d.GuacdAddr, `127.0.0.1:4822`, `desktop.guacd_addr`); err != nil {
		return err
	}
	// guacd 视角地址留空表示沿用 vnc_addr（老配置行为不变），因此只对
	// 「显式填了值」的情形做格式校验；空值不能走 normalizeDesktopAddr，
	// 那会把 fallback 写进配置，凭空多出第二份事实来源。
	if d.VNCAddrForGuacd = strings.TrimSpace(d.VNCAddrForGuacd); strings.Compare(d.VNCAddrForGuacd, ``) != 0 {
		if d.VNCAddrForGuacd, err = normalizeDesktopAddr(d.VNCAddrForGuacd, d.VNCAddr, `desktop.vnc_addr_for_guacd`); err != nil {
			return err
		}
	}
	d.VNCPassword = strings.TrimSpace(d.VNCPassword)
	return nil
}

// validDesktopDisplay 校验 X11 显示号写法（仅本机 :N 形式）。
func validDesktopDisplay(display string) bool {
	number := strings.TrimPrefix(display, `:`)
	if strings.Compare(number, display) == 0 || strings.Compare(number, ``) == 0 {
		return false
	}
	value, err := strconv.Atoi(number)
	return err == nil && value >= 0
}

// normalizeDesktopAddr 补齐默认地址并校验 host:port（端口范围 1–65535）。
func normalizeDesktopAddr(addr, fallback, key string) (string, error) {
	addr = strings.TrimSpace(addr)
	if strings.Compare(addr, ``) == 0 {
		addr = fallback
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || strings.Compare(strings.TrimSpace(host), ``) == 0 {
		return ``, fmt.Errorf("%s 条目 %q 非法（需 host:port，如 %s）", key, addr, fallback)
	}
	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return ``, fmt.Errorf("%s 端口 %q 非法（1–65535）", key, port)
	}
	return addr, nil
}

// validatePathGuardDirs 校验路径围栏追加白名单：必须是绝对路径，且不允许
// 等于文件系统根 —— 追加一项 "/" 等于把整个围栏作废，属于明显误配，直接拒绝
// 启动（与终端白名单同口径 fail-fast）。
func validatePathGuardDirs(pg *PathGuard) error {
	dirs := make([]string, 0, len(pg.Dirs))
	seen := make(map[string]bool, len(pg.Dirs))
	for _, item := range pg.Dirs {
		entry := strings.TrimSpace(item)
		if strings.Compare(entry, "") == 0 {
			return fmt.Errorf("pathguard.dirs 存在空条目，请删除多余逗号或补全目录")
		}
		if !strings.HasPrefix(entry, "/") {
			return fmt.Errorf("pathguard.dirs 条目 %q 不是绝对路径", item)
		}
		clean := path.Clean(entry)
		if strings.Compare(clean, "/") == 0 {
			return fmt.Errorf("pathguard.dirs 不允许配置为 %q（等于放开整个文件系统）", clean)
		}
		if seen[clean] {
			continue
		}
		seen[clean] = true
		dirs = append(dirs, clean)
	}
	pg.Dirs = dirs
	return nil
}

// validateTerminalAllowIPs 校验宿主机终端白名单条目（单 IP 或 CIDR 网段）。
//
// 白名单只能经 shell 修改配置文件（运行期热加载生效），条目非法时直接
// 拒绝启动（fail-fast）：带病运行会把「写错一条网段」放大成「整份白名单失效」。
func validateTerminalAllowIPs(entries []string) error {
	for _, item := range entries {
		entry := strings.TrimSpace(item)
		if strings.Compare(entry, "") == 0 {
			return fmt.Errorf("terminal.allow_ips 存在空条目，请删除多余逗号或补全 IP / 网段")
		}
		if strings.Contains(entry, "/") {
			if _, _, err := net.ParseCIDR(entry); err != nil {
				return fmt.Errorf("terminal.allow_ips 条目 %q 不是合法网段（CIDR 写法，如 10.0.0.0/8）", item)
			}
			continue
		}
		if net.ParseIP(entry) == nil {
			return fmt.Errorf("terminal.allow_ips 条目 %q 不是合法 IP 或网段（CIDR）", item)
		}
	}
	return nil
}
