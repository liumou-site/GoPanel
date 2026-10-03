// guards.go 启动期注入「仅配置文件可改」的访问管控。
//
// 宿主机终端 IP 白名单（[terminal] allow_ips）与文件管理根目录边界
// （[filemanager] root）刻意不走数据库 / 网页端：宿主机终端等价 root Shell，
// 其准入名单与文件管理边界必须只能由宿主机 shell 修改 —— 面板自身被攻破
// 时也无法放宽限制。白名单条目非法时返回错误（config.Validate 已前置校验，
// 此处为服务层解析的兜底）。
package app

import (
	"path/filepath"

	"cnb.cool/liumou.site/GoPanel/internal/config"
	filesvc "cnb.cool/liumou.site/GoPanel/internal/service/file"
	sshs "cnb.cool/liumou.site/GoPanel/internal/service/ssh"
)

// applyAccessGuards 注入终端白名单与文件管理边界（config.Load 之后调用一次）。
func applyAccessGuards(cfg *config.Config) error {
	configFile := cfg.ConfigFile
	if configFile == `` {
		configFile = config.EtcConfigFile
	}
	defaultRoot := config.EtcConfigDir
	protected := ``
	if cfg.ConfigFound {
		if abs, err := filepath.Abs(configFile); err == nil {
			configFile = abs
		}
		defaultRoot = filepath.Dir(configFile)
		protected = configFile
	}
	if err := sshs.SetTerminalAllowList(cfg.Terminal.AllowIPs, configFile); err != nil {
		return err
	}
	filesvc.Configure(cfg.FileManager.Root, defaultRoot)
	filesvc.ProtectFile(protected)
	return nil
}
