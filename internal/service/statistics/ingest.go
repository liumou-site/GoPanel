// ingest.go 上报数据的接收与聚合（统计端唯一的写入口）。
//
// 幂等口径（事件由服务端判定，客户端说了不算）：
//   - 首次见到该安装 ID → 安装事件（install_count=1，first_at 落当天）；
//   - 已知安装 ID 且版本号变了 → 升级事件（upgrade_count+1，刷新 version）；
//   - 其余上报（含 heartbeat）→ 只刷新 last_seen，不动任何计数。
//
// 这样即便主程序每次启动都上报一次心跳，安装次数也不会被刷高。
package statistics

import (
	"fmt"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
)

// DefaultAppKey 默认产品键（主程序未声明时不带该字段）。
const DefaultAppKey = `gopanel`

// maxReportApps 单次上报接收的应用条目上限（防超大请求体撑爆表）。
const maxReportApps = 500

// Ingest 处理一次上报，返回统计端判定后的事件类型。
func (s *Service) Ingest(req *statdata.ReportRequest, clientIP string) (*statdata.ReportResult, error) {
	installID := strings.TrimSpace(req.InstallID)
	if strings.Compare(installID, ``) == 0 {
		return nil, ErrInstallIDRequired
	}
	now := util.ToUint(time.Now().Unix())
	row, err := s.repo.GetInstallation(installID)
	if err != nil {
		return nil, fmt.Errorf(`读取实例记录失败: %w`, err)
	}
	event := string(statdata.EventHeartbeat)
	if row == nil {
		row = newInstallation(req, installID, clientIP, now)
		event = string(statdata.EventInstall)
		if err = s.repo.CreateInstallation(row); err != nil {
			// 并发首报：唯一键冲突说明另一请求已建档，退回更新路径（幂等）
			if existing, gerr := s.repo.GetInstallation(installID); gerr == nil && existing != nil {
				row = existing
				event = string(statdata.EventHeartbeat)
			} else {
				return nil, fmt.Errorf(`写入实例记录失败: %w`, err)
			}
		}
	}
	if strings.Compare(event, string(statdata.EventInstall)) != 0 {
		event = mergeInstallation(row, req, clientIP, now)
		if err = s.repo.UpdateInstallation(row); err != nil {
			return nil, fmt.Errorf(`更新实例记录失败: %w`, err)
		}
	}
	if err = s.syncApps(installID, req.Apps, now); err != nil {
		return nil, fmt.Errorf(`同步应用清单失败: %w`, err)
	}
	return &statdata.ReportResult{Accepted: true, InstallID: installID, Event: event}, nil
}

// newInstallation 按首报内容构造实例记录。
func newInstallation(req *statdata.ReportRequest, installID, clientIP string, now uint) *statdata.Installation {
	version := trimLimit(req.Version, 64)
	return &statdata.Installation{
		InstallID:    installID,
		AppKey:       appKeyOf(req.AppKey),
		Version:      version,
		Channel:      trimLimit(req.Channel, 32),
		OS:           trimLimit(req.OS, 32),
		Arch:         trimLimit(req.Arch, 32),
		Package:      trimLimit(req.Package, 32),
		FirstVersion: version,
		InstallCount: 1,
		AppCount:     countValidApps(req.Apps),
		LastIP:       clientIP,
		FirstAt:      now,
		LastSeen:     now,
	}
}

// mergeInstallation 把本次上报合并进已有记录，返回判定后的事件类型。
func mergeInstallation(row *statdata.Installation, req *statdata.ReportRequest, clientIP string, now uint) string {
	event := string(statdata.EventHeartbeat)
	version := trimLimit(req.Version, 64)
	// 升级判定放在最前：版本变化后下面所有字段刷新才是「新版本的事实」
	if strings.Compare(version, ``) != 0 && strings.Compare(version, row.Version) != 0 {
		row.UpgradeCount++
		event = string(statdata.EventUpgrade)
		if req.UpgradeFailed {
			row.UpgradeFailedCount++
		}
	}
	if strings.Compare(version, ``) != 0 {
		row.Version = version
	}
	if strings.Compare(row.FirstVersion, ``) == 0 {
		row.FirstVersion = version
	}
	if req.UpgradeFailed && strings.Compare(event, string(statdata.EventUpgrade)) != 0 {
		row.UpgradeFailedCount++
	}
	setIfNotEmpty(&row.AppKey, appKeyOf(req.AppKey))
	setIfNotEmpty(&row.Channel, trimLimit(req.Channel, 32))
	setIfNotEmpty(&row.OS, trimLimit(req.OS, 32))
	setIfNotEmpty(&row.Arch, trimLimit(req.Arch, 32))
	setIfNotEmpty(&row.Package, trimLimit(req.Package, 32))
	row.AppCount = countValidApps(req.Apps)
	row.LastIP = clientIP
	row.LastSeen = now
	return event
}

// syncApps 同步该实例的应用清单：先幂等写入，再删除已不存在的应用行。
func (s *Service) syncApps(installID string, apps []statdata.ReportApp, now uint) error {
	rows := make([]*statdata.AppInstall, 0, len(apps))
	keep := make([]string, 0, len(apps))
	seen := make(map[string]struct{}, len(apps))
	for _, app := range apps {
		ident := statdata.NormalizeAppIdent(app.Ident)
		if strings.Compare(ident, ``) == 0 {
			continue
		}
		if _, dup := seen[ident]; dup {
			continue
		}
		seen[ident] = struct{}{}
		keep = append(keep, ident)
		rows = append(rows, &statdata.AppInstall{
			AppIdent:  ident,
			AppName:   trimLimit(app.Name, 160),
			RepoKey:   trimLimit(app.RepoKey, 120),
			Version:   trimLimit(app.Version, 64),
			InstallID: installID,
			Installed: now,
			Updated:   now,
		})
	}
	if err := s.repo.UpsertAppInstall(rows); err != nil {
		return fmt.Errorf(`写入应用清单失败: %w`, err)
	}
	if err := s.repo.DeleteAppInstallExcept(installID, keep); err != nil {
		return fmt.Errorf(`清理已卸载应用失败: %w`, err)
	}
	return nil
}

// countValidApps 统计有效应用条目数（与 syncApps 的过滤口径一致）。
func countValidApps(apps []statdata.ReportApp) uint {
	if len(apps) > maxReportApps {
		apps = apps[:maxReportApps]
	}
	seen := make(map[string]struct{}, len(apps))
	for _, app := range apps {
		if ident := statdata.NormalizeAppIdent(app.Ident); strings.Compare(ident, ``) != 0 {
			seen[ident] = struct{}{}
		}
	}
	return uint(len(seen))
}

// appKeyOf 产品键兜底。
func appKeyOf(value string) string {
	if key := trimLimit(value, 64); strings.Compare(key, ``) != 0 {
		return key
	}
	return DefaultAppKey
}

// setIfNotEmpty 仅当新值非空时覆盖（缺字段的上报不该把已有事实抹掉）。
func setIfNotEmpty(dst *string, value string) {
	if strings.Compare(value, ``) != 0 {
		*dst = value
	}
}

// trimLimit 去空白并截断到给定长度（防止超长内容撑坏列宽）。
func trimLimit(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) > limit {
		return value[:limit]
	}
	return value
}
