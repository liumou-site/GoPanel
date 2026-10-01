// provider_meta.go 开发通道（dev）的发布变动识别。
//
// 为什么需要单独一套判据：开发通道的发布形态是「固定标签 dev + 每次 push
// 覆盖同名附件」（见 scripts/cnb/dev-binary-publish.sh），版本号恒为 dev，
// 永远比较不出新构建 —— 只能拿**发布方的最后一次上传时间**跟当前运行版本的
// 构建日期比。
//
// 取哪一层的时间（实测结论，2026-09-30）：
//   - Release 自身的 updated_at **不可用**：dev 线只覆盖附件、Release 不重建，
//     它停在上次创建时间（线上数据 Release 层 04:37，附件层 07:19）；
//   - 附件（本机架构升级包）的 updated_at 才是真正的最后上传时间，优先采用；
//   - 附件层拿不到时退到 Release 层时间兜底。
//
// 时间戳只在 Release 详情里可得。公开仓库的**站点侧**接口
// （https://cnb.cool/<slug>/-/releases）无需任何认证即可读出与 OpenAPI
// 同构的 JSON（含附件的 updated_at），所以默认走匿名请求；OpenAPI 域名
// （api.cnb.cool）对匿名访问返回 401，仅在配置了访问令牌时作为私有仓库的
// 兜底来源使用。两者都取不到时明确告知「无法判断」，不假装已是最新。
package upgrade

import (
	"strings"
	"time"

	upgradedata "cnb.cool/liumou.site/GoPanel/internal/model/upgrade"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	"go.uber.org/zap"
)

// devReleaseTag 开发通道的固定发布标签（与 dev-binary-publish.sh 的 RELEASE_TAG 一致）
const devReleaseTag = `dev`

// ReleaseMeta 发布方一次发布的元信息（开发通道按时间判断所需）
type ReleaseMeta struct {
	// Tag 发布标签（稳定通道为版本 tag，开发通道固定为 dev）
	Tag string
	// Time 作为判据的发布时间：附件最后上传时间优先，Release 时间兜底
	Time time.Time
	// TimeSource 发布时间来源：asset（附件上传时间）/ release（Release 时间）
	TimeSource string
	// Body 发布说明（CNB 开发发布通常为空）
	Body string
}

// 发布时间来源标识
const (
	timeSourceAsset   = `asset`
	timeSourceRelease = `release`
)

// devTimeLayout 开发通道时间展示格式（本地时区外的原始 UTC 展示统一用该布局）
const devTimeLayout = `2006-01-02 15:04:05`

// BuildStamp 当前运行版本的构建时间（含粒度信息）
type BuildStamp struct {
	// At 构建时间（UTC）；日粒度输入按当日 00:00:00 处理
	At time.Time
	// DateOnly 输入只有日期、没有时刻（如老构建从构建时间里取日期部分）
	DateOnly bool
}

// buildDateAt 解析当前运行版本的构建日期。
//
// 日粒度（如 2026-09-30）是常见形态 —— 老构建只能从构建时间取日期部分，
// 此时用 DateOnly 标记，比较时按「同一天即同一构建」处理。
func buildDateAt(raw string) (BuildStamp, bool) {
	raw = strings.TrimSpace(raw)
	if raw == `` {
		return BuildStamp{}, false
	}
	for _, layout := range []string{time.RFC3339, `2006-01-02T15:04:05Z0700`, `2006-01-02 15:04:05`} {
		if at, err := time.Parse(layout, raw); err == nil {
			return BuildStamp{At: at.UTC()}, true
		}
	}
	if at, err := time.Parse(`2006-01-02`, raw); err == nil {
		return BuildStamp{At: at.UTC(), DateOnly: true}, true
	}
	return BuildStamp{}, false
}

// devPublishSkewWindow 开发通道「同一构建」的判定窗口。
//
// 发布时间取**附件上传完成时刻**，天然晚于构建时刻一个流水线时长
// （本仓库 dev 线实测约 4 分钟：构建 06:46:30Z → 上传 06:50:21Z、
// 构建 10:25:22Z → 上传 10:29:55Z）。直接比较会导致升级到最新构建后
// 仍被提示「发现新构建」，且这个时间差恒定存在、永远追不平。
//
// 窗口取 10 分钟（实测值的 2 倍余量，容纳构建排队波动）：差值落在窗口内
// 视为同一构建。代价是「本机构建后 10 分钟内推送的新构建」会被暂时视为
// 最新，待再下一次 push 后正常提示 —— 权衡下优于每次检查都误报。
const devPublishSkewWindow = 10 * time.Minute

// devPublishIsNewer 发布方是否比当前运行版本更新。
//
// 当前构建只精确到日期时按天比较：同一日期（无论时刻）视为同一构建，
// 避免「日粒度注入」把当天稍晚的发布误判为新构建。
// 秒级比较时，发布时间晚于当前构建但差值在 devPublishSkewWindow 内
// 视为同一构建（上传完成时刻与构建时刻的固有偏移，见常量说明）。
func devPublishIsNewer(published time.Time, current BuildStamp) bool {
	if current.DateOnly {
		// 比较到天：发布方日期晚于当前构建日期才算新构建
		publishedDay := published.UTC().Format(`2006-01-02`)
		currentDay := current.At.Format(`2006-01-02`)
		return publishedDay > currentDay
	}
	if !published.After(current.At) {
		return false
	}
	return published.Sub(current.At) > devPublishSkewWindow
}

