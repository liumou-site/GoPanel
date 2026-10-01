// apply.go 站点配置落盘闭环：渲染 → 写入目标服务配置目录 → 语法检查（失败回滚）→ 重载。
// 目标的检查/重载命令分派见 apply_target.go。
package webserver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	proxyserverdata "cnb.cool/liumou.site/GoPanel/internal/model/proxyserver"
	proxyrepo "cnb.cool/liumou.site/GoPanel/internal/repository/proxy"
	"cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/configsync"

	"go.uber.org/zap"
)

// ApplyResult 内部结果（含目标信息供上层组装视图）

// ApplySite 渲染单个站点配置并落盘到目标服务（写入 → 检查失败回滚 → 重载）。
func ApplySite(proxy *proxydata.ReverseProxy, targetKey string) (*proxyserverdata.ConfigApplyResult, error) {
	target := ResolveTarget(targetKey)
	if target == nil {
		return nil, errors.New(`落盘目标不存在或服务未安装：` + targetKey)
	}
	if target.Kind == KindCaddy {
		if err := ensureCaddyImport(target); err != nil {
			return nil, err
		}
	}
	content, err := configsync.ConfigSyncSvc.RenderFor(proxy, target.Kind)
	if err != nil {
		return nil, fmt.Errorf(`生成站点配置失败: %w`, err)
	}
	fileName := configsync.ConfigFileName(proxy, target.Kind)
	confFile := filepath.Join(target.ConfDir, fileName)
	if err := writeWithCheckNoReload(target, confFile, content); err != nil {
		return nil, err
	}
	if err := reloadTarget(target); err != nil {
		return nil, err
	}
	logger.Info(`站点配置已落盘`,
		zap.Uint(`proxy_id`, proxy.Id), zap.String(`proxy`, proxy.Name),
		zap.String(`target`, target.TargetKey()), zap.String(`file`, confFile))
	return &proxyserverdata.ConfigApplyResult{
		Target:   target.TargetKey(),
		Kind:     target.Kind,
		RunMode:  target.RunMode,
		ConfFile: confFile,
		Reloaded: true,
		Warning:  target.Warning,
	}, nil
}

// ApplyAll 数据库中的全部站点落盘到目标服务（逐站写出，整体一次检查 + 重载）。
func ApplyAll(targetKey string) (*proxyserverdata.ConfigApplyAllResult, error) {
	target := ResolveTarget(targetKey)
	if target == nil {
		return nil, errors.New(`落盘目标不存在或服务未安装：` + targetKey)
	}
	if target.Kind == KindCaddy {
		if err := ensureCaddyImport(target); err != nil {
			return nil, err
		}
	}
	proxies, _, err := proxyrepo.New().List(&proxydata.QueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	result := &proxyserverdata.ConfigApplyAllResult{Target: target.TargetKey(), ConfDir: target.ConfDir}
	if err := os.MkdirAll(target.ConfDir, 0o755); err != nil {
		return nil, fmt.Errorf(`创建配置目录失败: %w`, err)
	}
	for _, proxy := range proxies {
		item := &proxyserverdata.ConfigApplyResult{
			ProxyID: proxy.Id,
			Target:  target.TargetKey(),
			Kind:    target.Kind,
			RunMode: target.RunMode,
		}
		content, err := configsync.ConfigSyncSvc.RenderFor(proxy, target.Kind)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, proxy.Name+`: 渲染失败 `+err.Error())
			result.Results = append(result.Results, item)
			continue
		}
		confFile := filepath.Join(target.ConfDir, configsync.ConfigFileName(proxy, target.Kind))
		if existing, rerr := os.ReadFile(confFile); rerr == nil && string(existing) == content {
			result.Unchanged++
			item.ConfFile = confFile
			result.Results = append(result.Results, item)
			continue
		}
		if err := writeWithCheckNoReload(target, confFile, content); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, proxy.Name+`: `+err.Error())
			result.Results = append(result.Results, item)
			continue
		}
		result.Applied++
		item.ConfFile = confFile
		result.Results = append(result.Results, item)
	}
	// 存在写出的站点才做整体检查 + 重载
	if result.Applied > 0 {
		if err := checkTarget(target); err != nil {
			return result, fmt.Errorf(`配置检查未通过，已回滚本次写出: %w`, err)
		}
		if err := reloadTarget(target); err != nil {
			return result, err
		}
		result.Reloaded = true
	}
	return result, nil
}

