// Package proxy 反向代理业务编排（不含 HTTP 语义）。
//
// 迁移自 backend/service/proxy_service.go：
// 绑定事务经 repository Tx 聚合方法，端点冲突/证书引用/视图逻辑见同包文件。
package proxy

import (
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	proxyserverdata "cnb.cool/liumou178/GoPanel/internal/model/proxyserver"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/repository/certificate"
	"cnb.cool/liumou178/GoPanel/internal/repository/proxy"
	"cnb.cool/liumou178/GoPanel/internal/repository/upstream"
	configsyncsvc "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"
	websvcsrv "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"
	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"

	"go.uber.org/zap"
)

// ListItem 列表项：代理基本信息 + 绑定上游的 dial 汇总。
type ListItem struct {
	proxydata.ReverseProxy        // 内嵌反向代理基础字段（含 upstream_uuid 单上游绑定）
	Dial                   string `json:"dial"` // 关联上游的 dial 地址汇总
}

// Service 反向代理服务。
type Service struct {
	repo  *proxy.Repo            // 反向代理主表仓储
	cert  *certificate.Repo      // 证书仓储（校验证书引用）
	up    *upstream.UpstreamRepo // 上游节点仓储
	upsvc *upsvc.Service         // 上游服务（批量查询 dial 详情）
}

// New 创建反向代理服务。
func New() *Service {
	return &Service{
		repo:  proxy.New(),
		cert:  certificate.New(),
		up:    upstream.NewUpstream(),
		upsvc: upsvc.New(),
	}
}

// List 分页查询反向代理（绑定上游的 dial 批量带出，避免 N+1）。
func (s *Service) List(req *proxydata.QueryRequest) ([]ListItem, int64, error) {
	rows, total, err := s.repo.List(req)
	if err != nil {
		return nil, 0, err
	}
	result := make([]ListItem, 0, len(rows))
	if len(rows) == 0 {
		return result, total, nil
	}
	proxyUuids := make([]string, 0, len(rows))
	certUuids := make([]string, 0, len(rows))
	for _, row := range rows {
		proxyUuids = append(proxyUuids, row.Uuid)
		if strings.Compare(row.SslCertUuid, ``) != 0 {
			certUuids = append(certUuids, row.SslCertUuid)
		}
	}
	certNames := s.certNames(certUuids)
	dialMap, err := s.dialsByProxyUuids(proxyUuids)
	if err != nil {
		return nil, 0, err
	}
	for _, row := range rows {
		row.SslCertName = certNames[row.SslCertUuid]
		result = append(result, ListItem{
			ReverseProxy: *row,
			Dial:         dialMap[row.Uuid],
		})
	}
	return result, total, nil
}

// defaultTargetKey 兜底选择目标：首个运行中且可写的已安装服务，退而求首个已安装。
func defaultTargetKey() string {
	firstInstalled := ``
	for _, t := range websvcsrv.Targets() {
		if !t.Installed {
			continue
		}
		if t.Running && t.Writable {
			return t.Key
		}
		if strings.Compare(firstInstalled, ``) == 0 {
			firstInstalled = t.Key
		}
	}
	return firstInstalled
}

// checkSitePrerequisites 落库前的目标与站点资源前置校验，保证建站阶段失败时
// 数据库和磁盘都不会留下半成品。
func (s *Service) checkSitePrerequisites(m *proxydata.ReverseProxy, targetKey string) error {
	if err := checkSiteTarget(targetKey); err != nil {
		return err
	}
	if m.Type == proxydata.SiteTypeStatic {
		if err := checkStaticSiteRoot(targetKey, m.SiteDir); err != nil {
			return err
		}
	}
	if err := checkSslAuto(m, targetKey); err != nil {
		return err
	}
	if err := checkSslCertRequired(m, targetKey); err != nil {
		return err
	}
	if err := checkLayer4Support(m, targetKey); err != nil {
		return err
	}
	// 自动签发不引用面板证书，跳过证书挂载预检
	if !m.SslAuto.IsOn() {
		if err := checkCertMount(targetKey, m.SslCertUuid); err != nil {
			return err
		}
	}
	return s.checkUpstreamReachability(m, targetKey)
}

// Create 新增网站（反向代理/静态网站/子网站/TCP-UDP 代理）。
// 反向代理/子网站经 upstream_uuid 至多绑定一个上游组（与 nginx proxy_pass
// 单目标语义对齐，多后端由上游组内的节点绑定承载）；库与磁盘同步：创建成功后
// 立即渲染写出目标服务并重载（建站即生效），写盘失败回滚建站记录——
// 数据库不保留没有配置文件的站点。
func (s *Service) Create(m *proxydata.ReverseProxy) error {
	if len(strings.TrimSpace(m.Name)) == 0 {
		return berrors.ErrInvalidInput
	}
	if err := validateSite(m); err != nil {
		return err
	}
	m.ApplyDefaults()
	if err := s.PrepareAuthUsers(m, nil); err != nil {
		return err
	}
	if err := s.checkCertRef(m); err != nil {
		return err
	}
	if err := s.checkUpstreamRef(m); err != nil {
		return err
	}
	if err := s.checkEndpointConflict(m, ``); err != nil {
		return err
	}
	targetKey := strings.TrimSpace(m.DeployTarget)
	if strings.Compare(targetKey, ``) == 0 {
		targetKey = defaultTargetKey()
	}
	if err := validateAdvancedForTarget(m, targetKey); err != nil {
		return err
	}
	// 落盘目标的前置校验放在落库之前：目标不可用时，建站记录不该先生成再回滚
	// （回滚一出错就留下一个永远写不出配置的草稿）。测试环境（diskApply=false）
	// 不写盘，也就没有目标可校验，跳过。
	if diskApply {
		if err := s.checkSitePrerequisites(m, targetKey); err != nil {
			return err
		}
	}
	if err := s.repo.Create(m); err != nil {
		return err
	}
	if !diskApply {
		return nil // 测试环境：不写真实 Web 服务配置，记录按草稿保留
	}
	res, err := websvcsrv.ApplySite(m, targetKey)
	if err != nil {
		if derr := s.repo.TxDelete(m.Uuid); derr != nil {
			logger.Warn(`回滚建站记录失败`, zap.String(`proxy_uuid`, m.Uuid), zap.Error(derr))
		}
		return siteApplyFailed(`站点配置写盘失败，已撤销建站`, targetKey, err)
	}
	m.ConfFile = res.ConfFile
	m.DeployTarget = res.Target
	return s.repo.Update(m)
}

