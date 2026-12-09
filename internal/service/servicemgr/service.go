package servicemgr

// service.go 执行环境探测与服务状态查询。
// 命令执行模式：二进制宿主机安装，面板与 Docker 守护进程同机，
// 命令一律在本机直接执行（无 nsenter / 挂载点映射）。
//
// 服务自身以 Docker 容器运行时（nginx/caddy/openresty 镜像），状态与配置
// 改走 Docker API（见 docker.go / config.go），读取宿主机站点数据。

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// Service 系统服务管理
type Service struct {
	Timeout time.Duration // 命令超时

	// runFn / listFn / systemdFn 单测注入点（nil 时使用默认实现）：
	// runFn 代理本机命令执行，listFn 代理 Docker 容器列表查询，
	// systemdFn 代理 systemctl 可用性探测
	runFn     func(timeoutSec int, name string, args ...string) gcsexec.Result
	listFn    func() []container.Summary
	systemdFn func() bool
}

// versionPattern 从版本输出中提取主版本号（兼容 v1.2.3 / 1.2.3 / nginx/1.24.0）
var versionPattern = regexp.MustCompile(`v?(\d+(\.\d+)+)`)

// NewService 构建服务。
func NewService() *Service {
	return &Service{Timeout: defaultTimeout}
}

// Svc 服务管理单例（handler 层直接引用）
var Svc = NewService()

// run 执行命令（本机直接执行）。
// 返回合并后的标准输出与标准错误（gcs 不区分两者）；stderr 参数保留以兼容既有调用方。
func (s *Service) run(name string, args ...string) (string, error) {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	res := s.exec(int(timeout/time.Second), name, args...)
	if res.Err != nil {
		return res.Output, res.Err
	}
	return strings.TrimSpace(res.Output), nil
}

// exec 执行命令：优先走注入的 runFn（单测），否则用全局 gcsexec。
func (s *Service) exec(timeoutSec int, name string, args ...string) gcsexec.Result {
	if s.runFn != nil {
		return s.runFn(timeoutSec, name, args...)
	}
	return gcsexec.Run(timeoutSec, name, args...)
}

// SetListFn 覆盖容器列表查询（跨包单测注入；传 nil 恢复默认实现）。
func (s *Service) SetListFn(fn func() []container.Summary) { s.listFn = fn }

// hasSystemd 是否具备 systemctl
func (s *Service) hasSystemd() bool {
	if s.systemdFn != nil {
		return s.systemdFn()
	}
	return strings.Compare(gcsexec.LookPath(`systemctl`), ``) != 0
}

