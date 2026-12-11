// apps_scan.go 应用安装目录自动扫描。
//
// 面板启动后对商店应用安装目录各发起一次扫描，覆盖 web 应用被植入
// webshell / 挖矿脚本等常见入侵面。目录从磁盘枚举而不是读安装记录：
// 完全卸载面板（数据库清空）但保留应用目录、再重装面板的场景下，
// store_installed 记录已丢失，只有磁盘目录还在。
//
// 只在启动时扫一次，不做后台轮询：应用目录内容变化集中在安装 / 升级 /
// 上传等动作，日常增量交给每日定时扫描（用户自选目录）与上传即时扫描。
package virus

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"

	"go.uber.org/zap"
)

// 启动扫描节奏：引擎未就绪时按该间隔轮询，超过总时长放弃本轮
// （ClamAV 容器随面板拉起，可能晚于面板就绪，需留出启动时间）。
const (
	startupScanInterval = 15 * time.Second
	startupScanDeadline = 5 * time.Minute
)

// StartAppDirScan 面板启动后异步扫描应用安装目录（测试环境不启动）。
// 模块未启用直接返回；引擎就绪后逐目录发起扫描任务（来源 startup）。
func (s *Service) StartAppDirScan(env string) {
	if strings.EqualFold(env, `test`) {
		return
	}
	go s.startupAppDirScan()
}

// startupAppDirScan 启动扫描主流程。
func (s *Service) startupAppDirScan() {
	settings, err := s.Settings()
	if err != nil {
		logger.Warn(`读取病毒扫描设置失败，跳过应用目录自动扫描`, zap.Error(err))
		return
	}
	if strings.Compare(settings.Enabled, virusdata.FlagOn) != 0 {
		return
	}
	dirs := appInstallDirs()
	if len(dirs) == 0 {
		return
	}
	if !s.waitEngineReady(settings, startupScanDeadline) {
		logger.Warn(`等待病毒扫描引擎就绪超时，本轮应用目录扫描跳过`, zap.Strings(`dirs`, dirs))
		return
	}
	for _, dir := range dirs {
		if _, err = s.StartScan(&virusdata.ScanRequest{Path: dir, Source: virusdata.SourceStartup}); err != nil {
			logger.Warn(`应用目录自动扫描启动失败`, zap.String(`dir`, dir), zap.Error(err))
		}
	}
}

// waitEngineReady 轮询等待引擎可达（解析目标 + PING 探活）。
func (s *Service) waitEngineReady(settings *virusdata.Setting, deadline time.Duration) bool {
	timeout := time.Now().Add(deadline)
	for {
		target, err := s.resolveEngine(settings)
		if err == nil {
			var client *Client
			if client, err = target.Client(5 * time.Second); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				err = client.Ping(ctx)
				cancel()
				if err == nil {
					return true
				}
			}
		}
		if time.Now().After(timeout) {
			return false
		}
		time.Sleep(startupScanInterval)
	}
}

// appInstallDirs 从磁盘枚举商店应用安装目录（绝对路径）。
// 目录约定与商店服务一致：data/store/<仓库段>/<ident>；跳过 ClamAV 引擎应用
// 自身（病毒库为引擎自用数据且体积大，扫描没有意义）。
func appInstallDirs() []string {
	return appInstallDirsUnder(filepath.Join(`data`, `store`))
}

// appInstallDirsUnder 按给定商店根目录枚举应用工作目录。
// 应用目录以标记文件识别（见 appDirMarker）：离线包缓存、仓库检出临时目录
// 等非应用目录不含标记，天然排除。
func appInstallDirsUnder(root string) []string {
	repos, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	dirs := make([]string, 0, len(repos))
	for _, repo := range repos {
		if !repo.IsDir() {
			continue
		}
		idents, err := os.ReadDir(filepath.Join(root, repo.Name()))
		if err != nil {
			continue
		}
		for _, ident := range idents {
			if !ident.IsDir() || strings.Compare(ident.Name(), StoreAppIdent) == 0 {
				continue
			}
			dir := filepath.Join(root, repo.Name(), ident.Name())
			if !appDirMarker(dir) {
				continue
			}
			if abs, absErr := filepath.Abs(dir); absErr == nil {
				dirs = append(dirs, abs)
			}
		}
	}
	return dirs
}

// appDirMarker 应用目录识别标记：docker 应用安装时写入 compose.yaml，
// docker / binary 应用都会写 .env；两者都没有视为非应用目录。
func appDirMarker(dir string) bool {
	for _, name := range []string{`compose.yaml`, envfile.FileName} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

// detectClamAppFromDisk 重装兜底：完全卸载面板（安装记录清空）但保留应用
// 目录、重装面板后，store_installed 查不到 clamav；此时按目录约定
// data/store/<仓库段>/clamav 找应用目录，从 .env 解析安装变量（CLAMD_PORT）。
// 找不到返回 nil（调用方继续走 socket / 默认端口探测）。
func detectClamAppFromDisk() *storeAppInfo {
	repos, err := os.ReadDir(filepath.Join(`data`, `store`))
	if err != nil {
		return nil
	}
	for _, repo := range repos {
		if !repo.IsDir() {
			continue
		}
		dir := filepath.Join(`data`, `store`, repo.Name(), StoreAppIdent)
		if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
			continue
		}
		vars := map[string]string{}
		if raw, readErr := envfile.Read(filepath.Join(dir, envfile.FileName)); readErr == nil {
			vars = parseVars(raw)
		}
		abs, absErr := filepath.Abs(dir)
		if absErr != nil {
			continue
		}
		return &storeAppInfo{Ident: StoreAppIdent, WorkDir: abs, Vars: vars, Type: `docker`}
	}
	return nil
}
