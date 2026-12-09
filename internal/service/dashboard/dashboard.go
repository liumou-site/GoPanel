// Package dashboard 首页仪表盘统计服务。
//
// 统计面板实际业务资源数量（反向代理、SSL 证书、上游组、后端节点、
// 主机节点、堡垒机主机、DNS 账号、数据库实例、应用数据库、已安装应用、
// AI 平台资产、Docker 资源），供首页统计卡片展示。
package dashboard

import (
	"fmt"
	"sync"
	"time"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	dashboarddata "cnb.cool/liumou178/GoPanel/internal/model/dashboard"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	aiassetrepo "cnb.cool/liumou178/GoPanel/internal/repository/aiasset"
	"cnb.cool/liumou178/GoPanel/internal/repository/certificate"
	"cnb.cool/liumou178/GoPanel/internal/repository/database"
	"cnb.cool/liumou178/GoPanel/internal/repository/dnsaccount"
	"cnb.cool/liumou178/GoPanel/internal/repository/hostnode"
	"cnb.cool/liumou178/GoPanel/internal/repository/proxy"
	"cnb.cool/liumou178/GoPanel/internal/repository/sshhost"
	"cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	"cnb.cool/liumou178/GoPanel/internal/repository/upstream"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	systemchecksvc "cnb.cool/liumou178/GoPanel/internal/service/systemcheck"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Service 首页仪表盘统计服务。
type Service struct {
	// nodes 多主机节点能力（体检总览用；nil = 单机部署，总览只含本机）
	nodes    systemchecksvc.NodeLister
	mu       sync.Mutex
	cached   *dashboarddata.Summary
	cachedAt time.Time
	// inflight 正在采集时非 nil：并发请求等待同一次采集，避免缓存过期瞬间
	// 每个卡片各跑一遍二十余次 COUNT。
	inflight chan struct{}
	// lastErr 最近一次采集失败的原因（等待方据此返回，而不是无限重试）
	lastErr error
}

// New 创建仪表盘统计服务。
func New() *Service { return &Service{} }

// Summary 统计首页各业务资源数量。
//
// 数据库资源任一统计失败即整体返回错误，避免首页展示误导性数据；
// 容器引擎未安装或全部不可达时单独降级（Available=false，数值为 0），
// 不阻断其余统计——Docker 是可选能力，首页不应因它整体报错。
//
// 结果带 30 秒缓存：首页多卡片可能同时请求，避免重复跑十余次 COUNT。
// 缓存过期瞬间用 inflight 合并并发采集（single-flight），失败最多再等一轮。
func (s *Service) Summary() (*dashboarddata.Summary, error) {
	for attempt := 0; attempt < 2; attempt++ {
		s.mu.Lock()
		if s.cached != nil && time.Since(s.cachedAt) < summaryCacheTTL {
			out := *s.cached
			s.mu.Unlock()
			return &out, nil
		}
		if s.inflight == nil {
			done := make(chan struct{})
			s.inflight = done
			s.mu.Unlock()
			summary, err := s.collectSummary()
			s.mu.Lock()
			if err == nil {
				s.cached, s.cachedAt = summary, time.Now()
			}
			s.lastErr = err
			s.inflight = nil
			close(done)
			s.mu.Unlock()
			if err != nil {
				return nil, err
			}
			out := *summary
			return &out, nil
		}
		// 已有请求在采集：等它结束后重新判定（命中缓存则直接返回）
		done := s.inflight
		s.mu.Unlock()
		<-done
	}
	s.mu.Lock()
	err := s.lastErr
	s.mu.Unlock()
	if err == nil {
		err = fmt.Errorf(`仪表盘统计暂不可用`)
	}
	return nil, err
}

// summaryCacheTTL 首页汇总缓存时长。
const summaryCacheTTL = 30 * time.Second

// collectSummary 实际统计首页各业务资源数量。
func (s *Service) collectSummary() (*dashboarddata.Summary, error) {
	out := &dashboarddata.Summary{}
	var err error
	if out.Proxies, err = proxy.New().Count(nil); err != nil {
		return nil, err
	}
	if out.Certificates, err = certificate.New().Count(nil); err != nil {
		return nil, err
	}
	if out.ExpiredCertificates, err = certificate.New().CountExpired(); err != nil {
		return nil, err
	}
	if out.Upstreams, err = upstream.NewUpstream().Count(nil); err != nil {
		return nil, err
	}
	if out.BackendNodes, err = upstream.NewNode().Count(nil); err != nil {
		return nil, err
	}
	// 在线 = online=on；离线 = 总数 - 在线（off / unknown 一并计入，保证与总数守恒）
	on := `on`
	if out.BackendNodesOnline, err = upstream.NewNode().Count(&upstreamdata.NodeQueryRequest{Online: &on}); err != nil {
		return nil, err
	}
	out.BackendNodesOffline = out.BackendNodes - out.BackendNodesOnline
	if out.HostNodes, err = hostnode.New().Count(nil); err != nil {
		return nil, err
	}
	// 主机节点在线/离线与待审批申请：首页卡片据此给出「几台在线、几台等审批」
	online := hostnodedata.StatusOnline
	if out.HostNodesOnline, err = hostnode.New().Count(&hostnodedata.QueryRequest{Status: &online}); err != nil {
		return nil, err
	}
	out.HostNodesOffline = out.HostNodes - out.HostNodesOnline
	if out.HostNodeApplies, err = hostnode.New().CountPendingApplies(); err != nil {
		return nil, err
	}
	if out.SSHHosts, err = sshhost.New().Count(nil); err != nil {
		return nil, err
	}
	if out.DNSAccounts, err = dnsaccount.New().Count(nil); err != nil {
		return nil, err
	}
	if out.DNSAccountsOK, out.DNSAccountsFail, err = dnsAccountStatusCount(); err != nil {
		return nil, err
	}
	if out.Databases, err = database.New().Count(nil); err != nil {
		return nil, err
	}
	// 应用数据库 = 纳管实例内的库记录合计（不是商店收录应用数，也不是实例数）
	if out.AppDatabases, err = database.CountLibraries(); err != nil {
		return nil, err
	}
	if out.InstalledApps, err = storeinstalled.New().Count(nil); err != nil {
		return nil, err
	}
	if err = fillAIStats(out); err != nil {
		return nil, err
	}
	s.fillDockerStats(out)
	return out, nil
}

// fillAIStats 补充 AI 平台资产统计（首页「AI 平台」「AI 平台账户」卡片）。
//
// 正常 / 异常口径与 AI 账户页一致（ok / failed）；未检测不在这里算，
// 由前端用「总数 - ok - failed」推导，避免两端口径分叉。
func fillAIStats(out *dashboarddata.Summary) error {
	repo := aiassetrepo.New()
	var err error
	if out.AIPlatforms, err = repo.CountPlatforms(); err != nil {
		return err
	}
	if out.AIAccounts, err = repo.CountAccounts(); err != nil {
		return err
	}
	if out.AIAccountsOK, err = repo.CountAccountsByHealth(aiassetdata.HealthOK); err != nil {
		return err
	}
	if out.AIAccountsFail, err = repo.CountAccountsByHealth(aiassetdata.HealthFailed); err != nil {
		return err
	}
	return nil
}

// fillDockerStats 补充全部容器引擎的容器 / 镜像合计；全部不可用时置 Available=false。
//
// 单个引擎失败在容器服务内部降级，这里只关心最终合计；端点集合不可用
// （未安装引擎 / 配置错误）时首页容器数据置零，不阻断其余统计。
func (s *Service) fillDockerStats(out *dashboarddata.Summary) {
	counts, err := containersvc.Svc.AggregateCounts()
	if err != nil {
		logger.Warn(`查询容器引擎统计失败，首页容器数据置零`, zap.Error(err))
		return
	}
	out.ContainerEngines = int64(counts.Engines)
	out.ContainerEnginesUp = int64(counts.Available)
	out.DockerAvailable = counts.Available > 0
	out.DockerContainers = int64(counts.Containers)
	out.DockerRunning = int64(counts.ContainersRunning)
	out.DockerImages = int64(counts.Images)
}

// dnsAccountStatusCount DNS 账号连接检测正常 / 失败计数（unknown=未检测不计入）。
func dnsAccountStatusCount() (ok, fail int64, err error) {
	stOK, stFail := dnsaccountdata.ConnStatusOK, dnsaccountdata.ConnStatusFail
	if ok, err = dnsaccount.New().Count(&dnsaccountdata.QueryRequest{ConnStatus: &stOK}); err != nil {
		return 0, 0, err
	}
	if fail, err = dnsaccount.New().Count(&dnsaccountdata.QueryRequest{ConnStatus: &stFail}); err != nil {
		return 0, 0, err
	}
	return ok, fail, nil
}
