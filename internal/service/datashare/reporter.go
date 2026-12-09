// reporter.go 数据上报器：把「版本 / 架构 / 安装中的应用清单」定期发给统计端。
//
// 设计口径（都是刻意选的）：
//   - **默认开启**：数据共享是默认行为，管理员可在系统设置关闭，关闭后立即停发；
//   - **只报事实**：版本号、更新通道、OS / 架构、发行包、已安装应用标识与版本；
//     不报站点域名、访问 IP、用户数据、配置内容；
//   - **失败静默**：统计端不可达只记一次状态（供设置页展示），绝不影响面板启动与业务；
//   - **首次延迟**：启动后延迟一段时间再报，避免与启动期的数据库迁移 / 商店同步抢资源。
package datashare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	sharedata "cnb.cool/liumou178/GoPanel/internal/model/datashare"
	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// 上报节奏与超时
const (
	// requestTimeout 单次上报超时（统计端不可达时不能拖住任何东西）
	requestTimeout = 15 * time.Second
	// maxReportApps 单次上报最多携带的应用条目（与统计端接收上限一致）
	maxReportApps = 500
)

// 上报节奏（包级 var 仅为可测性：单测把节奏调到毫秒级验证循环起停，生产不变）。
var (
	// FirstDelay 启动后首次上报的延迟（等迁移与商店同步先跑完）
	FirstDelay = 2 * time.Minute
	// Interval 心跳间隔（版本变化不靠这个间隔发现，升级后会主动触发一次）
	Interval = 6 * time.Hour
)

// Reporter 上报器（进程内单例，Start 幂等）。
type Reporter struct {
	httpc *http.Client // HTTP 客户端（统计端调用）

	mu         sync.RWMutex
	started    bool          // 上报循环是否已启动
	lastAt     int64         // 最近一次上报成功时间（Unix 秒）
	lastErr    string        // 最近一次上报失败原因
	rankOff    bool          // 应用商店排序是否不可用（统计端不可达 / 数据为空）
	appsSource AppSourceFunc // 已安装应用清单来源
}

// AppSourceFunc 已安装应用清单的来源（由装配层注入，避免本包依赖商店服务）。
type AppSourceFunc func() []statdata.ReportApp

// 单例（与其它业务服务同风格：包级 Svc）。
var (
	Svc   *Reporter
	svcMu sync.Mutex
)

// Init 初始化上报器（装配层在数据库就绪后调用一次）。
//
// defaultRemote 是进程配置里的默认上报地址（[statistics] remote_url）；
// 用户在设置页改过的地址优先，见 RemoteURL。
func Init(defaultRemote string, apps AppSourceFunc) *Reporter {
	svcMu.Lock()
	defer svcMu.Unlock()
	if Svc == nil {
		Svc = &Reporter{httpc: &http.Client{Timeout: requestTimeout}}
	}
	// 默认地址统一落到 settings 包级（未保存过设置时它就是权威来源）
	SetDefaultRemote(defaultRemote)
	if apps != nil {
		Svc.appsSource = apps
	}
	return Svc
}

// Start 启动上报循环（幂等；关闭数据共享时不启动，改为在设置页开启时再启动）。
func (r *Reporter) Start() {
	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		return
	}
	r.started = true
	r.mu.Unlock()
	go r.loop()
}

// loop 首次延迟后上报，之后按 Interval 心跳；设置被关闭时停止循环。
func (r *Reporter) loop() {
	timer := time.NewTimer(FirstDelay)
	defer timer.Stop()
	for {
		<-timer.C
		if !SettingsGet().Share {
			r.mu.Lock()
			r.started = false
			r.mu.Unlock()
			logger.Info(`数据共享已关闭，停止上报`)
			return
		}
		r.ReportNow(context.Background(), statdata.EventHeartbeat)
		timer.Reset(Interval)
	}
}