// Update 编辑网站（上游绑定即 upstream_uuid 单值字段），随后按同步模型即时重写站点配置并重载。
// 目标沿用已落盘记录（DeployTarget 不由编辑表单修改）；遗留草稿（从未写盘）支持
// 补选目标首次写出。站点改名时清理旧命名文件，避免残留生效配置。
func (s *Service) Update(uuid string, m *proxydata.ReverseProxy) error {
	prev, err := s.repo.GetBy(&proxydata.QueryRequest{Uuid: uuid})
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(m.Name)) == 0 {
		return berrors.ErrInvalidInput
	}
	if err := validateSite(m); err != nil {
		return err
	}
	m.ApplyDefaults()
	m.Id = prev.Id
	m.Uuid = uuid
	if err := s.PrepareAuthUsers(m, prev); err != nil {
		return err
	}
	if err := s.checkCertRef(m); err != nil {
		return err
	}
	if err := s.checkUpstreamRef(m); err != nil {
		return err
	}
	if err := s.checkEndpointConflict(m, uuid); err != nil {
		return err
	}
	targetKey := prev.DeployTarget
	if strings.Compare(targetKey, ``) == 0 {
		targetKey = strings.TrimSpace(m.DeployTarget)
	}
	if strings.Compare(targetKey, ``) == 0 {
		targetKey = defaultTargetKey()
	}
	if err := validateAdvancedForTarget(m, targetKey); err != nil {
		return err
	}
	// 目标不可用时先拦下再落库：编辑保存后才失败，用户改的东西就白填了。
	// 判据与建站同源（checkSiteTarget），提示口径不会出现第二种。
	if diskApply {
		if err := s.checkSitePrerequisites(m, targetKey); err != nil {
			return err
		}
	}
	m.ConfFile = prev.ConfFile
	m.DeployTarget = targetKey
	if err := s.repo.Update(m); err != nil {
		return err
	}
	if err := s.SyncSiteAuthFile(m); err != nil {
		logger.Warn(`同步站点授权文件失败`, zap.String(`proxy_uuid`, m.Uuid), zap.Error(err))
	}
	if !diskApply {
		return nil // 测试环境：不写真实 Web 服务配置
	}
	res, err := websvcsrv.ApplySite(m, targetKey)
	if err != nil {
		return siteApplyFailed(`站点配置已保存，但写盘失败`, targetKey, err)
	}
	m.ConfFile = res.ConfFile
	m.DeployTarget = res.Target
	if err := s.repo.Update(m); err != nil {
		return err
	}
	// 站点改名 / 改主域名导致文件名或片段路径变化：清理旧主文件与旧片段并补充重载
	if websvcsrv.CleanupStaleSiteFiles(targetKey, prev, m) {
		_ = websvcsrv.ReloadByKey(targetKey)
	}
	return nil
}

// Delete 删除反向代理（绑定关系同事务删除，不留孤儿绑定）。
// 已落盘的站点配置文件（含 1Panel 布局的反代片段）一并删除并重载目标服务
// （失败仅记日志，不阻断删除）。
func (s *Service) Delete(uuid string) error {
	if m, err := s.repo.GetBy(&proxydata.QueryRequest{Uuid: uuid}); err == nil {
		s.RemoveSiteAuthFile(m)
		websvcsrv.RemoveSiteFile(m.ConfFile, m.DeployTarget, m)
	}
	return s.repo.TxDelete(uuid)
}

// RemoveSiteAuthFile 清理站点的授权访问文件（删除站点时调用）。
func (s *Service) RemoveSiteAuthFile(m *proxydata.ReverseProxy) {
	configsyncsvc.ConfigSyncSvc.RemoveSiteAuthFile(m)
}

// View 查看网站详情（含绑定的单个上游项及在线状态）。
func (s *Service) View(uuid string) (*proxydata.ReverseProxy, *proxydata.UpstreamItem, error) {
	m, err := s.repo.GetBy(&proxydata.QueryRequest{Uuid: uuid})
	if err != nil {
		return nil, nil, err
	}
	m.AuthUserNames = authUserNames(m)
	upstream, err := s.UpstreamView(m.UpstreamUuid)
	if err != nil {
		return nil, nil, err
	}
	if strings.Compare(m.SslCertUuid, ``) != 0 {
		m.SslCertName = s.certNames([]string{m.SslCertUuid})[m.SslCertUuid]
	}
	return m, upstream, nil
}

// GatewayDetail 返回站点当前落盘目标的 Web 网关服务详情与性能快照。
func (s *Service) GatewayDetail(uuid string) (proxyserverdata.GatewayDetail, error) {
	m, err := s.repo.GetBy(&proxydata.QueryRequest{Uuid: uuid})
	if err != nil {
		return proxyserverdata.GatewayDetail{}, err
	}
	return websvcsrv.GatewayDetail(m.DeployTarget, m.ListenPort), nil
}
