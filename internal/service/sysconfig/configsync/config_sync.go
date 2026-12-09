package configsync

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	configsyncdata "cnb.cool/liumou178/GoPanel/internal/model/configsync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configpath"

	"go.uber.org/zap"
)

// dirUnavailable 目录不可用：不存在，或路径不是目录（如配置目录被配置成了文件）。
// 两种情况都按「无可同步内容」处理，避免单个错误路径中断整体同步。
func dirUnavailable(err error) bool {
	return os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR)
}

// ConfigSyncService 本地配置文件 ↔ 数据库 双向增量同步。
//
// 支持 nginx、caddy1（v1 Caddyfile）、caddy2（v2 Caddyfile）三种配置格式，
// 格式由 DetectConfigFormat 按内容特征自动识别，也可通过 ParseConfig 显式指定。
//
// 增量约定（两个方向都只新增、不修改、不删除）：
//   - 本地 → 数据库：解析本地配置，仅导入数据库中不存在的站点（按代理名称判重）；
//   - 数据库 → 本地：仅导出本地尚无同名配置文件的代理，已存在的文件不覆盖。
type ConfigSyncService struct{}

// ParseConfig 按指定格式解析配置内容；format 为空时自动识别。
// 三种格式统一输出 []ParsedSite，供导入流程复用。
func ParseConfig(format ConfigFormat, content string) ([]ParsedSite, error) {
	switch format {
	case FormatNginx:
		return parseNginxfile(content)
	case FormatCaddy1:
		return parseCaddyfileV1(content)
	case FormatCaddy2:
		return parseCaddyfile(content)
	}
	switch DetectConfigFormat(content) {
	case FormatNginx:
		return parseNginxfile(content)
	case FormatCaddy1:
		return parseCaddyfileV1(content)
	default:
		return parseCaddyfile(content)
	}
}

// ConfigSync 单例
var ConfigSyncSvc = &ConfigSyncService{}

// SyncTargets 返回当前生效的同步目标（nginx / openresty / caddy 各自的配置目录）
func SyncTargets() []*configsyncdata.Target {
	paths := configpath.EffectivePaths()
	return []*configsyncdata.Target{
		{
			Kind:    configpath.ServerKindNginx,
			Dir:     paths.Nginx.ConfigDir,
			Source:  paths.Nginx.ConfigSource,
			Auto:    paths.Nginx.ConfigDetected,
			Exists:  configpath.PathExists(paths.Nginx.ConfigDir),
			HTMLDir: paths.Nginx.HTMLDir,
			HTMLSrc: paths.Nginx.HTMLSource,
		},
		{
			Kind:    configpath.ServerKindOpenResty,
			Dir:     paths.OpenResty.ConfigDir,
			Source:  paths.OpenResty.ConfigSource,
			Auto:    paths.OpenResty.ConfigDetected,
			Exists:  configpath.PathExists(paths.OpenResty.ConfigDir),
			HTMLDir: paths.OpenResty.HTMLDir,
			HTMLSrc: paths.OpenResty.HTMLSource,
		},
		{
			Kind:    configpath.ServerKindCaddy,
			Dir:     paths.Caddy.ConfigDir,
			Source:  paths.Caddy.ConfigSource,
			Auto:    paths.Caddy.ConfigDetected,
			Exists:  configpath.PathExists(paths.Caddy.ConfigDir),
			HTMLDir: paths.Caddy.HTMLDir,
			HTMLSrc: paths.Caddy.HTMLSource,
		},
	}
}

// syncTargetsFor 解析请求中的服务类型：kind 为空时返回全部目标
func syncTargetsFor(kind string) []*configsyncdata.Target {
	all := SyncTargets()
	kind = strings.ToLower(strings.TrimSpace(kind))
	if strings.Compare(kind, ``) == 0 || strings.Compare(kind, `all`) == 0 {
		return all
	}
	result := make([]*configsyncdata.Target, 0, 1)
	for _, target := range all {
		if strings.EqualFold(target.Kind, kind) {
			result = append(result, target)
		}
	}
	return result
}

// ScanLocal 扫描 nginx 与 caddy 的生效配置目录，返回各文件解析摘要
func (s *ConfigSyncService) ScanLocal() ([]*configsyncdata.LocalFile, error) {
	return s.ScanLocalByKind(``)
}