// checkDev 开发通道的更新检查：按发布方最后一次上传时间判断是否有新构建。
//
// 发布时间从公开 Releases 接口匿名读取（公开仓库无需令牌），仅当公开接口
// 不可用且配了令牌时才回退到 OpenAPI。三种结局：
//   - 发布方时间拿不到（接口失败 / 无 dev 发布 / 时间戳缺失）→ 明确「无法判断」；
//   - 当前构建日期未知（本地调试构建，未注入也没记 BuildTime）→ 仍提示有新构建，
//     但文案说明判据不足；
//   - 两者都有 → 按时间比较给出「已是最新」或「发现新构建」。
func (s *Service) checkDev(info upgradedata.Info) upgradedata.Info {
	cfg := s.cfg
	endpoints := cfg.Endpoints()
	// 开发通道的附件名与稳定通道一致（本机架构升级包）
	assetName := AssetName(cfg.GOOS, cfg.GOARCH)
	info.AssetName = assetName
	info.ReleaseURL = endpoints.ReleaseURL()
	info.Channel = ChannelDev
	info.ChannelLabel = ChannelLabel(ChannelDev)

	current, hasCurrent := buildDateAt(cfg.BuildDate)
	if hasCurrent {
		info.CurrentBuildAt = current.At.Unix()
	}

	meta, err := fetchDevReleaseMeta(endpoints, cfg.Token, assetName)
	if err != nil {
		info.Message = `获取开发通道发布信息失败：` + err.Error()
		logger.UpgradeWarn(`开发通道检查更新失败`, zap.Error(err))
		return info
	}
	if meta.Tag == `` {
		info.Message = `开发通道暂无发布构建（未找到 dev 发布）`
		return info
	}
	info.Source = SourceCNBAPI
	info.ReleaseNotes = meta.Body
	info.TimeSource = meta.TimeSource
	if meta.Time.IsZero() {
		info.Message = `已找到开发通道发布，但发布方未提供有效上传时间，无法判断是否有新构建；` +
			`请到发布页面查看`
		logger.UpgradeInfo(`开发通道发布时间缺失`, zap.String(`tag`, meta.Tag))
		return info
	}
	info.LatestBuiltAt = meta.Time.Unix()
	info.LatestVersion = devReleaseTag
	// 开发通道的发布一律是预发布（dev-binary-publish.sh 设 RELEASE_PRERELEASE=true）
	info.Prerelease = true

	return s.resolveDevUpdate(info, meta, current, assetName)
}

// resolveDevUpdate 按「当前构建日期是否已知 / 是否已有更新 / 是否被忽略」填充结果。
// 当前构建日期是否已知由 BuildStamp 零值推导（buildDateAt 失败时返回零值）。
// 提示文案中的时间统一转本地时区展示（与前端从时间戳渲染的本地时间一致）。
func (s *Service) resolveDevUpdate(info upgradedata.Info, meta ReleaseMeta, current BuildStamp, assetName string) upgradedata.Info {
	hasCurrent := !current.At.IsZero()
	stamp := meta.Time.Local().Format(devTimeLayout)
	if !hasCurrent {
		// 当前构建日期未知（本地调试构建）：无法比较，但仍提示有新构建
		info.HasUpdate = true
		info.Message = `开发通道已有新构建（` + stamp +
			`），但当前版本未记录构建日期，无法确认是否为同一构建；` +
			`如需升级可在线下载 ` + assetName
		s.setDevDownloadURL(&info, assetName)
		return info
	}
	if !devPublishIsNewer(meta.Time, current) {
		info.Message = `当前已是最新构建（` + ChannelLabel(ChannelDev) + `通道，构建于 ` +
			current.At.Local().Format(devTimeLayout) + `）`
		return info
	}
	info.HasUpdate = true
	// 开发通道的「版本」恒为 dev：忽略即忽略整条开发通道的更新提醒
	if s.ignore.isIgnored(devReleaseTag) {
		info.Ignored = true
		info.Message = `开发通道新构建（` + stamp + `）已被忽略（可在更新弹窗中取消忽略）`
		s.setDevDownloadURL(&info, assetName)
		return info
	}
	info.Message = `开发通道发现新构建（发布方 ` + stamp +
		`，当前构建于 ` + current.At.Local().Format(devTimeLayout) + `）`
	s.setDevDownloadURL(&info, assetName)
	logger.UpgradeInfo(`开发通道发现新构建`,
		zap.String(`current`, s.cfg.BuildDate),
		zap.Time(`published`, meta.Time),
		zap.String(`time_source`, meta.TimeSource))
	return info
}

// setDevDownloadURL 二进制部署时补全开发通道的附件下载地址（标签固定为 dev）
func (s *Service) setDevDownloadURL(info *upgradedata.Info, assetName string) {
	if info.Method != MethodBinary {
		return
	}
	info.DownloadURL = s.devDownloadURL(assetName)
}

// devDownloadURL 开发通道（标签固定为 dev）的附件下载地址，
// 走与稳定通道同一套拼接：自定义下载前缀（留空用站点发布页）→ 代理前缀
func (s *Service) devDownloadURL(assetName string) string {
	return s.proxiedPrefix(s.releaseBasePrefix() + `/` + devReleaseTag + `/` + assetName)
}
