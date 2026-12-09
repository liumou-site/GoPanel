// validate.go 守护自定义配置的严格校验。
//
// 自定义值必须「符合实际」，否则守护会空转或作用在错误对象上：
//   - SSH 服务名：名称合法且目标 systemd 单元真实存在 —— 监控周期按该名做
//     状态检查与抢救重启（见 loop.go），名字错则每次恢复都会失败；
//   - SSH 配置源目录：必须是守护库能正确处理的形态之一，并用 sshd -t 校验
//     配置语法，否则守护可能把好配置判成坏配置并反复「恢复」。
//
// 源目录形态判定（依据库实现）：
//  1. 编译安装前缀：含 bin/ssh、sbin/sshd、etc/ssh_config、etc/sshd_config
//     —— 库走编译安装模式，备份（CheckAndCopyBackup）与恢复（RestoreSSH）
//     全流程使用该目录，手动值真正生效；
//  2. 配置目录形态且等价于 /etc/ssh —— 库走默认安装模式，但该模式备份源被
//     固定为 /etc/ssh（库 BakDefault.go），仅当目录就是 /etc/ssh 时才与恢复
//     目标一致。其他配置目录一律拒绝，避免备份源与恢复目标错配。
package sshguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// ErrInvalidConfig 自定义 SSH 服务或配置源目录未通过校验（handler 映射为 400）
var ErrInvalidConfig = errors.New(`自定义 SSH 服务或配置源目录校验未通过`)

// maxServiceNameLen systemd 单元名长度上限
const maxServiceNameLen = 64

// serviceNamePattern 合法 systemd 单元名（不含 .service 后缀）
var serviceNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.@:+-]+$`)

// unitSearchDirs systemd 单元文件搜索目录（与 sshmanager 探测口径一致）
var unitSearchDirs = []string{
	`/etc/systemd/system`,
	`/run/systemd/system`,
	`/usr/local/lib/systemd/system`,
	`/lib/systemd/system`,
	`/usr/lib/systemd/system`,
}

// sshdBinCandidates sshd 可执行文件候选路径（校验配置语法用）
var sshdBinCandidates = []string{`/usr/sbin/sshd`, `/usr/bin/sshd`, `/sbin/sshd`, `/bin/sshd`}

// installPrefixFiles 编译安装前缀必须齐备的文件（与库 isSSHInstallationDir 口径一致）
var installPrefixFiles = []string{`bin/ssh`, `sbin/sshd`, `etc/ssh_config`, `etc/sshd_config`}

// 外部命令与路径的注入点：守护只在 Linux root 环境可用，校验逻辑需可离线测试。
var (
	// lookupCommand 查找可执行文件（默认走 PATH 探测）
	lookupCommand = gcsexec.LookPath
	// runCommand 执行命令并返回合并输出与错误
	runCommand = func(name string, args ...string) (string, error) {
		res := gcsexec.Run(10, name, args...)
		return res.Output, res.Err
	}
	// validateRoot 测试注入：校验涉及的绝对路径重定向到临时目录
	validateRoot string
)

// ---- 目标环境路径工具（POSIX 口径）----
//
// 守护只在 Linux 运行，配置里的路径都是 POSIX 绝对路径；而 filepath.IsAbs /
// filepath.Clean 在 Windows 上会把 /etc/ssh 判成相对路径或改成反斜杠形式，
// 故这里统一按 POSIX 语义处理，只在真正访问文件系统时转成 OS 路径。

// isAbsPath 目标环境的绝对路径判定（以 / 开头）。
func isAbsPath(path string) bool {
	return strings.HasPrefix(path, `/`)
}

// cleanPath 目标环境路径归一：统一分隔符、去重复斜杠与结尾斜杠。
func cleanPath(path string) string {
	path = filepath.ToSlash(strings.TrimSpace(path))
	for strings.Contains(path, `//`) {
		path = strings.ReplaceAll(path, `//`, `/`)
	}
	if len(path) > 1 {
		path = strings.TrimRight(path, `/`)
	}
	return path
}

// joinPath 目标环境路径拼接（POSIX 口径）。
func joinPath(elem ...string) string {
	return cleanPath(strings.Join(elem, `/`))
}

// dirOf 目标环境路径的父目录（POSIX 口径，等价 filepath.Dir 但不受平台影响）。
func dirOf(path string) string {
	path = cleanPath(path)
	if idx := strings.LastIndex(path, `/`); idx > 0 {
		return path[:idx]
	}
	return `/`
}

// vPath 把「目标环境绝对路径」映射为当前进程可访问的路径（测试重定向）。
func vPath(path string) string {
	if strings.Compare(validateRoot, ``) == 0 || !isAbsPath(path) {
		return path
	}
	return filepath.Join(validateRoot, filepath.FromSlash(strings.TrimPrefix(cleanPath(path), `/`)))
}

// NormalizeServiceName 归一化 SSH 服务名：去首尾空白与 .service 后缀。
func NormalizeServiceName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, `.service`)
	return strings.TrimSpace(name)
}

// ValidateCustom 严格校验自定义服务名与配置源目录（值为空表示按环境自动探测，直接放行）。
func ValidateCustom(service, sourceDir string) error {
	if err := ValidateService(service); err != nil {
		return err
	}
	return ValidateSourceDir(sourceDir)
}