// ScanLocalByKind 扫描指定服务（nginx / caddy）的生效配置目录；
// kind 为空或 all 时扫描全部服务。
func (s *ConfigSyncService) ScanLocalByKind(kind string) ([]*configsyncdata.LocalFile, error) {
	result := []*configsyncdata.LocalFile{}
	for _, target := range syncTargetsFor(kind) {
		files, err := scanConfigDir(target)
		if err != nil {
			return nil, err
		}
		result = append(result, files...)
	}
	return result, nil
}

// scanConfigDir 扫描单个目录下的配置文件
func scanConfigDir(target *configsyncdata.Target) ([]*configsyncdata.LocalFile, error) {
	dir := target.Dir
	entries, err := os.ReadDir(dir)
	if err != nil {
		if dirUnavailable(err) {
			return []*configsyncdata.LocalFile{}, nil
		}
		return nil, err
	}
	result := []*configsyncdata.LocalFile{}
	for _, entry := range entries {
		if entry.IsDir() || !isCaddyfileName(entry.Name()) {
			continue
		}
		item := &configsyncdata.LocalFile{File: entry.Name(), Kind: target.Kind, Dir: dir}
		path := filepath.Join(dir, entry.Name())
		if info, err := entry.Info(); err == nil {
			item.SizeBytes = info.Size()
		}
		// #nosec G304 -- 路径已经过 safePathInDirs 白名单校验
		content, err := os.ReadFile(path)
		if err != nil {
			item.Error = err.Error()
			result = append(result, item)
			continue
		}
		sites, err := ParseConfig(``, string(content))
		if err != nil {
			item.Error = err.Error()
			result = append(result, item)
			continue
		}
		item.SiteCount = len(sites)
		for _, site := range sites {
			if !ConfigSyncSvc.proxyExists(site.Name) {
				item.Importable = true
				break
			}
		}
		result = append(result, item)
	}
	return result, nil
}

// ImportFromLocal 扫描 nginx 与 caddy 的生效配置目录并增量导入数据库。
// 仅新增数据库中不存在的代理与节点；同名代理跳过；本地文件不做任何修改。
func (s *ConfigSyncService) ImportFromLocal() (*configsyncdata.Result, error) {
	return s.ImportFromLocalByKind(``)
}

// ImportFromLocalByKind 按服务类型导入（kind 为空或 all 时导入全部服务）
func (s *ConfigSyncService) ImportFromLocalByKind(kind string) (*configsyncdata.Result, error) {
	result := &configsyncdata.Result{}
	for _, target := range syncTargetsFor(kind) {
		if err := s.importDir(target, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// importDir 导入单个配置目录中的配置文件
func (s *ConfigSyncService) importDir(target *configsyncdata.Target, result *configsyncdata.Result) error {
	dir := target.Dir
	entries, err := os.ReadDir(dir)
	if err != nil {
		if dirUnavailable(err) {
			return nil
		}
		return err
	}
	result.Targets = append(result.Targets, dir)
	for _, entry := range entries {
		if entry.IsDir() || !isCaddyfileName(entry.Name()) {
			continue
		}
		// #nosec G304 -- 路径为已校验目录内枚举得到的条目名，拼接后仍在白名单内
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			logger.Warn(`读取本地配置文件失败`, zap.String(`file`, entry.Name()), zap.Error(err))
			result.Errors = append(result.Errors, entry.Name()+`: `+err.Error())
			continue
		}
		sites, err := ParseConfig(``, string(content))
		if err != nil {
			logger.Warn(`解析本地配置文件失败`, zap.String(`file`, entry.Name()), zap.Error(err))
			result.Errors = append(result.Errors, entry.Name()+`: `+err.Error())
			continue
		}
		for _, site := range sites {
			if s.proxyExists(site.Name) {
				result.SkippedProxies++
				continue
			}
			if err := s.importSite(site); err != nil {
				logger.Error(`导入站点失败`,
					zap.String(`file`, entry.Name()), zap.String(`site`, site.Name), zap.Error(err))
				result.Errors = append(result.Errors, entry.Name()+`: `+site.Name)
				continue
			}
			result.ImportedProxies++
			result.Files = append(result.Files, entry.Name())
			logger.Info(`从本地配置导入代理成功`,
				zap.String(`kind`, target.Kind), zap.String(`file`, entry.Name()),
				zap.String(`proxy`, site.Name), zap.Int(`upstreams`, len(site.Upstream)))
		}
	}
	return nil
}

// 导出（数据库 → 本地 Caddyfile）实现见 config_export.go
// （exportResult / ExportToLocal / exportProxy / referenceContent）。
