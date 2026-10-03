// store_runtime.go 已安装应用的容器运行时：状态探测（docker compose ps）与
// 电源操作（启动 / 停止 / 重启）。全部经 docker compose CLI 在应用工作目录执行，
// 与安装 / 卸载路径一致，不直接依赖 Docker Engine API。
package service

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	storeapprepo "cnb.cool/liumou.site/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou.site/GoPanel/internal/repository/storeinstalled"
	"cnb.cool/liumou.site/GoPanel/internal/service/gcsexec"

	"go.uber.org/zap"
)

// storeProbeTimeout 单个应用运行状态探测超时（秒）。列表会逐应用探测，
// 取短超时避免个别应用拖慢整体加载；探测失败只降级为 unknown 不报错。
const storeProbeTimeout = 15

// storeProbeWorkers 运行状态并发探测的 worker 数（避免容器多时 docker CLI 齐发）
const storeProbeWorkers = 4

// storeLogsTimeout 应用日志读取超时（秒）；日志只读末尾 N 行，取短超时即可
const storeLogsTimeout = 30

// storeLogsMaxBytes 日志接口返回上限（保留末尾，256KB）
const storeLogsMaxBytes = 256 << 10

// storePowerActions 电源操作 → docker compose 子命令（start 用 up -d：
// 容器被 down 掉后 start 无容器可启，up -d 可同时覆盖「重建并启动」场景）
var storePowerActions = map[string][]string{
	`start`:   {`up`, `-d`},
	`stop`:    {`stop`},
	`restart`: {`restart`},
}

// storeComposePsItem docker compose ps --format json 的单行输出（NDJSON，
// 每行一个 JSON 对象；字段取自 compose v2，缺失字段零值即可）
type storeComposePsItem struct {
	Service    string `json:"Service"`
	State      string `json:"State"`
	Publishers []struct {
		TargetPort    int `json:"TargetPort"`
		PublishedPort int `json:"PublishedPort"`
	} `json:"Publishers"`
}

// parseStoreComposePs 解析 compose ps 的 NDJSON 输出，返回运行状态与去重后的
// 已发布宿主端口（升序）。运行中容器数 > 0 视为 running，否则 stopped；
// 输出为空（容器尚未创建，如 compose down 后）也视为 stopped。
func parseStoreComposePs(out string) (string, []int) {
	running, total := 0, 0
	seen := map[int]bool{}
	ports := []int{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == `` {
			continue
		}
		item := storeComposePsItem{}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		total++
		if item.State == `running` {
			running++
		}
		for _, p := range item.Publishers {
			if p.PublishedPort > 0 && !seen[p.PublishedPort] {
				seen[p.PublishedPort] = true
				ports = append(ports, p.PublishedPort)
			}
		}
	}
	sort.Ints(ports)
	if running > 0 {
		return `running`, ports
	}
	return `stopped`, ports
}

// probeStoreRuntime 探测单个应用运行状态：compose.yaml 缺失返回 missing，
// compose 命令失败（docker 未装等）返回 unknown，否则 running / stopped + 端口。
func probeStoreRuntime(workDir string) (string, []int) {
	if _, err := os.Stat(filepath.Join(workDir, `compose.yaml`)); err != nil {
		return `missing`, nil
	}
	res := gcsexec.Run(storeProbeTimeout, `docker`,
		`compose`, `-f`, filepath.Join(workDir, `compose.yaml`), `ps`, `--format`, `json`)
	if res.Err != nil {
		logger.Warn(`探测商店应用运行状态失败`,
			zap.String(`work_dir`, workDir), zap.Error(res.Err))
		return `unknown`, nil
	}
	return parseStoreComposePs(res.Output)
}

// fillInstalledRuntime 并发填充各已安装应用的容器运行状态与端口
func fillInstalledRuntime(views []*storedata.InstalledView) {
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
			state, ports := probeStoreRuntime(v.WorkDir)
			v.RunState = state
			v.Ports = ports
		}(view)
	}
	wg.Wait()
}

