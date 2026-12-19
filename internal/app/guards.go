// guards.go 启动期注入「仅配置文件可改」的访问管控。
//
// 四组管控刻意不走数据库 / 网页端：宿主机终端 IP 白名单（[terminal] allow_ips）、
// 文件管理根目录边界（[filemanager] root）、服务端路径围栏白名单（[pathguard] dirs）
// 与堡垒机功能开关（[bastion] enabled）。
// 宿主机终端等价 root Shell，其准入名单与可读写目录边界必须只能由宿主机 shell
// 修改 —— 面板自身被攻破时也无法放宽限制。白名单条目非法时返回错误
// （config.Validate 已前置校验，此处为服务层解析的兜底）。
//
// 白名单类（终端 allow_ips / 路径围栏 dirs）支持运行期热加载：见 guards_watch.go，
// 改完配置文件数秒内自动生效，不再需要重启面板。
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
	bastionsvc "cnb.cool/liumou178/GoPanel/internal/service/bastion"
	desktopsvc "cnb.cool/liumou178/GoPanel/internal/service/desktop"
	filesvc "cnb.cool/liumou178/GoPanel/internal/service/file"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// applyAccessGuards 注入终端白名单、文件管理边界与路径围栏（config.Load 之后调用一次）。
func applyAccessGuards(cfg *config.Config) error {
	// 白名单类先注入：失败（条目非法）直接拒绝启动，与 fail-fast 口径一致
	if err := applyWhitelistGuards(cfg); err != nil {
		return err
	}
	// 远程桌面（[desktop] 段）：准入复用终端白名单，这里只注入转发目标与采集开关；
	// 依赖缺失（无桌面 / 无 x11vnc / 无 guacd）不阻断启动，由自检接口与页面提示
	desktopsvc.Configure(desktopsvc.Options{
		Enabled:         cfg.Desktop.Enabled,
		Display:         cfg.Desktop.Display,
		VNCAddr:         cfg.Desktop.VNCAddr,
		VNCAddrForGuacd: cfg.Desktop.VNCAddrForGuacd,
		VNCPassword:     cfg.Desktop.VNCPassword,
		AutoStartVNC:    cfg.Desktop.AutoStartVNC,
		GuacdAddr:       cfg.Desktop.GuacdAddr,
		ConfigFile:      effectiveConfigFile(cfg),
	})
	// 文件管理缺省边界 = 安装目录下的 data/store（见 service/file/root.go），
	// 这里只注入配置文件显式指定的根目录
	storeRoot := filepath.Join(util.PanelWorkDir(), `data`, `store`)
	if err := os.MkdirAll(storeRoot, 0o750); err != nil {
		return fmt.Errorf(`创建应用商店目录 %s 失败: %w`, storeRoot, err)
	}
	filesvc.Configure(cfg.FileManager.Root)
	// 商店应用安装持久化目录为强制白名单：无论主根如何收窄（如指向系统级
	// 中间件配置目录），应用市场「跳转文件管理」始终可达，无需显式配置
	filesvc.SetExtraRoots(storeRoot)
	filesvc.ProtectFile(protectedConfigFile(cfg))
	return nil
}

// applyWhitelistGuards 重放「白名单」类管控：终端 IP 白名单 + 路径围栏追加目录。
//
// 单独成函数的原因：这两项可以在运行期热加载（改配置文件无需重启），
// 且重放没有副作用（只是替换进程内的只读快照），而桌面 / 文件管理根目录的
// 应用会牵扯采集端与进程生命周期，不适合在配置监听里反复触发。
func applyWhitelistGuards(cfg *config.Config) error {
	if err := sshs.SetTerminalAllowList(cfg.Terminal.AllowIPs, effectiveConfigFile(cfg)); err != nil {
		return err
	}
	applyPathGuard(cfg.PathGuard)
	// 堡垒机开关随配置文件热加载：关闭时服务层同时终止在线会话并作废票据。
	bastionsvc.ConfigureFeature(cfg.Bastion.Enabled, effectiveConfigFile(cfg))
	return nil
}

// effectiveConfigFile 生效的配置文件绝对路径（提示语与热加载监听都用它）。
func effectiveConfigFile(cfg *config.Config) string {
	configFile := cfg.ConfigFile
	if strings.Compare(configFile, ``) == 0 {
		configFile = config.EtcConfigFile
	}
	if cfg.ConfigFound {
		if abs, err := filepath.Abs(configFile); err == nil {
			configFile = abs
		}
	}
	return configFile
}

// protectedConfigFile 禁止面板自身改写配置文件（仅文件存在时才保护）。
func protectedConfigFile(cfg *config.Config) string {
	if !cfg.ConfigFound {
		return ``
	}
	if strings.Compare(cfg.ConfigFile, ``) == 0 {
		return config.EtcConfigFile
	}
	return effectiveConfigFile(cfg)
}

// applyPathGuard 注入服务端路径围栏：默认固定目录 + 配置追加目录。
//
// 默认目录全部相对「面板工作目录（可执行文件所在目录）」推导，因此对安装
// 位置不敏感；系统配置目录（/etc、/proc 等）与面板数据目录一并登记，
// 覆盖面板读取中间件配置、进程信息、自身资源的全部场景。
//
// Configure 是整体替换（含 custom: 前缀的追加项），因此热加载时旧的追加目录
// 会被正确移除，不会越积越多。
func applyPathGuard(pg config.PathGuard) {
	work := workDir()
	entries := map[string]string{
		pathguard.DirWork:   work,
		pathguard.DirConfig: filepath.Join(work, `config`),
		pathguard.DirData:   filepath.Join(work, `data`),
		pathguard.DirLog:    logger.Dir(),
		pathguard.DirSSL:    filepath.Join(work, `data`, `ssl`),
		pathguard.DirSSH:    filepath.Join(work, `data`, `ssh`),
		pathguard.DirVar:    filepath.Join(work, `data`, `var`),
		pathguard.DirEtc:    `/etc`,
		pathguard.DirProc:   `/proc`,
		pathguard.DirSys:    `/sys`,
		pathguard.DirRun:    `/run`,
		pathguard.DirTmp:    tmpDir(),
	}
	for _, dir := range pg.Dirs {
		entries[`custom:`+dir] = dir
	}
	pathguard.Configure(entries)
	if len(pg.Dirs) > 0 {
		logger.DBInit(`路径围栏追加白名单已生效`, zap.Strings(`dirs`, pg.Dirs))
	}
}

// workDir 面板工作目录（安装目录）：可执行文件所在目录。
// 可执行文件位置不可得时退回当前工作目录，保证围栏始终有确定的基准。
func workDir() string {
	if exe, err := os.Executable(); err == nil {
		if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			return filepath.Dir(resolved)
		}
		return filepath.Dir(exe)
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return `.`
}

// tmpDir 临时目录（os.TempDir 已含 TMPDIR 等环境变量语义）。
func tmpDir() string { return os.TempDir() }
