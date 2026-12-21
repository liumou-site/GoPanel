// service.go 升级检查服务（单例 UpgradeSvc）。
//
// 检测策略（仅 CNB 平台 Releases 接口，不引入其它数据渠道）：
//
//  1. 默认请求站点侧 Releases 接口（公开仓库无需认证）：可同时拿到版本号与发布说明；
//     失败且配了 CNB 访问令牌时改试 OpenAPI（私有仓库的唯一路径）
//  2. 更新通道（stable 稳定版 / dev 开发版）决定版本筛选策略：稳定通道只取
//     正式发布版本，开发通道包含预发布版本
//  3. 最新版本被用户「忽略」时不提示更新
//
// 平台差异：GoPanel 运行在 Linux 服务器上，部署形态为**二进制宿主机安装**，
// 更新方式如下：
//
//	binary : 二进制运行 → 下载发布附件到程序目录，重启后自动替换
//	manual : 无可用附件 / 无写权限 → 仅提示到发布页手动下载
package upgrade

import (
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	"os"
	"strings"
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// 更新方式
const (
	MethodBinary = `binary`
	MethodManual = `manual`
)

// 版本数据来源（仅 CNB 平台 Releases 接口）
const SourceCNBAPI = `cnb_api`

// 下载/替换相关常量
const (
	// downloadTimeout 单次下载超时（发布附件 20~30MB，按分钟级留足余量）
	downloadTimeout = 10 * time.Minute
	// minBinarySize 裸二进制最小体积（完整的 GoPanel 二进制远大于此，防止用错误页/空文件覆盖自身）
	minBinarySize = 1 << 20 // 1MB
	// pendingFileName 下载完成后等待替换的附件文件名（与程序同目录）
	pendingFileName = `GoPanel.update`
	// checksumFileName 发布方汇总校验和文件名（构建脚本产出，与附件同目录）
	checksumFileName = `SHA256SUMS`
	// backupSuffix 替换前对旧二进制生成备份的后缀
	backupSuffix = `.bak`
)

// Service 升级服务
type Service struct {
	mu       sync.RWMutex         // 读写锁（保护 cfg/ignore/progress/pendingPath）
	cfg      Config               // 升级配置（运行时只读）
	ignore   *ignoreStore         // 被忽略版本清单
	channel  *channelStore        // 更新通道选择（stable / dev）
	progress upgradedata.Progress // 当前升级进度状态
	// pendingPath 已下载待替换的附件路径（空表示没有待应用的更新）
	pendingPath string
	// pendingVersion / pendingSource 最近一次就绪的待替换升级包版本与触发来源
	// （升级记录用；上传路径可能拿不到版本号，留空）
	pendingVersion string
	pendingSource  string
	// initOnce 保证配置与忽略清单只初始化一次
	initOnce sync.Once
	// autoOnce 保证自动检查 goroutine 只启动一次（StartAutoCheck 幂等）
	autoOnce sync.Once
	// notified 最近一次已推送通知的去重标记（持久化于配置目录，见 auto.go）
	notified notifiedState
	// lastAuto / autoCheckedAt 最近一次自动检查结果与时间（LastCheck 读取）
	lastAuto      *upgradedata.Info
	autoCheckedAt int64
}

// UpgradeSvc 单例
var UpgradeSvc = &Service{}

// Progress 当前升级进度
func (s *Service) Progress() upgradedata.Progress {
	s.mu.RLock()
	defer s.mu.RUnlock()
	progress := s.progress
	progress.Active = strings.Compare(progress.Status, statusDownloading) == 0 || strings.Compare(progress.Status, statusReplacing) == 0
	return progress
}

// setProgress 更新进度状态
func (s *Service) setProgress(progress upgradedata.Progress) {
	s.mu.Lock()
	progress.UpdatedAt = time.Now().Unix()
	s.progress = progress
	s.mu.Unlock()
}

// init 初始化配置与忽略清单（幂等）
func (s *Service) init() {
	s.initOnce.Do(func() {
		s.cfg = LoadConfig()
		// 配置目录统一走 configDirFn：生产等同 ConfigDir()，单测可重定向避免宿主持久化通道覆盖
		dir := configDirFn()
		s.ignore = newIgnoreStore(dir)
		s.channel = newChannelStore(dir, os.Getenv(envChannel), s.cfg.BuildChannel)
		s.progress = upgradedata.Progress{Status: statusIdle, Message: `尚未检查更新`}
		logger.UpgradeInfo(`升级检查已就绪`,
			zap.String(`current`, displayCurrentVersion(s.cfg)),
			zap.String(`commit`, s.cfg.BuildCommit),
			zap.String(`build_date`, s.cfg.BuildDate),
			zap.String(`repo`, s.cfg.RepoSlug),
			zap.String(`channel`, s.channel.get()),
			zap.String(`method`, s.method()),
			zap.Bool(`disabled`, s.cfg.Disabled))
	})
}

// Config 返回只读配置副本
func (s *Service) Config() Config {
	s.init()
	return s.cfg
}

// Check 检查更新（详见文件头说明）
func (s *Service) Check() upgradedata.Info {
	s.init()
	cfg := s.cfg
	channel := s.channel.get()
	displayVersion := displayCurrentVersion(cfg)
	info := upgradedata.Info{
		CurrentVersion: displayVersion,
		Package:        packageName(),
		Method:         s.method(),
		TargetPath:     ExecutablePath(),
		ReleaseURL:     cfg.Endpoints().ReleaseURL(),
		Channel:        channel,
		ChannelLabel:   ChannelLabel(channel),
		CheckedAt:      time.Now().Unix(),
	}
	if cfg.Disabled {
		info.Message = `更新检查已通过 GOPANEL_UPGRADE_DISABLED 关闭`
		return info
	}

	if strings.Compare(channel, ChannelDev) == 0 {
		return s.checkDev(info)
	}

	release, source, err := s.detectLatest(channel)
	if err != nil {
		info.Message = `获取版本信息失败：` + err.Error()
		logger.UpgradeWarn(`检查更新失败`, zap.Error(err))
		return info
	}
	latest := release.Version
	info.LatestVersion = latest
	info.LatestTag = release.Tag
	info.ReleaseNotes = release.Body
	info.Source = source
	if !release.PublishedAt.IsZero() {
		info.LatestPublishedAt = release.PublishedAt.Unix()
	}
	info.Prerelease = strings.Contains(latest, `-`)
	// 发布附件自 v5.x 起为 .tar.gz 压缩包（ISSUE #238），附件名即压缩包名
	info.AssetName = AssetName(cfg.GOOS, cfg.GOARCH)
	if strings.Compare(info.Method, MethodBinary) == 0 {
		info.DownloadURL = s.assetURL(latest, info.AssetName)
	}
	info.HasUpdate = IsNewerRelease(latest, cfg.Current)
	if info.HasUpdate && isDevBuild(cfg) {
		// 开发版切到稳定通道：当前版本号（dev / 分支名）不具版本语义，
		// 最新稳定版发布时间早于当前构建时间时，该稳定版早于当前构建，
		// 不视为新版本（避免把比当前构建更旧的正式版提示为可更新）。
		if after, ok := stableReleaseAfterBuild(release.PublishedAt, cfg.BuildDate); ok && !after {
			info.HasUpdate = false
			info.Message = stableReleaseBeforeBuildMessage(latest, release, cfg)
			return info
		}
	}
	if !info.HasUpdate {
		if CompareRelease(cfg.Current, latest) > 0 {
			// 如开发版切回稳定通道：当前版本比该通道最新版还新，不做自动降级
			info.Message = `当前版本 v` + displayVersion + ` 高于` + ChannelLabel(channel) +
				`通道最新版本（v` + latest + `），不会自动降级；如需固定到该通道请到发布页手动下载`
			return info
		}
		info.Message = `当前已是最新版本（v` + displayVersion + `，` + ChannelLabel(channel) + `通道）`
		return info
	}
	// 被忽略的版本仍返回「有新版本」并在 message 中说明，
	// 便于前端展示「取消忽略」入口（但不弹窗打扰）
	if s.ignore.isIgnored(latest) {
		info.Ignored = true
		info.Message = `新版本 v` + latest + ` 已被忽略（更新弹窗或命令行 gopanel -upgrade=unignore 可取消忽略）`
		return info
	}
	info.Message = s.updateMessage(latest, info.Method, info.AssetName, displayVersion)
	logger.UpgradeInfo(`发现新版本`,
		zap.String(`current`, displayVersion),
		zap.String(`latest`, latest),
		zap.String(`method`, info.Method))
	return info
}

// stableReleaseBeforeBuildMessage 开发构建切换到稳定通道、且稳定版发布时间
// 不晚于当前构建时间（不再视为新版本）时的提示文案。
func stableReleaseBeforeBuildMessage(latest string, release ReleaseInfo, cfg Config) string {
	built := cfg.BuildDate
	if current, ok := buildDateAt(cfg.BuildDate); ok {
		if current.DateOnly {
			built = current.At.Format(`2006-01-02`)
		} else {
			built = current.At.Local().Format(devTimeLayout)
		}
	}
	return `当前为开发构建（构建于 ` + built + `），稳定通道最新版本 v` + latest +
		` 发布于 ` + release.PublishedAt.Local().Format(devTimeLayout) +
		`，不晚于当前构建时间，不视为新版本；如需安装稳定版请到发布页手动下载`
}

// updateMessage 按更新方式生成提示文案
func (s *Service) updateMessage(latest, method, assetName, current string) string {
	switch method {
	case MethodBinary:
		return `发现新版本 v` + latest + `（当前：v` + current + `）。` +
			`可在线下载 ` + assetName + `（压缩包），重启面板后自动完成替换`
	default:
		return `发现新版本 v` + latest + `（当前：v` + current + `）。` +
			`当前平台没有可用的发布附件，请到发布页面手动下载`
	}
}

// detectLatest 通过 CNB 平台 Releases 接口获取该通道的最新版本与发布说明。
//
// 默认匿名请求站点侧接口（公开仓库可用，可同时拿到版本号与发布说明）；
// 失败且配了访问令牌时改试 OpenAPI（私有仓库的唯一路径）。不再回退其它数据渠道：
// 两级请求都失败即如实报告失败，由调用方给出明确提示。
//
// 返回整条发布信息（含 tag 原文与发布时间）：升级预览要展示「装的是哪个 tag、
// 什么时候发的」，只回版本号不够。
func (s *Service) detectLatest(channel string) (ReleaseInfo, string, error) {
	endpoints := s.cfg.Endpoints()
	release, apiErr := fetchReleaseByAPI(endpoints, ``, channel)
	if apiErr == nil {
		return release, SourceCNBAPI, nil
	}
	logger.UpgradeWarn(`公开 Releases 接口获取版本失败`, zap.Error(apiErr))
	if strings.Compare(s.cfg.Token, ``) != 0 {
		release, authedErr := fetchReleaseByAPI(endpoints, s.cfg.Token, channel)
		if authedErr == nil {
			return release, SourceCNBAPI, nil
		}
		logger.UpgradeWarn(`带令牌的 Releases 接口获取版本失败`, zap.Error(authedErr))
		return ReleaseInfo{}, ``, authedErr
	}
	return ReleaseInfo{}, ``, apiErr
}

// assetURL 拼接发布附件下载地址（支持自定义下载前缀，便于配置镜像/代理）。
// 代理拼接统一走 proxiedPrefix：生成端与下载准入校验端必须得出同一结果。
func (s *Service) assetURL(latest, assetName string) string {
	return s.proxiedPrefix(s.releaseBasePrefix() + `/v` + latest + `/` + assetName)
}

// method 当前部署形态对应的更新方式
func (s *Service) method() string {
	if strings.Compare(s.cfg.GOOS, `linux`) != 0 {
		return MethodManual
	}
	if _, err := os.Stat(ExecutablePath()); err != nil {
		return MethodManual
	}
	if !binariesReleased(s.cfg.GOOS, s.cfg.GOARCH) {
		return MethodManual
	}
	return MethodBinary
}

// About 返回「关于」信息
