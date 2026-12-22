package sshmanager

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

const (
	// defaultConfigPath sshd 主配置文件路径
	defaultConfigPath = `/etc/ssh/sshd_config`
	// 命令执行超时
	defaultTimeout = 15 * time.Second
)

// sshdConfigCandidates 候选配置文件路径（不同发行版/权限模型下的常见位置）
var sshdConfigCandidates = []string{
	`/etc/ssh/sshd_config`,
	`/etc/ssh/sshd_config.d/00-gopanel.conf`,
	`/usr/local/etc/ssh/sshd_config`,
}

// systemdUnitDirs systemd 单元文件搜索目录（按优先级从高到低）
var systemdUnitDirs = []string{
	`/etc/systemd/system`,
	`/run/systemd/system`,
	`/usr/local/lib/systemd/system`,
	`/lib/systemd/system`,
	`/usr/lib/systemd/system`,
}

// Service SSH 管理服务（二进制宿主机安装：直接管理本机）。
type Service struct {
	Timeout time.Duration // 命令超时
	// resolveRoot 测试注入：把绝对路径重定向到临时目录，仅测试使用。
	resolveRoot string
}

// NewService 构建服务。
func NewService() *Service {
	return &Service{Timeout: defaultTimeout}
}

// resolve 把「目标环境中的绝对路径」映射为当前进程可访问的路径。
// 二进制宿主机安装下目标环境即本机，路径原样返回（测试时经 resolveRoot 重定向）。
func (s *Service) resolve(path string) string {
	if strings.Compare(s.resolveRoot, ``) != 0 && filepath.IsAbs(path) {
		return filepath.Join(s.resolveRoot, strings.TrimPrefix(path, `/`))
	}
	return path
}

// run 执行命令（本机直接执行），返回标准输出（gcs 不区分标准错误）。
func (s *Service) run(name string, args ...string) (string, error) {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	res := gcsexec.Run(int(timeout/time.Second), name, args...)
	if res.Err != nil {
		return ``, gcsexec.ErrorWithOutput(res.Err, res.Output)
	}
	return strings.TrimSpace(res.Output), nil
}

// ConfigPath 返回实际使用的 sshd_config 路径（目标环境视角）
func (s *Service) ConfigPath() string {
	for _, p := range sshdConfigCandidates {
		if _, err := os.Stat(s.resolve(p)); err == nil {
			return p
		}
	}
	return defaultConfigPath
}

// Environment 返回执行环境信息
func (s *Service) Environment() *sshdata.Environment {
	configPath := s.ConfigPath()
	info := &sshdata.Environment{
		ConfigPath:  configPath,
		ServiceName: s.serviceName(),
	}
	if _, err := os.Stat(s.resolve(configPath)); err == nil {
		info.Available = true
	}
	info.CanRestart = s.hasSystemd()
	info.CanManage = info.Available && os.Geteuid() == 0
	hints := make([]string, 0, 3)
	if !info.Available {
		hints = append(hints, `未检测到 sshd 配置文件，SSH 管理不可用（请确认已安装 openssh-server）`)
	}
	if !info.CanRestart {
		hints = append(hints, `当前环境未检测到 systemd，修改配置后请手动重启 sshd 服务`)
	}
	if info.Available && !info.CanManage {
		hints = append(hints, `当前进程非 root，SSH 配置为只读，无法修改`)
	}
	info.Hint = strings.Join(hints, `；`)
	return info
}

// Status 查询 SSH 服务状态
func (s *Service) Status() *sshdata.Status {
	st := &sshdata.Status{ServiceName: s.serviceName()}
	configPath := s.ConfigPath()
	if cfg, err := loadSSHDConfig(s.resolve(configPath)); err == nil {
		st.Installed = true
		st.Port = cfg.firstPort()
	}
	if strings.Compare(st.Port, ``) == 0 {
		if d := s.firstListenPort(); strings.Compare(d, ``) != 0 {
			st.Port = d
		}
	}
	if !st.Installed {
		return st
	}
	if text, err := s.run(`sshd`, `-T`); err == nil && strings.Compare(text, ``) != 0 {
		// sshd -T 由服务端自校验配置，能成功说明 sshd 可用
		if strings.Compare(st.Port, ``) == 0 {
			for _, line := range strings.Split(text, "\n") {
				if strings.HasPrefix(line, `port `) {
					st.Port = strings.TrimSpace(strings.TrimPrefix(line, `port `))
					break
				}
			}
		}
	}
	if version, err := s.run(s.binPath(`sshd`), `-V`); err == nil || strings.Compare(version, ``) != 0 {
		st.Version = strings.TrimSpace(strings.TrimPrefix(version, `OpenSSH_`))
	} else {
		st.Version = strings.TrimSpace(version)
	}
	if s.hasSystemd() {
		unit := st.ServiceName + `.service`
		if out, err := s.run(`systemctl`, `is-active`, unit); err == nil && strings.EqualFold(strings.TrimSpace(out), `active`) {
			st.Running = true
		}
		if out, err := s.run(`systemctl`, `is-enabled`, unit); err == nil && strings.EqualFold(strings.TrimSpace(out), `enabled`) {
			st.Enabled = true
		}
	}
	return st
}

// binPath 目标环境中 sshd 的可用路径
func (s *Service) binPath(name string) string {
	for _, dir := range []string{`/usr/sbin`, `/usr/bin`, `/sbin`, `/bin`} {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(s.resolve(p)); err == nil {
			return p
		}
	}
	return name
}

// firstListenPort 从 sshd -T 结果中读取端口（无 sshd 时的兜底）
func (s *Service) firstListenPort() string {
	out, err := s.run(s.binPath(`sshd`), `-T`)
	if err != nil {
		return ``
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, `port `) {
			return strings.TrimSpace(strings.TrimPrefix(line, `port `))
		}
	}
	return ``
}

// 服务重启/重载见 service_lifecycle.go（Restart / firstNonEmpty）。
