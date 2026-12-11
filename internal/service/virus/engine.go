// engine.go ClamAV 引擎定位：安装探测、目标解析与地址归一。
//
// 定位优先级（从「面板自己装的」到「用户显式指定的」）：
//  1. 设置里的 engine_address（显式地址，最高优先，便于接远端 clamd）；
//  2. 商店已安装的 clamav 应用（ident=clamav）：按安装变量里的 CLAMD_PORT
//     拼 127.0.0.1:<port>，容器名取应用 ident；
//  3. 宿主机 clamd 的 Unix socket 候选（发行版包默认路径）；
//  4. 127.0.0.1:3310（ClamAV 默认端口）。
//
// 探测只做 PING，不启动 / 安装引擎：安装走商店（容器）或发行版包（宿主机），
// 面板不替用户决定装在哪里。
package virus

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	storeinstalled "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	"cnb.cool/liumou178/GoPanel/internal/service/container"
)

// StoreAppIdent 商店里 ClamAV 应用的标识（模板见 PanelStore apps/clamav.toml）。
const StoreAppIdent = `clamav`

// 引擎运行形态
const (
	ModeContainer = `container`
	ModeHost      = `host`
	ModeRemote    = `remote`
)

// 默认端口与病毒库目录
const (
	DefaultClamdPort = `3310`
	hostDefsDir      = `/var/lib/clamav`
)

// unixSocketCandidates 宿主机 clamd socket 候选路径（按优先级）。
func unixSocketCandidates() []string {
	return []string{
		`/run/clamav/clamd.ctl`,
		`/var/run/clamav/clamd.ctl`,
		`/run/clamd.scan/clamd.sock`,
		`/tmp/clamd.socket`,
	}
}

// EngineTarget 解析出的引擎目标。
type EngineTarget struct {
	Mode        string // container / host / remote
	Address     string // tcp://host:port 或 unix:///path
	Container   string // 容器名（container 形态）
	ContainerID string // 容器 ID（重启病毒库时用；未运行时为空）
	AppDir      string // 商店应用工作目录（宿主机绝对路径，container 形态）
	DefsDir     string // 病毒库目录（宿主机绝对路径，用于展示 / 离线库落盘）
}

// Client 按目标创建 clamd 客户端。
func (t *EngineTarget) Client(timeout time.Duration) (*Client, error) {
	return NewClient(t.Address, timeout)
}

// appDataDir 商店应用的数据目录（相对应用工作目录）。
func appDataDir(appDir string) string { return filepath.Join(appDir, `data`) }

// defsDirOf 商店应用的病毒库目录（模板把 ./data/clamav 挂到容器 /var/lib/clamav）。
func defsDirOf(appDir string) string { return filepath.Join(appDataDir(appDir), `clamav`) }

// installedClamApp 返回商店已安装的 ClamAV 应用记录（未安装返回 nil）。
func installedClamApp() (*storeAppInfo, error) {
	list, err := storeinstalled.New().ListAll()
	if err != nil {
		return nil, err
	}
	for _, item := range list {
		if strings.Compare(item.Ident, StoreAppIdent) != 0 {
			continue
		}
		workDir := strings.TrimSpace(item.WorkDir)
		if strings.Compare(workDir, ``) == 0 {
			continue
		}
		abs, err := filepath.Abs(workDir)
		if err != nil {
			continue
		}
		info := &storeAppInfo{
			Ident:   item.Ident,
			WorkDir: abs,
			Vars:    parseVars(item.Vars),
			Type:    item.Type,
		}
		return info, nil
	}
	return nil, nil
}

// storeAppInfo 商店应用定位所需字段。
type storeAppInfo struct {
	Ident   string
	WorkDir string
	Vars    map[string]string
	Type    string
}

// parseVars 解析安装记录里的 KEY=VALUE 多行文本。
func parseVars(raw string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 {
			continue
		}
		key, value, ok := strings.Cut(line, `=`)
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if strings.Compare(key, ``) == 0 {
			continue
		}
		out[key] = strings.TrimSpace(value)
	}
	return out
}

// clamdPort 取安装变量里的 CLAMD_PORT（缺失 / 非法回退默认端口）。
func clamdPort(vars map[string]string) string {
	value := strings.TrimSpace(vars[`CLAMD_PORT`])
	if strings.Compare(value, ``) == 0 {
		return DefaultClamdPort
	}
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return DefaultClamdPort
	}
	return value
}

// resolveEngine 解析当前引擎目标（不保证在线）。
func (s *Service) resolveEngine(settings *virusdata.Setting) (*EngineTarget, error) {
	// 1) 显式地址
	if addr := strings.TrimSpace(settings.EngineAddress); strings.Compare(addr, ``) != 0 {
		target := &EngineTarget{Mode: ModeRemote, Address: normalizeAddress(addr)}
		if _, err := NewClient(target.Address, time.Second); err != nil {
			return nil, err
		}
		return target, nil
	}
	// 2) 商店容器
	app, err := installedClamApp()
	if err != nil {
		return nil, err
	}
	if app == nil {
		// 安装记录查不到（完全卸载面板后重装、应用目录保留）：从磁盘兜底定位
		app = detectClamAppFromDisk()
	}
	if app != nil {
		port := clamdPort(app.Vars)
		target := &EngineTarget{
			Mode:      ModeContainer,
			Address:   `tcp://127.0.0.1:` + port,
			Container: StoreAppIdent,
			AppDir:    app.WorkDir,
			DefsDir:   defsDirOf(app.WorkDir),
		}
		if id := containerIDByName(StoreAppIdent); strings.Compare(id, ``) != 0 {
			target.ContainerID = id
		}
		return target, nil
	}
	// 3) 宿主机 unix socket
	for _, sock := range unixSocketCandidates() {
		if info, statErr := os.Stat(sock); statErr == nil && info.Mode()&os.ModeSocket != 0 {
			return &EngineTarget{
				Mode:    ModeHost,
				Address: `unix://` + sock,
				DefsDir: hostDefsDir,
			}, nil
		}
	}
	// 4) 默认 TCP（宿主机发行版包 / 用户自建引擎）
	return &EngineTarget{
		Mode:    ModeHost,
		Address: `tcp://127.0.0.1:` + DefaultClamdPort,
		DefsDir: hostDefsDir,
	}, nil
}

// normalizeAddress 把裸地址补成带协议前缀的形态。
func normalizeAddress(addr string) string {
	switch {
	case strings.HasPrefix(addr, `unix://`), strings.HasPrefix(addr, `tcp://`):
		return addr
	default:
		return `tcp://` + addr
	}
}

// containerIDByName 按容器名查 ID（查不到返回空，状态页据 ContainerID 判断能否重启）。
func containerIDByName(name string) string {
	items, err := container.Svc.ListContainers(``, true, ``)
	if err != nil {
		return ``
	}
	for _, item := range items {
		if strings.Compare(strings.TrimPrefix(item.Name, `/`), name) == 0 {
			return item.ID
		}
	}
	return ``
}
