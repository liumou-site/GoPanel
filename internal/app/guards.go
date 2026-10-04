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
	"cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/webserver"
)

// applyAccessGuards 注入终端白名单与文件管理边界（config.Load 之后调用一次）。
func applyAccessGuards(cfg *config.Config) error {
	configFile := cfg.ConfigFile
	if configFile == `` {
		configFile = config.EtcConfigFile
	}
	panelConfigDir := config.EtcConfigDir
	protected := ``
	if cfg.ConfigFound {
		if abs, err := filepath.Abs(configFile); err == nil {
			configFile = abs
		}
		panelConfigDir = filepath.Dir(configFile)
		protected = configFile
	}
	if err := sshs.SetTerminalAllowList(cfg.Terminal.AllowIPs, configFile); err != nil {
		return err
	}
	filesvc.Configure(cfg.FileManager.Root, panelConfigDir)
	// 缺省根目录 = 站点 Web 服务配置目录（懒解析）：面板托管的 nginx /
	// OpenResty / Caddy 中首个运行中且可写的已安装服务，与建站默认落盘目标
	// 同口径；无命中回退面板配置目录。
	filesvc.SetDefaultRootProvider(func() string {
		firstInstalled := ``
		for _, t := range webserver.Targets() {
			if !t.Installed || t.ConfDir == `` {
				continue
			}
			if t.Running && t.Writable {
				return t.ConfDir
			}
			if firstInstalled == `` {
				firstInstalled = t.ConfDir
			}
		}
		return firstInstalled
	})
	filesvc.ProtectFile(protected)
	return nil
}
