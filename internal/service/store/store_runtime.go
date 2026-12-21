// store_runtime.go 已安装应用的容器运行时状态探测（docker compose ps）。
// 与安装 / 卸载路径一致，全部经 docker compose CLI 在应用工作目录执行，
// 不直接依赖 Docker Engine API。电源 / 日志操作见 store_power.go。
package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"

	"go.uber.org/zap"
)

// storeProbeTimeout 单个应用运行状态探测超时（秒）。列表会逐应用探测，
// 取短超时避免个别应用拖慢整体加载；探测失败只降级为 unknown 不报错。
const storeProbeTimeout = 15

// storeProbeWorkers 运行状态并发探测的 worker 数（避免容器多时 docker CLI 齐发）
const storeProbeWorkers = 4

// storeComposePsItem docker compose ps --format json 的单行输出（NDJSON，
// 每行一个 JSON 对象；字段取自 compose v2，缺失字段零值即可）
type storeComposePsItem struct {
	Service    string `json:"Service"`
	State      string `json:"State"`
	Health     string `json:"Health"` // healthy / starting / unhealthy（未声明健康检查时为空）
	Publishers []struct {
		TargetPort    int `json:"TargetPort"`
		PublishedPort int `json:"PublishedPort"`
	} `json:"Publishers"`
}

// storeComposePort compose ps 公布的端口对（宿主端口 → 目标容器端口）
type storeComposePort struct {
	Published int // 宿主端口
	Target    int // 容器端口
}

// parseStoreComposePs 解析 compose ps 的 NDJSON 输出，返回运行状态与去重后的
// 已发布宿主端口（含目标容器端口，升序）。状态判定感知健康检查：
//   - 运行中容器数为 0 → stopped；
//   - 任一运行中容器 unhealthy → unhealthy（应用不可用）；
//   - 任一运行中容器 health 尚在 starting → starting（启动中）；
//   - 其余 → running。
func parseStoreComposePs(out string) (string, []storeComposePort) {
	running, unhealthy, starting := 0, 0, 0
	seen := map[int]bool{}
	ports := []storeComposePort{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 {
			continue
		}
		item := storeComposePsItem{}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		if strings.Compare(item.State, `running`) == 0 {
			running++
			switch item.Health {
			case `unhealthy`:
				unhealthy++
			case `starting`:
				starting++
			}
		}
		for _, p := range item.Publishers {
			if p.PublishedPort > 0 && !seen[p.PublishedPort] {
				seen[p.PublishedPort] = true
				ports = append(ports, storeComposePort{Published: p.PublishedPort, Target: p.TargetPort})
			}
		}
	}
	sort.Slice(ports, func(i, j int) bool { return ports[i].Published < ports[j].Published })
	if running > 0 {
		switch {
		case unhealthy > 0:
			return `unhealthy`, ports
		case starting > 0:
			return `starting`, ports
		}
		return `running`, ports
	}
	return `stopped`, ports
}

// resolveStorePortViews 把公布的端口对转换为带访问类型的视图：按目标容器端口
// 匹配应用描述 [[ports]] 声明的类型，未匹配（未声明或端口未收录）缺省 tcp。
func resolveStorePortViews(pubs []storeComposePort, containerTypes map[string]string) []storedata.PortView {
	out := make([]storedata.PortView, 0, len(pubs))
	for _, pub := range pubs {
		typ := containerTypes[strconv.Itoa(pub.Target)]
		if strings.Compare(typ, `http`) != 0 && strings.Compare(typ, `https`) != 0 && strings.Compare(typ, `udp`) != 0 {
			typ = `tcp`
		}
		out = append(out, storedata.PortView{Port: pub.Published, Type: typ})
	}
	return out
}