// RemoveSiteFile 删除站点落盘文件并重载目标服务（ConfFile 为空或目标不可用时静默跳过）。
func RemoveSiteFile(confFile, targetKey string) {
	if strings.TrimSpace(confFile) == `` {
		return
	}
	if err := os.Remove(confFile); err != nil {
		if !os.IsNotExist(err) {
			logger.Warn(`删除站点配置文件失败`, zap.String(`file`, confFile), zap.Error(err))
			return
		}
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

// ReloadByKey 按目标键重载服务（站点文件被外部调整后的补充重载入口）。
func ReloadByKey(targetKey string) error {
	target := ResolveTarget(targetKey)
	if target == nil {
		return errors.New(`站点目标不存在或服务未安装：` + targetKey)
	}
	return reloadTarget(target)
}

// disabledSuffix 站点停用文件后缀：改名后不再匹配 include/import 通配符（*.conf / *.caddyfile），站点即下线。
const disabledSuffix = `.disabled`

// SetSiteEnabled 启用 / 停用站点：停用把配置文件改名为 <原名>.disabled 并重载；
// 启用改回原名，检查未通过时回滚改名。返回生效后的配置文件路径。
func SetSiteEnabled(confFile, targetKey string, active bool) (string, error) {
	target := ResolveTarget(targetKey)
	if target == nil {
		return ``, errors.New(`站点目标不存在或服务未安装：` + targetKey)
	}
	var newPath string
	if active {
		newPath = strings.TrimSuffix(confFile, disabledSuffix)
	} else {
		newPath = confFile + disabledSuffix
	}
	if newPath == confFile {
		return confFile, nil // 目标状态不变
	}
	if _, err := os.Stat(confFile); err != nil {
		return ``, fmt.Errorf(`站点配置文件不存在: %s`, confFile)
	}
	if _, err := os.Stat(newPath); err == nil {
		return ``, fmt.Errorf(`目标文件已存在: %s`, newPath)
	}
	if err := os.Rename(confFile, newPath); err != nil {
		return ``, fmt.Errorf(`站点配置改名失败: %w`, err)
	}
	if err := checkTarget(target); err != nil {
		_ = os.Rename(newPath, confFile) // 检查未通过回滚
		return ``, fmt.Errorf(`配置检查未通过，已回滚: %w`, err)
	}
	if err := reloadTarget(target); err != nil {
		return ``, err
	}
	logger.Info(`站点已切换启停并重载服务`,
		zap.String(`file`, newPath), zap.Bool(`active`, active), zap.String(`target`, target.TargetKey()))
	return newPath, nil
}

// writeWithCheckNoReload 写出 + 语法检查（失败回滚），不重载。
func writeWithCheckNoReload(target *Target, confFile, content string) error {
	if !target.Writable {
		return fmt.Errorf(`配置目录不可写: %s`, target.ConfDir)
	}
	if err := os.MkdirAll(target.ConfDir, 0o755); err != nil {
		return fmt.Errorf(`创建配置目录失败: %w`, err)
	}
	backup, hadOld := readIfExists(confFile)
	if err := os.WriteFile(confFile, []byte(content), 0o644); err != nil {
		return fmt.Errorf(`写出配置文件失败: %w`, err)
	}
	if err := checkTarget(target); err != nil {
		// 回滚：恢复旧内容或删除新文件
		if hadOld {
			_ = os.WriteFile(confFile, backup, 0o644)
		} else {
			_ = os.Remove(confFile)
		}
		return err
	}
	return nil
}

// readIfExists 读取文件旧内容（不存在返回 hadOld=false）。
func readIfExists(path string) (data []byte, hadOld bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return data, true
}
