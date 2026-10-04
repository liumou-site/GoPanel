// sitesync.go 站点库与 Web 服务配置的双向同步。
//
// 数据模型（借鉴 1Panel：建站即写盘，库即事实）：
//   - 磁盘 → 库：启动 / 手动扫描已安装的 Web 服务站点配置，解析出的站点按
//     （deploy_target + conf_file）键入库；面板外创建的配置（手工 / 其他工具）
//     自动纳管，文件被外部删除时对应记录一并清理。
//   - 库 → 磁盘：面板新增 / 编辑站点即时渲染写出并重载（见 proxy.go
//     Create / Update），启停 = 配置文件改名 .disabled（见 webserver.SetSiteEnabled）。
//
// 解析链路：nginx 系走 servicemgr 轻量解析（站点片段目录 *.conf，主配置内嵌
// 的 server 块无法按站点粒度管理、跳过计数）；caddy 走官方 caddyfile 解析器
// （见 caddysync.go），主配置内嵌站点在扫描时拆分迁移为片段文件后一并纳管。
package proxy

import (
	"os"
	"strings"
	"sync"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	servicemgrdata "cnb.cool/liumou.site/GoPanel/internal/model/servicemgr"
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"
	upstreamrepo "cnb.cool/liumou.site/GoPanel/internal/repository/upstream"
	websvcsrv "cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/webserver"

	"go.uber.org/zap"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
)

// scanRemark 扫描导入记录的备注标记：仅这类记录在后续扫描中按磁盘刷新字段，
// 面板创建的站点以库为源头（面板负责渲染写盘），扫描不反向覆盖。
const scanRemark = `扫描导入`

// syncMu 串行化同步（启动扫描与手动刷新可能并发）。
var syncMu sync.Mutex

// diskApply 库 → 磁盘即时写盘开关：server 端到端测试环境下关闭，
// 避免测试建站真实写入本机 Web 服务配置并重载。
var diskApply = true

// SetDiskApply 切换即时写盘（仅测试注入使用）。
func SetDiskApply(v bool) { diskApply = v }

// SiteSyncResult 扫描同步结果（手动刷新接口返回）。
type SiteSyncResult struct {
	Targets  int      `json:"targets"`  // 扫描的目标服务数
	Imported int      `json:"imported"` // 新入库站点数
	Updated  int      `json:"updated"`  // 字段有更新的记录数
	Removed  int      `json:"removed"`  // 配置文件已消失而清理的记录数
	Migrated int      `json:"migrated"` // 从主配置拆分为片段文件的 caddy 站点数
	Skipped  int      `json:"skipped"`  // 无法按站点粒度纳管而跳过的站点数
	Errors   []string `json:"errors"`   // 各目标扫描错误
}

// SyncSites 扫描全部已安装 Web 服务的站点并同步到库，返回结果摘要。
func (s *Service) SyncSites() *SiteSyncResult {
	syncMu.Lock()
	defer syncMu.Unlock()
	result := &SiteSyncResult{}
	for _, target := range websvcsrv.Targets() {
		if !target.Installed {
			continue
		}
		result.Targets++
		if err := s.syncTarget(target, result); err != nil {
			result.Errors = append(result.Errors, target.Key+`: `+err.Error())
		}
	}
	logger.Info(`站点扫描同步完成`,
		zap.Int(`targets`, result.Targets), zap.Int(`imported`, result.Imported),
		zap.Int(`updated`, result.Updated), zap.Int(`removed`, result.Removed),
		zap.Int(`migrated`, result.Migrated), zap.Int(`skipped`, result.Skipped),
		zap.Strings(`errors`, result.Errors))
	return result
}

// SyncSitesSilently 启动扫描入口：仅记日志，不向调用方抛错。
func (s *Service) SyncSitesSilently() {
	s.SyncSites()
}

// syncTarget 同步单个目标服务（解析站点 + 入库 + 清理失效记录）。
func (s *Service) syncTarget(target *websvcsrv.Target, result *SiteSyncResult) error {
	var sites []servicemgrdata.SiteInfo
	if target.Kind == websvcsrv.KindCaddy {
		var err error
		sites, err = s.scanCaddyTarget(target, result)
		if err != nil {
			return err
		}
	} else {
		cfg := servicemgrConfig(target)
		if cfg == nil {
			return nil // 未探测到配置总览（未运行 / 目录缺失），不视为错误
		}
		dirs := hostSiteDirs(cfg)
		for _, site := range cfg.Sites {
			hostPath := resolveHostPath(cfg, site.Source)
			if hostPath == `` || !underAnyDir(hostPath, dirs) {
				// 主配置内嵌站点（nginx 主配置 server 块）无法按站点粒度纳管
				if site.Source != `` {
					result.Skipped++
				}
				continue
			}
			site.Source = hostPath
			sites = append(sites, site)
		}
	}

	discovered := map[string]bool{}
	for i := range sites {
		discovered[sites[i].Source] = true
		if err := s.upsertScannedSite(target, &sites[i], result); err != nil {
			result.Errors = append(result.Errors, target.Key+`: `+err.Error())
		}
	}
	s.removeMissingSites(target, discovered, result)
	return nil
}