// probeStoreRuntime 探测单个应用运行状态：按部署形态分派——
// docker 类型（工作目录存在 compose.yaml）走 docker compose ps，
// binary 类型走 systemctl is-active（单元名按工作目录目录名 = ident 推导）。
// 探测失败返回 unknown（列表不因单应用探测失败而整体报错）。
// containerTypes 为该应用的「容器端口 → 访问类型」映射（来自应用描述 [[ports]]）。
func probeStoreRuntime(workDir string, containerTypes map[string]string) (string, []storedata.PortView) {
	return probeStoreRuntimeAt(workDir, containerTypes, ``)
}

// probeStoreRuntimeAt 按指定引擎端点探测容器应用；endpoint 为空时使用默认引擎。
func probeStoreRuntimeAt(workDir string, containerTypes map[string]string, endpoint string) (string, []storedata.PortView) {
	if meta := storePackageReadMeta(workDir); strings.Compare(meta.Service, ``) != 0 {
		return storeSystemdActive(storePackageUnit(meta.Service)), nil
	}
	if _, err := os.Stat(filepath.Join(workDir, `compose.yaml`)); err != nil {
		// 二进制类型：systemd 单元 gopanel-<ident>.service（workDir 目录名即 ident）
		return storeSystemdActive(safeStoreUnitName(filepath.Base(workDir))), nil
	}
	args := storeDockerArgsAt(endpoint, `compose`, `-f`, filepath.Join(workDir, `compose.yaml`), `ps`, `--format`, `json`)
	res := gcsexec.Run(storeProbeTimeout, `docker`, args...)
	if res.Err != nil {
		logger.Warn(`探测商店应用运行状态失败`,
			zap.String(`work_dir`, workDir), zap.Error(res.Err))
		return `unknown`, nil
	}
	state, pubs := parseStoreComposePs(res.Output)
	return state, resolveStorePortViews(pubs, containerTypes)
}

// fillInstalledBinaryViews 为二进制类型应用补充端口视图：systemd 服务的监听
// 端口无法像容器一样探测，按应用描述 [[ports]] 的宿主端口声明直接展示。
// host 支持 ${VAR} 引用安装变量（如 host = '${WEB_PORT}'）：按应用目录落盘
// 的 .env 插值——参数页改端口无需重装，卡片跳转即跟随；.env 缺失（安装
// 失败 / 未落盘）时变量解析不出，字面量端口声明仍可展示。
func fillInstalledBinaryViews(views []*storedata.InstalledView) {
	if len(views) == 0 {
		return
	}
	apps, err := storeapprepo.New().List(&storedata.AppQueryRequest{})
	if err != nil {
		logger.Warn(`读取商店应用列表失败，二进制端口视图缺失`, zap.Error(err))
		return
	}
	specs := make(map[string]*StoreAppSpec, len(apps))
	for _, app := range apps {
		spec, err := ParseStoreApp([]byte(app.Spec))
		if err != nil {
			continue
		}
		// 多类型应用同样可能以 binary / package 形态安装：按 spec 声明而非主类型判断
		if !spec.HasType(StoreTypeBinary) && !spec.HasType(StoreTypePackage) {
			continue
		}
		specs[app.RepoKey+`/`+app.Ident] = spec
	}
	for _, view := range views {
		spec := specs[view.RepoKey+`/`+view.Ident]
		// 端口声明 + .env 是静态事实，与运行状态无关：服务 failed / activating
		//（重启退避）时跳转按钮同样应可见；仅编排缺失（目录没了）跳过
		if spec == nil || strings.Compare(view.RunState, `missing`) == 0 {
			continue
		}
		env := storeBinaryEnvVars(view.WorkDir)
		if out := storeBinaryPortViews(spec.Ports, env); len(out) > 0 {
			view.Ports = out
		}
	}
}

// storeBinaryEnvVars 读取应用目录的 .env 为变量表（供端口声明的 ${VAR} 插值）。
// 文件缺失 / 读取失败返回空表，调用方按无变量处理。
func storeBinaryEnvVars(workDir string) map[string]string {
	env := map[string]string{}
	content, err := envfile.Read(filepath.Join(workDir, envfile.FileName))
	if err != nil {
		return env
	}
	for _, key := range envfile.Keys(content) {
		if value, ok := envfile.Lookup(content, key); ok {
			env[key] = value
		}
	}
	return env
}

