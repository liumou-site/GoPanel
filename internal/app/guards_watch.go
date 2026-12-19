// guards_watch.go 白名单类访问管控的配置热加载。
//
// 背景：终端 IP 白名单（[terminal] allow_ips）与路径围栏追加目录
// （[pathguard] dirs）只能由宿主机 shell 修改配置文件，早期实现要求改完
// 重启面板。运维现场最容易踩的坑就是「改了文件、面板还在用启动时那份参数」，
// 于是这里用「stat 指纹变化 → 重新加载并重放」让改动在数秒内自动生效。
//
// 安全边界不变：配置非法时**保留当前生效值**并告警，不会把白名单清空
// （清空等于 fail-closed 全拒，一次笔误会把管理员自己锁在门外）。
package app

import (
	"os"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// guardWatchInterval 配置文件变更检测间隔：stat 一次的成本可忽略，
// 3 秒既能「改完几乎立刻生效」，也不会在机械硬盘上造成可感知的 IO。
const guardWatchInterval = 3 * time.Second

// fileSignature 配置文件指纹：mtime 在部分文件系统精度只有秒级，
// 补上 size 降低「同一秒内先后写两次」的漏检概率。
type fileSignature struct {
	mod  int64
	size int64
}

// statSignature 取配置文件指纹；不可读时返回零值（变化即触发重载）。
func statSignature(path string) fileSignature {
	info, err := os.Stat(path)
	if err != nil {
		return fileSignature{}
	}
	return fileSignature{mod: info.ModTime().UnixNano(), size: info.Size()}
}

// watchOnce 保证热加载协程只启动一次（多次调用 applyStartupConfig 不叠加监听）。
var watchOnce sync.Once

// WatchAccessGuards 启动白名单热加载（进程生命周期内常驻）。
//
// 仅对「配置文件存在的安装形态」生效：无配置文件形态配置全部来自环境变量，
// 监听文件没有意义。
func WatchAccessGuards(cfg *config.Config) {
	if cfg == nil || !cfg.ConfigFound {
		return
	}
	path := effectiveConfigFile(cfg)
	if strings.Compare(path, ``) == 0 {
		return
	}
	watchOnce.Do(func() {
		go func() {
			prev := statSignature(path)
			ticker := time.NewTicker(guardWatchInterval)
			defer ticker.Stop()
			for range ticker.C {
				cur := statSignature(path)
				if cur == prev {
					continue
				}
				prev = cur
				reloadWhitelistGuards(path)
			}
		}()
	})
}

// reloadWhitelistGuards 重新加载配置并重放白名单类管控；任何失败都保留旧值。
func reloadWhitelistGuards(path string) {
	fresh, err := config.Load(path)
	if err != nil {
		logger.Warn(`白名单配置有误，继续沿用当前生效值`,
			zap.String(`config`, path), zap.Error(err))
		return
	}
	if err := applyWhitelistGuards(fresh); err != nil {
		logger.Warn(`白名单配置应用失败，继续沿用当前生效值`,
			zap.String(`config`, path), zap.Error(err))
		return
	}
	logger.DBInit(`安全配置已热加载（无需重启）`,
		zap.String(`config`, path),
		zap.Strings(`terminal_allow_ips`, fresh.Terminal.AllowIPs),
		zap.Strings(`pathguard_dirs`, fresh.PathGuard.Dirs),
		zap.Bool(`bastion_enabled`, fresh.Bastion.Enabled))
}
