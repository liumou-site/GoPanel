// config_file.go 网站服务配置文件的在线编辑：列表 / 读取 / 保存（备份 + 语法校验）/ 服务重载。
//
// 覆盖 nginx / openresty / caddy 三类服务；配置目录取自 configpath 的生效路径
// （自定义 > 自动探测 > 默认值）。所有文件读写仅允许发生在生效配置目录内部
// （Clean + 前缀校验 + 符号链接复核），杜绝路径穿越。
//
// 语法校验：nginx 系调用对应二进制 `nginx -t`（openresty 使用其自带 nginx，
// Lua 配置随配置树一并校验），caddy 调用 `caddy validate`（本机直接执行）。
// 校验命令或二进制不可用时允许 force 保存，不阻塞编辑能力。
package configsync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	configsyncdata "cnb.cool/liumou178/GoPanel/internal/model/configsync"

	servicemgr "cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
	configpath "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configpath"
)

// ErrUnsupportedKind 不支持的服务类型
var ErrUnsupportedKind = errors.New(`不支持的服务类型`)

// ErrInvalidPath 配置文件路径不合法（越界或不存在）
var ErrInvalidPath = errors.New(`配置文件路径不合法`)

const (
	// configFileMaxBytes 单文件读取/写入上限（异常大文件不应经编辑器处理）
	configFileMaxBytes = 2 << 20
	// configFileMode 配置文件落盘权限
	configFileMode = os.FileMode(0o644)
	// backupSuffix 备份文件后缀（保存前的原文件副本）
	backupSuffix = `.gopanel-bak-`
	// validateTimeout 语法校验命令超时（秒）
	validateTimeout = 15
)

// configDirForOverride 测试注入用：非 nil 时替代真实配置目录解析
var configDirForOverride func(kind string) (string, error)

// configDirFor 服务类型的生效配置目录（目标环境视角路径）
func configDirFor(kind string) (string, error) {
	if configDirForOverride != nil {
		return configDirForOverride(kind)
	}
	return effectiveConfigDir(kind)
}

// effectiveConfigDir 从面板设置解析服务类型的生效配置目录
func effectiveConfigDir(kind string) (string, error) {
	paths := configpath.EffectivePaths()
	switch kind {
	case configpath.ServerKindNginx:
		return paths.Nginx.ConfigDir, nil
	case configpath.ServerKindOpenResty:
		return paths.OpenResty.ConfigDir, nil
	case configpath.ServerKindCaddy:
		return paths.Caddy.ConfigDir, nil
	}
	return ``, fmt.Errorf(`%w: %q（支持 nginx / openresty / caddy）`, ErrUnsupportedKind, kind)
}

// mainConfigName 服务的主配置文件名（位于配置目录内）
func mainConfigName(kind string) string {
	if isNginxKind(kind) {
		return `nginx.conf`
	}
	return `Caddyfile`
}

// ConfigFileList 列出某服务类型生效配置目录下可编辑的配置文件（含子目录，主配置置顶）
func (s *ConfigSyncService) ConfigFileList(kind string) (*configsyncdata.ConfigFileListResult, error) {
	dir, err := configDirFor(kind)
	if err != nil {
		return nil, err
	}
	exists := configpath.PathExists(dir)
	result := &configsyncdata.ConfigFileListResult{Kind: kind, Dir: dir, Exists: exists}
	result.List = listConfigDir(kind, dir, mainConfigName(kind))
	return result, nil
}

// listConfigDir 递归列出目录下可编辑的配置文件（隐藏文件 / 备份跳过，主配置置顶）
func listConfigDir(kind, dir, mainName string) []*configsyncdata.ConfigFileInfo {
	list := []*configsyncdata.ConfigFileInfo{}
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // 单个不可读子项跳过，不中断列表
		}
		if entry.IsDir() {
			if strings.Compare(path, dir) != 0 && strings.HasPrefix(entry.Name(), `.`) {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if strings.HasPrefix(name, `.`) || strings.Contains(name, backupSuffix) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		list = append(list, &configsyncdata.ConfigFileInfo{
			Path:    path,
			Name:    name,
			IsMain:  strings.Compare(name, mainName) == 0,
			Size:    info.Size(),
			Updated: info.ModTime().Unix(),
			Kind:    kind,
			Dir:     dir,
			Exists:  true,
		})
		return nil
	})
	sort.Slice(list, func(i, j int) bool {
		if list[i].IsMain != list[j].IsMain {
			return list[i].IsMain
		}
		return list[i].Path < list[j].Path
	})
	return list
}

// ConfigFileListForTarget 列出目标目录白名单下的可编辑配置文件。
// 供聚合入口（handler 层按 webserver 目标组装）调用：dirs 为该目标允许
// 列举/读写的目录（站点目录），条目携带 target 标识。
func (s *ConfigSyncService) ConfigFileListForTarget(target, kind, label string, dirs []string) *configsyncdata.ConfigFileListResult {
	result := &configsyncdata.ConfigFileListResult{Kind: kind, Target: target, Exists: false}
	for _, dir := range dirs {
		if !configpath.PathExists(dir) {
			continue
		}
		for _, item := range listConfigDir(kind, dir, mainConfigName(kind)) {
			item.Target = target
			item.TargetLabel = label
			result.List = append(result.List, item)
			result.Exists = true
		}
	}
	return result
}