// upsertScannedSite 把解析出的站点入库：按（deploy_target + conf_file）匹配更新，缺失则新建。
func (s *Service) upsertScannedSite(target *websvcsrv.Target,
	site *servicemgrdata.SiteInfo, result *SiteSyncResult) error {
	existing, err := s.repo.GetBy(&proxydata.QueryRequest{
		DeployTarget: strPtr(target.Key), ConfFile: strPtr(site.Source),
	})
	if err != nil && !errorsIsNotFound(err) {
		return err
	}
	if existing != nil {
		// 面板创建的站点不反向覆盖（库为源头）；仅扫描导入的记录按磁盘刷新
		if existing.Remark != scanRemark {
			return nil
		}
		changed := refreshScannedFields(existing, site)
		// 旧版扫描把 1Panel 反代站导入为无上游的静态记录：解析修复后按磁盘补建
		if count, cerr := s.bind.CountByProxy(existing.Uuid); cerr == nil && count == 0 && len(site.Upstreams) > 0 {
			if uerr := s.ensureScannedUpstream(existing, site.Upstreams); uerr != nil {
				return uerr
			}
			changed = true
		}
		if changed {
			if err := s.repo.Update(existing); err != nil {
				return err
			}
			result.Updated++
		}
		return nil
	}
	m := &proxydata.ReverseProxy{
		Name:         uniqueSiteName(s, siteFileName(site.Source)),
		Type:         siteTypeOf(site),
		Domain:       strings.Join(site.Domains, `,`),
		ListenPort:   firstPort(site.Listen),
		SiteDir:      firstNonEmptyItem(site.Roots),
		ConfFile:     site.Source,
		DeployTarget: target.Key,
		Status:       `enabled`,
		Remark:       scanRemark,
	}
	m.ApplyDefaults()
	// 反代站点（1Panel 等面板把后端拆在 include 片段里，解析已合并）连上游组、
	// 节点、绑定一并建档，纳管后 dial 与编辑可直接使用
	if len(site.Upstreams) > 0 {
		upstream := &upstreamdata.Upstream{Name: m.Name, Protocol: `http`}
		upstream.ApplyDefaults()
		if err := s.repo.TxCreateWithUpstream(m, upstream, scannedUpstreamNodes(site.Upstreams)); err != nil {
			return err
		}
		upstreamrepo.NewUpstream().UpdateStatus(upstream.Uuid, `online`, 0)
	} else if err := s.repo.Create(m); err != nil {
		return err
	}
	result.Imported++
	return nil
}

// removeMissingSites 清理配置文件已被外部删除的记录（停用记录跟踪 .disabled 路径，同样适用）。
func (s *Service) removeMissingSites(target *websvcsrv.Target,
	discovered map[string]bool, result *SiteSyncResult) {
	rows, _, err := s.repo.List(&proxydata.QueryRequest{DeployTarget: strPtr(target.Key), Size: -1})
	if err != nil {
		result.Errors = append(result.Errors, target.Key+`: `+err.Error())
		return
	}
	for _, row := range rows {
		if row.ConfFile == `` || discovered[row.ConfFile] {
			continue
		}
		if _, err := os.Stat(row.ConfFile); err == nil {
			continue // 文件仍在（如扫描未覆盖的片段文件），保留
		}
		if err := s.repo.Delete(&proxydata.QueryRequest{Uuid: row.Uuid}); err != nil {
			result.Errors = append(result.Errors, target.Key+`: 清理 `+row.Name+` 失败: `+err.Error())
			continue
		}
		logger.Info(`站点配置文件已消失，移除记录`,
			zap.String(`proxy_uuid`, row.Uuid), zap.String(`name`, row.Name), zap.String(`file`, row.ConfFile))
		result.Removed++
	}
}

// Toggle 启用 / 停用站点：改配置文件名（.disabled）+ 检查重载 + 回写库状态。
// 遗留草稿（从未写盘、conf_file 为空）仅翻库状态。
func (s *Service) Toggle(uuid string, active bool) (*proxydata.ReverseProxy, error) {
	m, err := s.repo.GetBy(&proxydata.QueryRequest{Uuid: uuid})
	if err != nil {
		return nil, err
	}
	if m.ConfFile == `` || !diskApply {
		// 草稿或测试环境：仅翻库状态
		if active {
			m.Status = `enabled`
		} else {
			m.Status = `disabled`
		}
		return m, s.repo.Update(m)
	}
	newPath, err := websvcsrv.SetSiteEnabled(m.ConfFile, m.DeployTarget, active)
	if err != nil {
		return nil, err
	}
	m.ConfFile = newPath
	if active {
		m.Status = `enabled`
	} else {
		m.Status = `disabled`
	}
	return m, s.repo.Update(m)
}
