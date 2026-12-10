// site_files.go 站点落盘文件的删除 / 清理与路径派生（从 apply.go 拆出以控制单文件行数）。
package webserver

import (
	"os"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	configsync "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"

	"go.uber.org/zap"
)

// RemoveSiteFile 删除站点落盘文件并重载目标服务（ConfFile 为空或目标不可用时静默跳过）。
// proxy 非 nil 且目标为 1Panel 布局时，同时清理 sites/<主域名>/proxy/<站点>.conf 反代片段。
func RemoveSiteFile(confFile, targetKey string, proxy *proxydata.ReverseProxy) {
	if strings.Compare(strings.TrimSpace(confFile), ``) == 0 {
		return
	}
	removed := false
	if err := os.Remove(confFile); err != nil {
		if !os.IsNotExist(err) {
			logger.Warn(`删除站点配置文件失败`, zap.String(`file`, confFile), zap.Error(err))
			return
		}
	} else {
		removed = true
	}
	if target := ResolveTarget(targetKey); target != nil && proxy != nil {
		if snippet := panelSnippetPathOf(target, proxy); strings.Compare(snippet, ``) != 0 && strings.Compare(snippet, confFile) != 0 {
			if err := os.Remove(snippet); err != nil {
				if !os.IsNotExist(err) {
					logger.Warn(`删除站点反代片段失败`, zap.String(`file`, snippet), zap.Error(err))
				}
			} else {
				removed = true
			}
		}
	}
	if !removed {
		return
	}
	target := ResolveTarget(targetKey)
	if target == nil {
		return
	}
	if err := reloadTarget(target); err != nil {
		logger.Warn(`站点配置删除后重载失败`,
			zap.String(`file`, confFile), zap.String(`target`, target.TargetKey()), zap.Error(err))
		return
	}
	logger.Info(`站点配置文件已删除并重载服务`, zap.String(`file`, confFile), zap.String(`target`, target.TargetKey()))
}

// CleanupStaleSiteFiles 站点编辑后清理改名 / 改域名遗留的旧落盘文件：
// 主文件路径变化删旧主文件；1Panel 布局下站点名或主域名变化导致反代片段
// 路径变化时删旧片段。返回是否删除过文件（调用方需补充重载）。
func CleanupStaleSiteFiles(targetKey string, prev, cur *proxydata.ReverseProxy) bool {
	target := ResolveTarget(targetKey)
	if target == nil {
		return false
	}
	removed := false
	if strings.Compare(prev.ConfFile, ``) != 0 && strings.Compare(cur.ConfFile, ``) != 0 && strings.Compare(prev.ConfFile, cur.ConfFile) != 0 {
		if err := os.Remove(prev.ConfFile); err != nil {
			if !os.IsNotExist(err) {
				logger.Warn(`清理旧站点配置文件失败`, zap.String(`file`, prev.ConfFile), zap.Error(err))
			}
		} else {
			removed = true
		}
	}
	if oldSnippet := panelSnippetPathOf(target, prev); strings.Compare(oldSnippet, ``) != 0 {
		if newSnippet := panelSnippetPathOf(target, cur); strings.Compare(oldSnippet, newSnippet) != 0 {
			if err := os.Remove(oldSnippet); err != nil {
				if !os.IsNotExist(err) {
					logger.Warn(`清理旧站点反代片段失败`, zap.String(`file`, oldSnippet), zap.Error(err))
				}
			} else {
				removed = true
			}
		}
	}
	return removed
}

// RenderTargetOf 落盘目标的渲染布局信息（configsync.RenderTarget 子集）。
// 预览接口也用它构造真实目标上下文，确保预览与落盘使用同一套路径换算。
func RenderTargetOf(target *Target) configsync.RenderTarget {
	return configsync.RenderTarget{
		Kind:         target.Kind,
		ConfDir:      target.ConfDir,
		RunMode:      target.RunMode,
		Mounts:       target.Mounts,
		SitesDir:     target.PanelSitesDir,
		SitesLogical: target.PanelSitesLogical,
	}
}

// panelSnippetPathOf 目标布局下站点的反代片段落盘路径（非 1Panel 布局返回空）。
func panelSnippetPathOf(target *Target, proxy *proxydata.ReverseProxy) string {
	if strings.Compare(target.PanelSitesDir, ``) == 0 {
		return ``
	}
	return configsync.PanelSnippetPath(RenderTargetOf(target), proxy)
}
