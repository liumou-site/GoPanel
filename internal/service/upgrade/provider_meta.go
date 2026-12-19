// provider_meta.go 开发通道（dev）的发布变动识别。
//
// 为什么需要单独一套判据：开发通道的发布形态是「固定标签 dev + 每次 push
// 覆盖同名附件」（见 scripts/cnb/dev-binary-publish.sh），版本号恒为 dev，
// 永远比较不出新构建 —— 只能拿**发布方的构建/上传时间**跟当前运行版本的
// 构建日期比。
//
// 取哪一层的时间（实测结论，2026-09-30 / 2026-10-01）：
//   - BUILD_DATE 附件（build_info，最优先）：构建链路把真实构建时间随附件
//     发布（dist/BUILD_DATE，见 build-binaries.sh），与本机构建时间同口径，
//     可精确到秒比较 —— 附件的 updated_at 是**上传完成时刻**，比构建时刻晚
//     一个流水线时长（含前端构建 + 三架构串行，实测 amd64 可达约 20 分钟），
//     直接比较会让升级到最新构建后仍被误判「有新构建」且永远追不平；
//   - 附件（本机架构升级包）的 updated_at：构建时间附件取不到时的回退，
//     比较带判同窗口（devPublishSkewWindow）；
//   - Release 自身的 updated_at 最后兜底：dev 线只覆盖附件、Release 不重建，
//     它停在上次创建时间（线上数据 Release 层 04:37，附件层 07:19）。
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

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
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
	timeSourceAsset     = `asset`      // 附件最后上传时间
	timeSourceRelease   = `release`    // Release 更新时间
	timeSourceBuildInfo = `build_info` // 发布方随附件发布的构建时间（BUILD_DATE 附件，最精确）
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
	if strings.Compare(raw, ``) == 0 {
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

// devPublishSkewWindow 开发通道「同一构建」的判定窗口（回退路径用）。
//
// 回退判据是**全部架构附件里最早的上传完成时刻**（见 assetTime）：它比构建
// 完成时刻晚一个「打包 + 首个附件上传」时长，实测稳定在约 3 分钟（两次采样
// 12:15:42 vs 12:12:45、13:12:42 vs 13:09:48）。此前用本机架构附件的时间，
// 它可能是最后上传的（amd64 实测比构建晚 20~41 分钟），固定窗口压不住。
//
// 正解是 BUILD_DATE 附件（发布方构建时间，timeSourceBuildInfo），
// 比较精确且无窗口；本窗口只在附件取不到时兜底。
// 窗口取 10 分钟（实测偏差的 3 倍余量）：差值落在窗口内视为同一构建，
// 代价是窗口内的真实新构建会被暂时视为最新，待再下一次 push 后正常提示。
const devPublishSkewWindow = 10 * time.Minute

// isDevBuild 当前运行的是否开发构建：构建期通道为 dev，或版本号不具
// 版本语义（dev / 分支名，无数字版本段）。开发构建的版本号不能与稳定版
// 按语义化版本比较，切换到稳定通道时需改用发布时间与构建时间判断。
func isDevBuild(cfg Config) bool {
	if strings.Compare(cfg.BuildChannel, ChannelDev) == 0 {
		return true
	}
	return strings.Compare(leadingDigits(Normalize(cfg.Current)), ``) == 0
}

// stableReleaseAfterBuild 稳定通道最新版本的发布时间是否晚于当前构建时间。
// 返回 ok=false 表示发布时间或构建时间缺失、无法比较（此时应回退版本号口径）。
// 日粒度构建按天比较：同一日期视为同一构建（与开发通道判定口径一致）。
func stableReleaseAfterBuild(published time.Time, rawBuildDate string) (after bool, ok bool) {
	current, parsed := buildDateAt(rawBuildDate)
	if published.IsZero() || !parsed {
		return false, false
	}
	return devPublishIsNewer(published, current, true), true
}

// devPublishIsNewer 发布方是否比当前运行版本更新。
//
// 当前构建只精确到日期时按天比较：同一日期（无论时刻）视为同一构建，
// 避免「日粒度注入」把当天稍晚的发布误判为新构建。
// 秒级比较分两种口径（exact）：
//   - 发布时间为**构建时间**（BUILD_DATE 附件，exact=true）：同为构建时间，
//     晚于即新构建，相等即同一构建，无需任何窗口；
//   - 发布时间为**上传完成时间**（exact=false）：与构建时刻存在固有偏差，
//     差值在 devPublishSkewWindow 内视为同一构建（见常量说明）。
func devPublishIsNewer(published time.Time, current BuildStamp, exact bool) bool {
	if current.DateOnly {
		// 比较到天：发布方日期晚于当前构建日期才算新构建
		publishedDay := published.UTC().Format(`2006-01-02`)
		currentDay := current.At.Format(`2006-01-02`)
		return publishedDay > currentDay
	}
	if !published.After(current.At) {
		return false
	}
	if exact {
		return true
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
	if strings.Compare(meta.Tag, ``) == 0 {
		info.Message = `开发通道暂无发布构建（未找到 dev 发布）`
		return info
	}
	// 发布方构建时间取自 BUILD_DATE 附件（随附件发布，下载解析；上传后有回读自检），
	// 是发布方**真实构建时间**，与本机构建时间同口径，可精确比较。
	// 取不到（附件未随发布 / 请求失败）时保持附件上传时间，比较退回判同窗口。
	if buildAt, ok := fetchDevBuildDate(s.devDownloadURL(buildDateAssetName)); ok {
		meta.Time = buildAt
		meta.TimeSource = timeSourceBuildInfo
	}
	info.Source = SourceCNBAPI
	info.ReleaseNotes = meta.Body
	info.TimeSource = meta.TimeSource
	// 开发通道只填发布标签，不填发布时间：dev 线的 Release 不重建（只覆盖附件），
	// Release 的 updated_at 停在上次创建时刻，拿它当「发布时间」会误导；
	// 真正的构建时间在 LatestBuiltAt（BUILD_DATE 附件），预览展示那一项
	info.LatestTag = devReleaseTag
	if meta.Time.IsZero() {
		info.Message = `已找到开发通道发布，但发布方未提供有效上传时间，无法判断是否有新构建；` +
			`请到发布页面查看`
		logger.UpgradeInfo(`开发通道发布时间缺失`, zap.String(`tag`, meta.Tag))
		return info
	}
	info.LatestBuiltAt = meta.Time.Unix()
	// 版本号默认 dev 兜底；发布方随附件提供 BUILD_BASE_VERSION 时改用真实版本
	// （升级预览的「版本」一栏展示它，「发布标签」仍展示 dev）
	info.LatestVersion = devReleaseTag
	if baseVersion, ok := fetchDevBuildBaseVersion(s.devDownloadURL(buildBaseVersionAssetName)); ok {
		info.LatestVersion = baseVersion
	}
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
	if !devPublishIsNewer(meta.Time, current, strings.Compare(meta.TimeSource, timeSourceBuildInfo) == 0) {
		info.Message = `当前已是最新构建（` + ChannelLabel(ChannelDev) + `通道，构建于 ` +
			current.At.Local().Format(devTimeLayout) + `）`
		return info
	}
	info.HasUpdate = true
	// 开发通道的「发布标签」恒为 dev：忽略即忽略整条开发通道的更新提醒
	if s.ignore.isIgnored(devReleaseTag) {
		info.Ignored = true
		info.Message = `开发通道新构建（` + stamp + `）已被忽略（更新弹窗或命令行 gopanel -upgrade=unignore 可取消忽略）`
		s.setDevDownloadURL(&info, assetName)
		return info
	}
	// 文案区分时间口径：build_info 是发布方构建时间（与本机同口径，可直接比）；
	// 回退路径的 asset / release 是上传完成时间（晚于构建时间属正常流水线偏差）
	party := `发布方上传于`
	if strings.Compare(meta.TimeSource, timeSourceBuildInfo) == 0 {
		party = `发布方构建于`
	}
	info.Message = `开发通道发现新构建（` + party + ` ` + stamp +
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
	if strings.Compare(info.Method, MethodBinary) != 0 {
		return
	}
	info.DownloadURL = s.devDownloadURL(assetName)
}

// devDownloadURL 开发通道（标签固定为 dev）的附件下载地址，
// 走与稳定通道同一套拼接：自定义下载前缀（留空用站点发布页）→ 代理前缀
func (s *Service) devDownloadURL(assetName string) string {
	return s.proxiedPrefix(s.releaseBasePrefix() + `/` + devReleaseTag + `/` + assetName)
}