// fillInstalledAppMeta 按应用描述补充图标 / 分类 / 简介与可升级标记（查不到时留空）
func (s *StoreService) fillInstalledAppMeta(views []*storedata.InstalledView) {
	apps, err := storeapprepo.New().List(&storedata.AppQueryRequest{})
	if err != nil {
		logger.Warn(`读取商店应用列表失败，已安装列表缺少应用信息`, zap.Error(err))
		return
	}
	// 优先按 仓库键+标识 精确匹配，退而按标识匹配（同标识多仓库时取第一个）
	byRepoIdent := make(map[string]*storedata.App, len(apps))
	byIdent := make(map[string]*storedata.App, len(apps))
	for _, app := range apps {
		byRepoIdent[app.RepoKey+`/`+app.Ident] = app
		if _, exists := byIdent[app.Ident]; !exists {
			byIdent[app.Ident] = app
		}
	}
	for _, view := range views {
		app := byRepoIdent[view.RepoKey+`/`+view.Ident]
		if app == nil {
			app = byIdent[view.Ident]
		}
		if app == nil {
			continue
		}
		view.Icon = app.Icon
		view.Category = app.Category
		view.Summary = app.Summary
		view.Upgradable = StoreVersionNewer(app.Version, view.Version)
	}
}

// StoreLogs 读取应用容器日志：docker compose logs --tail N --no-color，
// 输出自带服务名前缀便于区分来源。与电源操作一致在工作目录执行。
func (s *StoreService) StoreLogs(id uint, tail int) (string, error) {
	if tail <= 0 || tail > 1000 {
		tail = 200
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return ``, err
	}
	composePath := filepath.Join(installed.WorkDir, `compose.yaml`)
	if _, err := os.Stat(composePath); err != nil {
		return ``, berrors.ErrInvalidInput
	}
	logs, err := runStoreCompose(storeLogsTimeout, installed.WorkDir,
		`logs`, `--no-color`, `--tail`, strconv.Itoa(tail))
	if err != nil {
		logger.Warn(`读取商店应用日志失败`,
			zap.String(`ident`, installed.Ident),
			zap.Int(`tail`, tail),
			zap.Error(err),
		)
		return ``, composeErrWithOutput(err, logs)
	}
	// 超长只保留末尾（报错与近期日志通常在尾部）
	if len(logs) > storeLogsMaxBytes {
		logs = `…（日志过长，仅显示末尾）` + logs[len(logs)-storeLogsMaxBytes:]
	}
	return logs, nil
}

// PowerStore 电源操作：start=up -d（启动 / 重建并启动）、stop=停止、restart=重启。
// 与卸载一致由面板原生执行 docker compose，不执行应用脚本。返回命令输出。
func (s *StoreService) PowerStore(id uint, action string) (string, error) {
	args, ok := storePowerActions[action]
	if !ok {
		return ``, fmt.Errorf(`不支持的操作: %s（可选 start / stop / restart）`, action)
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{ID: &id})
	if err != nil {
		return ``, err
	}
	composePath := filepath.Join(installed.WorkDir, `compose.yaml`)
	if _, err := os.Stat(composePath); err != nil {
		return ``, berrors.ErrInvalidInput
	}
	logs, err := runStoreCompose(storeComposeTimeout, installed.WorkDir, args...)
	if err != nil {
		logs = joinStoreLogs(logs)
		logger.Warn(`商店应用电源操作失败`,
			zap.String(`ident`, installed.Ident),
			zap.String(`action`, action),
			zap.String(`output`, truncateStoreOutput(logs)),
			zap.Error(err),
		)
		return logs, composeErrWithOutput(err, logs)
	}
	logger.Info(`商店应用电源操作成功`,
		zap.String(`ident`, installed.Ident),
		zap.String(`action`, action),
		zap.String(`output`, truncateStoreOutput(logs)),
	)
	return logs, nil
}