// binPath 目标环境中服务二进制的可用路径（探测候选列表，支持 * 通配，
// 如 PostgreSQL 的 /usr/lib/postgresql/*/bin/postgres；命中首个匹配）。
func (s *Service) binPath(candidates []string) string {
	for _, p := range candidates {
		if strings.Contains(p, `*`) {
			if matches, err := filepath.Glob(p); err == nil && len(matches) > 0 {
				return matches[0]
			}
			continue
		}
		if !strings.HasPrefix(p, `/`) {
			if strings.Compare(gcsexec.LookPath(p), ``) != 0 {
				return p
			}
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ``
}

// resolveUnit 从候选中返回目标环境里实际存在的 unit（返回 unit 名）
func (s *Service) resolveUnit(units []string) string {
	for _, unit := range units {
		for _, p := range unitCandidates([]string{unit}) {
			if _, err := os.Stat(p); err == nil {
				return unit
			}
		}
	}
	return ``
}

// NativeBinaryPath 服务二进制的原生安装路径（未安装返回空）。
// 供配置语法检查（nginx -t / caddy validate 等）按实际安装路径调用。
func (s *Service) NativeBinaryPath(name string) string {
	entry := findEntry(name)
	if entry == nil {
		return ``
	}
	return s.binPath(entry.Binaries)
}

// Environment 返回执行环境信息
func (s *Service) Environment() *servicemgrdata.Environment {
	info := &servicemgrdata.Environment{
		Systemd: s.hasSystemd(),
	}
	var hints []string
	if !info.Systemd {
		hints = append(hints, `当前环境未检测到 systemd，服务状态与操作不可用`)
	} else if os.Geteuid() != 0 {
		hints = append(hints, `当前进程非 root，服务启停/自启操作可能失败`)
	}
	info.Hint = strings.Join(hints, `；`)
	return info
}

// Status 查询单个服务状态（仅宿主机原生安装形态；不在清单内返回 nil）
func (s *Service) Status(name string) *servicemgrdata.Status {
	entry := findEntry(name)
	if entry == nil {
		return nil
	}
	return s.nativeStatusOfEntry(entry)
}

// ListStatus 批量查询清单内全部服务状态。
// 服务管理页仅管理宿主机直接安装的服务（systemd / 裸二进制），
// 容器形态实例交给 Docker 模块管理，这里不做容器探测。
func (s *Service) ListStatus() []*servicemgrdata.Status {
	list := make([]*servicemgrdata.Status, 0, len(catalog))
	for _, entry := range catalog {
		list = append(list, s.nativeStatusOfEntry(entry))
	}
	return list
}

// Snapshot 返回总览（环境信息 + 全部服务状态）
func (s *Service) Snapshot() *servicemgrdata.Snapshot {
	return &servicemgrdata.Snapshot{Environment: s.Environment(), Services: s.ListStatus()}
}

// nativeStatusOfEntry 构建单条目的宿主机原生形态状态（版本 + systemd 状态）。
// 页面口径与跨模块的容器感知口径（statusOf）分离：前者只看本机安装，
// 后者供 webserver / proxy 等模块按容器实例读取配置时复用。
func (s *Service) nativeStatusOfEntry(entry *servicemgrdata.Entry) *servicemgrdata.Status {
	st := &servicemgrdata.Status{
		Name:        entry.Name,
		DisplayName: entry.DisplayName,
		Description: entry.Description,
		ActiveState: `unknown`,
		RunMode:     servicemgrdata.ModeNative,
		Config:      s.nativeConfig(entry),
	}
	return s.nativeStatusOf(st, entry, s.binPath(entry.Binaries), s.resolveUnit(entry.Units))
}

// statusOf 探测单个清单条目的状态（preferredID 指定多实例选中的目标容器）。
// 容器感知口径：本机无原生安装时，匹配到的容器实例视为服务的实际运行形态。
func (s *Service) statusOf(entry *servicemgrdata.Entry,
	items []container.Summary, preferredID string) *servicemgrdata.Status {
	st := &servicemgrdata.Status{
		Name:        entry.Name,
		DisplayName: entry.DisplayName,
		Description: entry.Description,
		ActiveState: `unknown`,
	}
	cands := matchContainers(items, entry.ImageHints)
	st.Containers = candidateList(cands)
	if selected := selectContainer(cands, preferredID); selected != nil {
		st.SelectedContainer = selected.ID
	}
	bin := s.binPath(entry.Binaries)
	unit := s.resolveUnit(entry.Units)
	mode, cinfo, cfg := s.detectConfig(entry, items, strings.Compare(bin, ``) != 0 || strings.Compare(unit, ``) != 0, preferredID)
	st.RunMode, st.Container, st.Config = mode, cinfo, cfg
	if strings.Compare(mode, servicemgrdata.ModeDocker) == 0 {
		return s.statusFromContainer(st, cinfo)
	}
	return s.nativeStatusOf(st, entry, bin, unit)
}

// statusFromContainer 容器模式状态填充。
// Enabled 取容器重启策略（always / unless-stopped 即开机自启）：
// 此前不填充，容器服务在面板上恒显示「未配置开机自启」（线上实测）。
func (s *Service) statusFromContainer(st *servicemgrdata.Status,
	cinfo *servicemgrdata.ContainerInfo) *servicemgrdata.Status {
	if cinfo == nil {
		return st
	}
	st.Installed = true
	st.Running = strings.EqualFold(cinfo.State, `running`)
	st.ActiveState = cinfo.State
	st.Unit = cinfo.Name
	// 暴露重启策略原始值（always / unless-stopped / on-failure / no），
	// 前端按此展示容器服务的自启状态
	if policy, err := s.containerRestartPolicy(cinfo.ID); err == nil {
		cinfo.RestartPolicy = policy
		st.Enabled = strings.Compare(policy, restartPolicyAlways) == 0 || strings.Compare(policy, restartPolicyUnlessStopped) == 0
	} else {
		logger.Debug(`容器自启状态读取失败`,
			zap.String(`service`, st.Name), zap.String(`container`, cinfo.ID), zap.Error(err))
	}
	return st
}

// nativeStatusOf 原生模式状态填充（版本 + systemd 状态）
func (s *Service) nativeStatusOf(st *servicemgrdata.Status,
	entry *servicemgrdata.Entry, bin, unit string) *servicemgrdata.Status {
	if strings.Compare(unit, ``) == 0 && strings.Compare(bin, ``) != 0 {
		unit = entry.Units[0] // 有二进制无 unit：兜底主 unit（systemctl 给出 inactive）
	}
	st.Unit = unit
	st.Installed = strings.Compare(bin, ``) != 0 || strings.Compare(unit, ``) != 0
	if !st.Installed {
		st.ActiveState = `inactive`
		return st
	}
	s.fillNativeVersion(st, entry, bin)
	if !s.hasSystemd() {
		st.ActiveState = `unknown`
		return st
	}
	if out, err := s.run(`systemctl`, `is-active`, unit); err == nil && strings.Compare(out, ``) != 0 {
		st.ActiveState = out
		st.Running = strings.EqualFold(out, `active`)
	}
	if out, err := s.run(`systemctl`, `is-enabled`, unit); err == nil && strings.Compare(out, ``) != 0 {
		st.Enabled = strings.EqualFold(out, `enabled`)
	}
	return st
}

// fillNativeVersion 原生模式版本探测（nginx -v 输出到 stderr，统一拼接后提取）
func (s *Service) fillNativeVersion(st *servicemgrdata.Status,
	entry *servicemgrdata.Entry, bin string) {
	if strings.Compare(bin, ``) == 0 || len(entry.VersionArgs) == 0 {
		return
	}
	stdout, err := s.run(bin, entry.VersionArgs...)
	text := stdout
	if err != nil && strings.Compare(strings.TrimSpace(text), ``) == 0 {
		// 版本探测失败不影响状态可用性，debug 留痕便于排查异常二进制
		logger.Debug(`服务版本探测失败`,
			zap.String(`service`, entry.Name), zap.String(`binary`, bin), zap.Error(err))
		return
	}
	if m := versionPattern.FindStringSubmatch(text); len(m) > 1 {
		st.Version = m[1]
	}
}