// ReportNow 立即执行一次上报（升级完成后由业务侧主动调一次，让升级次数当天可见）。
// 返回是否上报成功；失败只记状态，不返回给业务链路打断流程。
func (r *Reporter) ReportNow(ctx context.Context, event string) bool {
	cfg := SettingsGet()
	if !cfg.Share {
		return false
	}
	remote := RemoteURL()
	installID := InstallID(DataDir)
	if strings.Compare(remote, ``) == 0 || strings.Compare(installID, ``) == 0 {
		r.setError(`缺少统计端地址或安装 ID，跳过上报`)
		return false
	}
	payload := r.buildPayload(installID, event)
	body, err := json.Marshal(payload)
	if err != nil {
		r.setError(`构造上报内容失败: ` + err.Error())
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, remote+`/api/statistics/report`, bytes.NewReader(body))
	if err != nil {
		r.setError(`构造上报请求失败: ` + err.Error())
		return false
	}
	req.Header.Set(`Content-Type`, `application/json`)
	req.Header.Set(`User-Agent`, `GoPanel/`+buildInfo.Version)
	resp, err := r.httpc.Do(req)
	if err != nil || resp == nil {
		r.setError(`连接统计端失败: ` + err.Error())
		r.setRankEnabled(false)
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		r.setError(fmt.Sprintf(`统计端返回 %d: %s`, resp.StatusCode, snippet(raw)))
		r.setRankEnabled(false)
		return false
	}
	r.mu.Lock()
	r.lastAt = time.Now().Unix()
	r.lastErr = ``
	r.mu.Unlock()
	logger.Debug(`安装统计上报成功`, zap.String(`event`, event), zap.String(`remote`, remote))
	return true
}

// buildPayload 组装上报内容（不读任何业务数据表，只取已安装应用清单）。
func (r *Reporter) buildPayload(installID, event string) *statdata.ReportRequest {
	req := &statdata.ReportRequest{
		InstallID: installID,
		AppKey:    DefaultAppKey,
		Event:     event,
		Version:   buildInfo.Version,
		Channel:   buildInfo.Channel,
		OS:        runtimeGOOS(),
		Arch:      runtimeGOARCH(),
		Package:   buildInfo.Package,
	}
	source := r.appsSource
	if source == nil {
		source = InstalledAppsSource
	}
	apps := source()
	if len(apps) > maxReportApps {
		apps = apps[:maxReportApps]
	}
	req.Apps = apps
	return req
}

// Status 返回数据共享状态（设置页展示 + 应用商店排序可用性）。
func (r *Reporter) Status() sharedata.Status {
	if r == nil {
		return sharedata.Status{}
	}
	cfg := SettingsGet()
	r.mu.RLock()
	lastAt, lastErr, rankOff := r.lastAt, r.lastErr, r.rankOff
	r.mu.RUnlock()
	return sharedata.Status{
		Share:        cfg.Share,
		RemoteURL:    RemoteURL(),
		InstallID:    InstallID(DataDir),
		Enabled:      cfg.Share,
		LastReportAt: lastAt,
		LastError:    lastErr,
		RankEnabled:  !rankOff && lastAt > 0,
	}
}

// setError 记录最近一次失败原因。
func (r *Reporter) setError(msg string) {
	r.mu.Lock()
	r.lastErr = msg
	r.mu.Unlock()
	logger.Debug(`安装统计上报未完成`, zap.String(`reason`, msg))
}

// setRankEnabled 标记商店排序是否可用。
func (r *Reporter) setRankEnabled(enabled bool) {
	r.mu.Lock()
	r.rankOff = !enabled
	r.mu.Unlock()
}

// snippet 截断响应体（错误信息不该把整页 HTML 塞进设置页）。
func snippet(raw []byte) string {
	text := string(bytes.TrimSpace(raw))
	if len(text) > 200 {
		return text[:200] + `…`
	}
	return text
}

// InstalledAppsSource 已安装应用清单来源（只读已安装记录，不触发任何容器 / 服务探测）。
// 装配层未注入来源时用它兜底，因此上报链路不依赖商店服务的初始化顺序。
func InstalledAppsSource() []statdata.ReportApp {
	rows, err := storeinstalledrepo.New().ListForReport()
	if err != nil {
		return nil
	}
	out := make([]statdata.ReportApp, 0, len(rows))
	for _, row := range rows {
		out = append(out, statdata.ReportApp{
			Ident:   row.Ident,
			Name:    row.AppName,
			RepoKey: row.RepoKey,
			Version: row.Version,
		})
	}
	return out
}

// EnsureStarted 数据共享开启且尚未启动时启动上报循环（设置页保存后调用）。
func (r *Reporter) EnsureStarted() {
	if r == nil {
		return
	}
	if SettingsGet().Share {
		r.Start()
	}
}