// storeBinaryPortViews 把 binary 端口声明转为端口视图：host 支持 ${VAR} 引用
// 安装变量（按 env 插值），非法 / 未解析出数值的声明跳过。
func storeBinaryPortViews(ports []StorePort, env map[string]string) []storedata.PortView {
	out := make([]storedata.PortView, 0, len(ports))
	for _, p := range ports {
		host := strings.TrimSpace(RenderStoreTemplate(strings.TrimSpace(p.Host), env))
		port, err := strconv.Atoi(host)
		if err != nil || port <= 0 || port > 65535 {
			continue
		}
		typ := p.Type
		// 协议 udp 且未声明访问类型时按 udp 处理（与 StorePort 的约定一致）
		if strings.Compare(typ, ``) == 0 && strings.EqualFold(strings.TrimSpace(p.Protocol), `udp`) {
			typ = `udp`
		}
		if strings.Compare(typ, `http`) != 0 && strings.Compare(typ, `https`) != 0 && strings.Compare(typ, `udp`) != 0 {
			typ = `tcp`
		}
		out = append(out, storedata.PortView{Port: port, Type: typ})
	}
	return out
}

// storePortTypeMaps 构建「仓库键/标识 → 容器端口→访问类型」映射，
// 供已安装列表按容器端口匹配应用描述 [[ports]] 的访问类型（http / https / tcp）。
// 读取或解析失败时返回 nil，调用方按全部 tcp 处理（数据库类端口不跳转，安全兜底）。
func (s *StoreService) storePortTypeMaps() map[string]map[string]string {
	apps, err := storeapprepo.New().List(&storedata.AppQueryRequest{})
	if err != nil {
		logger.Warn(`读取商店应用列表失败，端口访问类型回退 tcp`, zap.Error(err))
		return nil
	}
	maps := make(map[string]map[string]string, len(apps))
	for _, app := range apps {
		spec, err := ParseStoreApp([]byte(app.Spec))
		if err != nil {
			continue
		}
		m := make(map[string]string, len(spec.Ports))
		for _, p := range spec.Ports {
			if strings.Compare(p.Container, ``) == 0 {
				continue
			}
			// 同一容器端口可能多协议发布（如 443 同时暴露 https TCP 与
			// QUIC UDP），按 https > http > udp > tcp 保留更有意义的类型
			switch p.Type {
			case `https`:
				m[p.Container] = `https`
			case `http`:
				if strings.Compare(m[p.Container], `https`) != 0 {
					m[p.Container] = `http`
				}
			case `udp`:
				if strings.Compare(m[p.Container], `https`) != 0 && strings.Compare(m[p.Container], `http`) != 0 {
					m[p.Container] = `udp`
				}
			default:
				if strings.Compare(m[p.Container], ``) == 0 {
					m[p.Container] = `tcp`
				}
			}
		}
		if len(m) > 0 {
			maps[app.RepoKey+`/`+app.Ident] = m
		}
	}
	return maps
}

// fillInstalledRuntime 并发填充各已安装应用的容器运行状态与端口。
// typeMaps 为「仓库键/标识 → 容器端口→访问类型映射」（nil 时全部按 tcp 处理）。
func fillInstalledRuntime(views []*storedata.InstalledView, typeMaps map[string]map[string]string) {
	if len(views) == 0 {
		return
	}
	sem := make(chan struct{}, storeProbeWorkers)
	var wg sync.WaitGroup
	for _, view := range views {
		wg.Add(1)
		go func(v *storedata.InstalledView) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			state, ports := probeStoreRuntimeAt(v.WorkDir, typeMaps[v.RepoKey+`/`+v.Ident], v.EngineEndpoint)
			v.RunState = state
			v.Ports = ports
		}(view)
	}
	wg.Wait()
}
