// Package proxy 反向代理业务编排（不含 HTTP 语义）。
//
// 迁移自 backend/service/proxy_service.go：
// 绑定事务经 repository Tx 聚合方法，端点冲突/证书引用/视图逻辑见同包文件。
package proxy

import (
	"fmt"
	"strings"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	"cnb.cool/liumou.site/GoPanel/internal/repository/certificate"
	"cnb.cool/liumou.site/GoPanel/internal/repository/proxy"
	"cnb.cool/liumou.site/GoPanel/internal/repository/upstream"
	configsyncsvc "cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/configsync"
	websvcsrv "cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/webserver"
	upsvc "cnb.cool/liumou.site/GoPanel/internal/service/upstream"

	"go.uber.org/zap"
)

// ListItem 列表项：代理基本信息 + 绑定上游数 + dial 汇总。
type ListItem struct {
	proxydata.ReverseProxy        // 内嵌反向代理基础字段
	UpstreamCount          int64  `json:"upstream_count"` // 绑定的上游数量
	Dial                   string `json:"dial"`           // 关联上游的 dial 地址汇总
}

// Service 反向代理服务。
type Service struct {
	repo  *proxy.Repo            // 反向代理主表仓储
	bind  *proxy.BindRepo        // 上游绑定关系仓储
	cert  *certificate.Repo      // 证书仓储（校验证书引用）
	up    *upstream.UpstreamRepo // 上游节点仓储
	upsvc *upsvc.Service         // 上游服务（批量查询 dial 详情）
}

// New 创建反向代理服务。
func New() *Service {
	return &Service{
		repo:  proxy.New(),
		bind:  proxy.NewBind(),
		cert:  certificate.New(),
		up:    upstream.NewUpstream(),
		upsvc: upsvc.New(),
	}
}

// List 分页查询反向代理（绑定数与 dial 批量带出，避免 N+1）。
func (s *Service) List(req *proxydata.QueryRequest) ([]ListItem, int64, error) {
	rows, total, err := s.repo.List(req)
	if err != nil {
		return nil, 0, err
	}
	result := make([]ListItem, 0, len(rows))
	if len(rows) == 0 {
		return result, total, nil
	}
	proxyIDs := make([]uint, 0, len(rows))
	certIDs := make([]uint, 0, len(rows))
	for _, row := range rows {
		proxyIDs = append(proxyIDs, row.Id)
		if row.SslCertId > 0 {
			certIDs = append(certIDs, row.SslCertId)
		}
	}
	certNames := s.certNames(certIDs)
	counts, err := s.bind.CountByProxyIds(proxyIDs)
	if err != nil {
		return nil, 0, err
	}
	dialMap, err := s.dialsByProxyIDs(proxyIDs)
	if err != nil {
		return nil, 0, err
	}
	for _, row := range rows {
		row.SslCertName = certNames[row.SslCertId]
		result = append(result, ListItem{
			ReverseProxy:  *row,
			UpstreamCount: counts[row.Id],
			Dial:          dialMap[row.Id],
		})
	}
	return result, total, nil
}

// Create 新增网站（反向代理/静态网站/子网站/TCP-UDP 代理）并保存上游绑定（同一事务）。
func (s *Service) Create(m *proxydata.ReverseProxy, binds []proxydata.BindItem) error {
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
	if err := s.checkEndpointConflict(m, 0); err != nil {
		return err
	}
	if err := s.repo.TxCreate(m, binds); err != nil {
		return err
	}
	if err := s.SyncSiteAuthFile(m); err != nil {
		logger.Warn(`同步站点授权文件失败`, zap.Uint(`proxy_id`, m.Id), zap.Error(err))
	}
	return nil
}