// ConfigFileRead 读取配置文件内容
func (s *ConfigSyncService) ConfigFileRead(kind, path string) (*configsyncdata.ConfigFileContent, error) {
	dir, err := configDirFor(kind)
	if err != nil {
		return nil, err
	}
	return s.readFileIn(kind, []string{dir}, path)
}

// ConfigFileReadForTarget 读取目标目录白名单内的配置文件（聚合视图用）
func (s *ConfigSyncService) ConfigFileReadForTarget(kind, path string, dirs []string) (*configsyncdata.ConfigFileContent, error) {
	return s.readFileIn(kind, dirs, path)
}

// readFileIn 在目录白名单内读取配置文件
func (s *ConfigSyncService) readFileIn(kind string, dirs []string, path string) (*configsyncdata.ConfigFileContent, error) {
	abs, err := safePathInDirs(dirs, path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf(`%w: %s 不存在`, ErrInvalidPath, path)
	}
	if info.IsDir() {
		return nil, fmt.Errorf(`%w: %s 是目录`, ErrInvalidPath, path)
	}
	if info.Size() > configFileMaxBytes {
		return nil, fmt.Errorf(`文件超过 %d MB，请使用文件管理器处理`, configFileMaxBytes>>20)
	}
	// #nosec G304 -- 路径已经过 safePathInDirs 白名单校验
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf(`读取 %s 失败: %w`, path, err)
	}
	return &configsyncdata.ConfigFileContent{
		Path:    abs,
		Content: string(data),
		IsMain:  strings.Compare(filepath.Base(abs), mainConfigName(kind)) == 0,
		Updated: info.ModTime().Unix(),
		Kind:    kind,
	}, nil
}

// ConfigFileSave 保存配置文件：备份原文件 → 语法校验（可跳过）→ 原子写回。
// 校验未通过时返回结果（Passed=false 与命令输出），调用方据此拒绝保存。
func (s *ConfigSyncService) ConfigFileSave(kind, path, content string, force bool) (*configsyncdata.ConfigFileSaveResult, error) {
	dir, err := configDirFor(kind)
	if err != nil {
		return nil, err
	}
	return s.saveFileIn(configsyncdata.ConfigFileSaveParams{
		Kind: kind, Dirs: []string{dir}, Path: path, Content: content, Force: force,
	})
}

// ConfigFileSaveForTarget 保存到目标目录白名单内的配置文件（聚合视图用）
func (s *ConfigSyncService) ConfigFileSaveForTarget(p configsyncdata.ConfigFileSaveParams) (*configsyncdata.ConfigFileSaveResult, error) {
	return s.saveFileIn(p)
}

// saveFileIn 在目录白名单内保存配置文件（备份 + 语法校验，可强制）
func (s *ConfigSyncService) saveFileIn(p configsyncdata.ConfigFileSaveParams) (*configsyncdata.ConfigFileSaveResult, error) {
	kind, dirs, path, content, force := p.Kind, p.Dirs, p.Path, p.Content, p.Force
	abs, err := safePathInDirs(dirs, path)
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > configFileMaxBytes {
		return nil, fmt.Errorf(`内容超过 %d MB，请使用文件管理器处理`, configFileMaxBytes>>20)
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf(`创建目录 %s 失败: %w`, dir, err)
	}
	result := &configsyncdata.ConfigFileSaveResult{Path: abs}
	// 备份原文件（新文件无备份）
	if _, err := os.Stat(abs); err == nil {
		backup := abs + backupSuffix + fmt.Sprint(os.Getpid())
		// #nosec G304 -- 路径已经过 safePathInDirs 白名单校验
		data, rerr := os.ReadFile(abs)
		if rerr != nil {
			return nil, fmt.Errorf(`读取原文件失败: %w`, rerr)
		}
		// 备份名派生自已校验路径（仅追加固定后缀与 pid）
		if werr := os.WriteFile(backup, data, configFileMode); werr != nil { // #nosec G306,G703 -- 配置备份按系统配置文件惯例 0644；路径来自 safePathInDirs 白名单校验
			return nil, fmt.Errorf(`写备份文件失败: %w`, werr)
		}
		result.Backup = backup
	}
	// 语法校验（nginx 系 / caddy 均校验主配置树，编辑的文件被 include 时即被覆盖）
	if !force {
		ran, passed, output := validateConfigFile(kind, abs)
		result.Validated = ran
		result.ValidatePassed = passed
		result.ValidateOutput = output
		if ran && !passed {
			return result, nil
		}
	} else {
		result.ValidateOutput = `已跳过语法校验（强制保存）`
	}
	if werr := atomicWriteFile(abs, []byte(content), configFileMode); werr != nil {
		return nil, fmt.Errorf(`写入 %s 失败: %w`, path, werr)
	}
	return result, nil
}

// ConfigFileReload 重载指定网站服务（systemd reload，失败回退 restart）
func (s *ConfigSyncService) ConfigFileReload(kind string) error {
	if _, err := configDirFor(kind); err != nil {
		return err
	}
	return servicemgr.NewService().Action(kind, `reload`)
}