// ValidateService 校验自定义 SSH 服务名：格式合法且 systemd 单元真实存在。
func ValidateService(name string) error {
	name = NormalizeServiceName(name)
	if strings.Compare(name, ``) == 0 {
		return nil
	}
	if len(name) > maxServiceNameLen || !serviceNamePattern.MatchString(name) {
		return fmt.Errorf(`%w: 服务名 %q 不合法（仅允许字母、数字与 _ . @ : + -，长度不超过 %d）`,
			ErrInvalidConfig, name, maxServiceNameLen)
	}
	if serviceUnitExists(name) {
		return nil
	}
	return fmt.Errorf(`%w: 系统中不存在服务 %s.service，请确认服务名（systemd 单元名）正确`,
		ErrInvalidConfig, name)
}

// ValidateSourceDir 校验自定义 SSH 配置源目录（空值直接放行）。
func ValidateSourceDir(dir string) error {
	dir = strings.TrimSpace(dir)
	if strings.Compare(dir, ``) == 0 {
		return nil
	}
	if !isAbsPath(dir) {
		return fmt.Errorf(`%w: 配置源目录必须为绝对路径，当前为 %q`, ErrInvalidConfig, dir)
	}
	dir = cleanPath(dir)
	info, err := os.Stat(vPath(dir))
	if err != nil {
		return fmt.Errorf(`%w: 配置源目录 %s 不存在或不可访问`, ErrInvalidConfig, dir)
	}
	if !info.IsDir() {
		return fmt.Errorf(`%w: %s 不是目录`, ErrInvalidConfig, dir)
	}
	if isInstallPrefix(dir) {
		// 编译安装前缀：库以该目录为 Source 完成备份与恢复，手动值全流程生效
		return sshdTestConfig(joinPath(dir, `sbin`, `sshd`), joinPath(dir, `etc`, `sshd_config`))
	}
	if hasConfigFile(dir) {
		if !isEtcSSH(dir) {
			return fmt.Errorf(`%w: %s 是 SSH 配置目录；守护库在该形态下走默认安装模式并把备份源固定为 /etc/ssh，与恢复目标 %s 不一致，`+
				`请改填编译安装前缀（含 bin/ssh、sbin/sshd、etc/ssh_config、etc/sshd_config）或直接使用 /etc/ssh`,
				ErrInvalidConfig, dir, dir)
		}
		return sshdTestConfig(``, joinPath(dir, `sshd_config`))
	}
	return fmt.Errorf(`%w: %s 既不是编译安装目录（需含 bin/ssh、sbin/sshd、etc/ssh_config、etc/sshd_config），`+
		`也不是含 sshd_config 的配置目录`, ErrInvalidConfig, dir)
}

// serviceUnitExists 目标 systemd 单元是否真实存在。
// 先查单元文件（不依赖 systemctl 可用），再用 systemctl cat 兜底
// （单元可能由 systemd 运行时生成，磁盘上没有对应文件）。
func serviceUnitExists(name string) bool {
	for _, dir := range unitSearchDirs {
		if _, err := os.Stat(vPath(joinPath(dir, name+`.service`))); err == nil {
			return true
		}
	}
	if strings.Compare(lookupCommand(`systemctl`), ``) == 0 {
		return false
	}
	out, err := runCommand(`systemctl`, `cat`, name+`.service`)
	return err == nil && strings.Compare(strings.TrimSpace(out), ``) != 0
}

// isInstallPrefix 目录是否为编译安装前缀形态（库 isSSHInstallationDir 口径）。
func isInstallPrefix(dir string) bool {
	for _, rel := range installPrefixFiles {
		if _, err := os.Stat(vPath(joinPath(dir, rel))); err != nil {
			return false
		}
	}
	return true
}

// hasConfigFile 目录内是否含 SSH 配置文件（配置目录形态）。
func hasConfigFile(dir string) bool {
	for _, name := range []string{`sshd_config`, `ssh_config`} {
		if _, err := os.Stat(vPath(joinPath(dir, name))); err == nil {
			return true
		}
	}
	return false
}

// isEtcSSH 目录（软链解析后）是否等价于 /etc/ssh。
func isEtcSSH(dir string) bool {
	if strings.Compare(cleanPath(dir), `/etc/ssh`) == 0 {
		return true
	}
	resolved, err := filepath.EvalSymlinks(vPath(dir))
	if err != nil {
		return false
	}
	return strings.Compare(filepath.Clean(resolved), filepath.Clean(vPath(`/etc/ssh`))) == 0
}

// sshdTestConfig 用 sshd -t 校验配置文件语法。
// bin 为空时按标准路径探测 sshd；找不到 sshd 即视为校验失败 —— 严格口径下
// 无法证明配置可用就不放行。
func sshdTestConfig(bin, configFile string) error {
	if strings.Compare(bin, ``) == 0 {
		for _, p := range sshdBinCandidates {
			if _, err := os.Stat(vPath(p)); err == nil {
				bin = p
				break
			}
		}
	}
	if strings.Compare(bin, ``) == 0 {
		return fmt.Errorf(`%w: 未找到 sshd 可执行文件，无法校验配置 %s`, ErrInvalidConfig, configFile)
	}
	if _, err := os.Stat(vPath(configFile)); err != nil {
		return fmt.Errorf(`%w: 配置文件 %s 不存在`, ErrInvalidConfig, configFile)
	}
	out, err := runCommand(bin, `-t`, `-f`, configFile)
	if err != nil {
		msg := strings.TrimSpace(out)
		if strings.Compare(msg, ``) == 0 {
			msg = err.Error()
		}
		return fmt.Errorf(`%w: sshd -t 校验 %s 失败: %s`, ErrInvalidConfig, configFile, msg)
	}
	return nil
}