// Update 编辑网站并重建上游绑定（同一事务）。
// 站点此前已落盘（ConfFile 非空）时自动重新落盘到原目标，保证配置与数据库一致。
func (s *Service) Update(id uint, m *proxydata.ReverseProxy, binds []proxydata.BindItem) error {
	prev, err := s.repo.GetBy(&proxydata.QueryRequest{ID: &id})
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
	m.Id = id
	if err := s.PrepareAuthUsers(m, prev); err != nil {
		return err
	}
	if err := s.checkCertRef(m); err != nil {
		return err
	}
	if err := s.checkEndpointConflict(m, id); err != nil {
		return err
	}
	// 沿用已落盘的部署记录（部署目标不由编辑表单修改）
	m.ConfFile = prev.ConfFile
	m.DeployTarget = prev.DeployTarget
	if err := s.repo.TxUpdate(id, m, binds); err != nil {
		return err
	}
	if err := s.SyncSiteAuthFile(m); err != nil {
		logger.Warn(`同步站点授权文件失败`, zap.Uint(`proxy_id`, m.Id), zap.Error(err))
	}
	if prev.ConfFile != `` {
		if _, err := websvcsrv.ApplySite(m, prev.DeployTarget); err != nil {
			logger.Warn(`站点重新落盘失败`,
				zap.Uint(`proxy_id`, m.Id), zap.String(`target`, prev.DeployTarget), zap.Error(err))
			return fmt.Errorf(`站点配置已保存，但重新落盘失败: %w`, err)
		}
	}
	return nil
}

// Delete 删除反向代理（绑定关系同事务删除，不留孤儿绑定）。
// 已落盘的站点配置文件一并删除并重载目标服务（失败仅记日志，不阻断删除）。
func (s *Service) Delete(id uint) error {
	if m, err := s.repo.GetBy(&proxydata.QueryRequest{ID: &id}); err == nil {
		s.RemoveSiteAuthFile(m)
		websvcsrv.RemoveSiteFile(m.ConfFile, m.DeployTarget)
	}
	return s.repo.TxDelete(id)
}

// RemoveSiteAuthFile 清理站点的授权访问文件（删除站点时调用）。
func (s *Service) RemoveSiteAuthFile(m *proxydata.ReverseProxy) {
	configsyncsvc.ConfigSyncSvc.RemoveSiteAuthFile(m)
}

// MarkDeployed 记录站点配置的落盘位置（Apply 动作成功后回写）。
func (s *Service) MarkDeployed(id uint, confFile, deployTarget string) error {
	m, err := s.repo.GetBy(&proxydata.QueryRequest{ID: &id})
	if err != nil {
		return err
	}
	m.ConfFile = confFile
	m.DeployTarget = deployTarget
	return s.repo.Update(m)
}

// View 查看网站详情（含绑定的上游列表及在线状态）。
func (s *Service) View(id uint) (*proxydata.ReverseProxy, []*proxydata.UpstreamItem, error) {
	m, err := s.repo.GetBy(&proxydata.QueryRequest{ID: &id})
	if err != nil {
		return nil, nil, err
	}
	m.AuthUserNames = authUserNames(m)
	binds, err := s.bind.ListByProxy(id)
	if err != nil {
		return nil, nil, err
	}
	items, err := s.UpstreamViews(binds)
	if err != nil {
		return nil, nil, err
	}
	if m.SslCertId > 0 {
		m.SslCertName = s.certNames([]uint{m.SslCertId})[m.SslCertId]
	}
	return m, items, nil
}

// validateSite 按网站类型校验必填字段。
func validateSite(m *proxydata.ReverseProxy) error {
	if m.Type != `` && !proxydata.ValidSiteType(m.Type) {
		return berrors.ErrInvalidInput
	}
	switch m.Type {
	case proxydata.SiteTypeStatic:
		if len(strings.TrimSpace(m.SiteDir)) == 0 {
			return berrors.ErrInvalidInput
		}
	case proxydata.SiteTypeTCP:
		if m.ProxyProtocol != `tcp` && m.ProxyProtocol != `udp` {
			return berrors.ErrInvalidInput
		}
		if len(strings.TrimSpace(m.ProxyTarget)) == 0 {
			return berrors.ErrInvalidInput
		}
	case proxydata.SiteTypeSub:
		if m.PathPrefix() == `/` {
			return berrors.ErrInvalidInput
		}
	}
	return nil
}
