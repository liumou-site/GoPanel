// apply.go 站点配置落盘闭环：渲染 → 写入目标服务配置目录 → 语法检查（失败回滚）→ 重载。
// 目标的检查/重载命令分派见 apply_target.go。
package webserver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	proxyserverdata "cnb.cool/liumou178/GoPanel/internal/model/proxyserver"
	proxyrepo "cnb.cool/liumou178/GoPanel/internal/repository/proxy"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"

	"go.uber.org/zap"
)

// ApplyResult 内部结果（含目标信息供上层组装视图）

// ApplySite 渲染单个站点配置并落盘到目标服务（写入 → 检查失败回滚 → 重载）。
// 1Panel 布局目标额外写出 sites/<主域名>/proxy/<站点>.conf 反代片段（先于主文件落盘）。
func ApplySite(proxy *proxydata.ReverseProxy, targetKey string) (*proxyserverdata.ConfigApplyResult, error) {
	target := ResolveTarget(targetKey)
	if target == nil {
		return nil, errors.New(`落盘目标不存在或服务未安装：` + targetKey)
	}
	if strings.EqualFold(target.Kind, KindCaddy) {
		if err := ensureCaddyImport(target); err != nil {
			return nil, err
		}
	}
	files, err := configsync.ConfigSyncSvc.RenderForTarget(proxy, renderTargetOf(target))
	if err != nil {
		return nil, fmt.Errorf(`生成站点配置失败: %w`, err)
	}
	confFile := files[len(files)-1].Path // 主文件约定在末位（片段在前）
	if err := writeSiteFiles(target, files); err != nil {
		return nil, err
	}
	if err := reloadTarget(target); err != nil {
		return nil, err
	}
	logger.Info(`站点配置已落盘`,
		zap.Uint(`proxy_id`, proxy.Id), zap.String(`proxy`, proxy.Name),
		zap.String(`target`, target.TargetKey()), zap.String(`file`, confFile), zap.Int(`files`, len(files)))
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
	if strings.EqualFold(target.Kind, KindCaddy) {
		if err := ensureCaddyImport(target); err != nil {
			return nil, err
		}
	}
	proxies, _, err := proxyrepo.New().List(&proxydata.QueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	result := &proxyserverdata.ConfigApplyAllResult{Target: target.TargetKey(), ConfDir: target.ConfDir}
	if err := os.MkdirAll(target.ConfDir, 0o750); err != nil {
		return nil, fmt.Errorf(`创建配置目录失败: %w`, err)
	}
	for _, proxy := range proxies {
		item := &proxyserverdata.ConfigApplyResult{
			ProxyID: proxy.Id,
			Target:  target.TargetKey(),
			Kind:    target.Kind,
			RunMode: target.RunMode,
		}
		files, err := configsync.ConfigSyncSvc.RenderForTarget(proxy, renderTargetOf(target))
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, proxy.Name+`: 渲染失败 `+err.Error())
			result.Results = append(result.Results, item)
			continue
		}
		confFile := files[len(files)-1].Path
		item.ConfFile = confFile
		unchanged := true
		for _, file := range files {
			if existing, rerr := os.ReadFile(file.Path); rerr != nil || strings.Compare(string(existing), file.Content) != 0 {
				unchanged = false
				break
			}
		}
		if unchanged {
			result.Unchanged++
			result.Results = append(result.Results, item)
			continue
		}
		if err := writeSiteFiles(target, files); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, proxy.Name+`: `+err.Error())
			result.Results = append(result.Results, item)
			continue
		}
		result.Applied++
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
	if strings.Compare(newPath, confFile) == 0 {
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

// writeSiteFiles 写出站点的全部配置文件（片段在前、主文件在后）：逐文件备份 →
// 全部写出 → 整体语法检查，未通过恢复全部备份 / 删除新文件（片段与主文件同生共死，
// 保证不会留下 include 指向不存在片段或片段失去宿主主文件的中间态）。
func writeSiteFiles(target *Target, files []configsync.SiteFile) error {
	if !target.Writable {
		return fmt.Errorf(`配置目录不可写: %s`, target.ConfDir)
	}
	type backup struct {
		path string
		data []byte
		had  bool
	}
	backups := make([]backup, 0, len(files))
	restore := func() {
		for _, b := range backups {
			if b.had {
				_ = os.WriteFile(b.path, b.data, 0o600)
			} else {
				_ = os.Remove(b.path)
			}
		}
	}
	for _, file := range files {
		if err := os.MkdirAll(filepath.Dir(file.Path), 0o750); err != nil {
			restore()
			return fmt.Errorf(`创建配置目录失败: %w`, err)
		}
		data, had := readIfExists(file.Path)
		backups = append(backups, backup{path: file.Path, data: data, had: had})
		if err := os.WriteFile(file.Path, []byte(file.Content), 0o600); err != nil {
			restore()
			return fmt.Errorf(`写出配置文件失败: %w`, err)
		}
	}
	if err := checkTarget(target); err != nil {
		restore()
		return err
	}
	return nil
}

// readIfExists 读取文件旧内容（不存在返回 hadOld=false）。
func readIfExists(path string) (data []byte, hadOld bool) {
	// #nosec G304 -- 路径为站点配置目录内由本包渲染（reload 前回滚）的目标文件
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return data, true
}
