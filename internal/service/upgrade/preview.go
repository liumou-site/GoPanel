// preview.go 升级预览：「一键更新」前先把这次要装什么摊开给用户确认。
//
// 为什么要有这一步：检查更新只回一个版本号，用户看不到目标 tag 的发布内容，
// 也无从比较「我现在跑的是哪个构建、要换成哪个构建、分区放不放得下」。
// 预览接口把这些一次给全：
//
//  1. 检查结果（与 /upgrade/check 同构，前端不必再查一遍）；
//  2. 新旧版本对比两侧（版本 / 发布标签 / 构建时间 / 发布时间 / 提交 / 体积）；
//  3. 落盘分区剩余空间与本次至少需要多少。
//
// 本文件只做只读取数（发布信息、程序文件、分区剩余、升级包体积探测），不改任何
// 状态；真正的落盘准入仍在 download_transfer / download_parse 里执行，
// 两处的需求口径一致（体积 + diskSpaceReserve），预览只是提前把话说清楚。
package upgrade

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// previewProbeTimeout 升级包体积探测超时。预览是交互路径，探测失败就按「未知」
// 展示，不能让用户对着转圈的弹窗等下载服务器回话。
const previewProbeTimeout = 8 * time.Second

// Preview 组装一次升级预览（详见 upgradedata.PreviewResponse）。
func (s *Service) Preview() upgradedata.PreviewResponse {
	s.init()
	info := s.Check()
	out := upgradedata.PreviewResponse{
		Info:    info,
		Current: s.currentSide(),
		Target:  s.targetSide(info),
	}
	out.Disk = previewDisk(out.Current.Path, out.Target.PackageSize)
	out.CanUpgrade = info.HasUpdate && strings.Compare(info.Method, MethodBinary) == 0 && strings.Compare(info.DownloadURL, ``) != 0
	return out
}

// currentSide 当前运行版本这一侧：版本、构建期注入的提交与构建时间、程序体积。
// 本地开发构建没有发布标签（当前版本号即 dev），此时 Tag 留空，前端显示为「本地构建」。
func (s *Service) currentSide() upgradedata.VersionSide {
	cfg := s.cfg
	// 版本号口径与「关于」一致：开发构建注入的是分支名/dev，不具版本语义，
	// 展示 gvt 版本集合锚点的实际版本号（未注入时保持 dev）
	version := cfg.Current
	if strings.Compare(cfg.BuildChannel, ChannelDev) == 0 && strings.Compare(cfg.BaseVersion, ``) != 0 {
		version = cfg.BaseVersion
	}
	side := upgradedata.VersionSide{
		Version:      version,
		Channel:      cfg.BuildChannel,
		ChannelLabel: ChannelLabel(cfg.BuildChannel),
		Prerelease:   strings.Contains(version, `-`),
		Commit:       cfg.BuildCommit,
		Path:         ExecutablePath(),
	}
	if strings.Compare(cfg.BuildChannel, ChannelDev) == 0 {
		side.Tag = devReleaseTag
	} else if strings.Compare(cfg.Current, ``) != 0 {
		// 稳定版的版本号由发布 tag 归一化而来（去 v 前缀），展示时补回原文形态
		side.Tag = `v` + cfg.Current
	}
	if stamp, ok := buildDateAt(cfg.BuildDate); ok {
		side.BuildAt = stamp.At.Unix()
	}
	if strings.Compare(side.Path, ``) != 0 {
		if info, err := os.Stat(side.Path); err == nil {
			side.BinarySize = info.Size()
		}
	}
	return side
}

// targetSide 目标版本这一侧：发布标签、发布时间、发布方构建时间与升级包体积。
// 体积要问发布服务器（HEAD 探测），拿不到就留 0，前端显示「未知」。
func (s *Service) targetSide(info upgradedata.Info) upgradedata.VersionSide {
	side := upgradedata.VersionSide{
		Version:      info.LatestVersion,
		Tag:          info.LatestTag,
		Channel:      info.Channel,
		ChannelLabel: info.ChannelLabel,
		Prerelease:   info.Prerelease,
		BuildAt:      info.LatestBuiltAt,
		PublishedAt:  info.LatestPublishedAt,
	}
	if strings.Compare(info.Method, MethodBinary) == 0 && strings.Compare(info.DownloadURL, ``) != 0 {
		side.PackageSize = probePackageSize(info.DownloadURL)
	}
	return side
}

// previewDisk 落盘分区空间：目录取程序所在目录（升级包与裸二进制都落在这里），
// 需求量沿用下载前的口径（升级包体积 + 预留量）。
func previewDisk(binaryPath string, packageSize int64) upgradedata.DiskSpace {
	disk := upgradedata.DiskSpace{Enough: true}
	if strings.Compare(binaryPath, ``) != 0 {
		disk.Dir = filepath.Dir(binaryPath)
	}
	if strings.Compare(disk.Dir, ``) != 0 {
		if free, err := freeDiskSpaceFn(disk.Dir); err == nil {
			disk.Free = free
		}
	}
	if packageSize > 0 {
		disk.Required = packageSize + diskSpaceReserve
	}
	// 体积或剩余空间任一未知时按「不拦截」处理，与 ensureDiskSpace 同一口径：
	// 预览不该比真正的落盘检查更严格
	if disk.Free > 0 && disk.Required > 0 {
		disk.Enough = disk.Free >= disk.Required
	}
	return disk
}

// probePackageSize 探测升级包体积（字节），取不到返回 0。
//
// 先 HEAD（大多数静态下载服务会给 Content-Length）；HEAD 不可用或没给长度时
// 退回「Range: bytes=0-0」读 Content-Range 的总长——这次只读 1 字节，
// 不会把整个升级包拖下来。
func probePackageSize(url string) int64 {
	client := httpx.Client(previewProbeTimeout)
	if size := headContentLength(client, url); size > 0 {
		return size
	}
	return rangeContentLength(client, url)
}

// headContentLength HEAD 请求的体积探测
func headContentLength(client *http.Client, url string) int64 {
	req, err := http.NewRequest(http.MethodHead, url, nil)
	if err != nil {
		return 0
	}
	resp, err := client.Do(req)
	if err != nil || resp == nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0
	}
	return resp.ContentLength
}

// rangeContentLength 用「只取首字节」的 Range 请求读总长（HEAD 不被支持时的退路）
func rangeContentLength(client *http.Client, url string) int64 {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0
	}
	req.Header.Set(`Range`, `bytes=0-0`)
	resp, err := client.Do(req)
	if err != nil || resp == nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	// 206 时 Content-Length 只是这一小段的字节数，总长在 Content-Range 里
	if resp.StatusCode == http.StatusPartialContent {
		if total := contentRangeTotal(resp.Header.Get(`Content-Range`)); total > 0 {
			return total
		}
	}
	// 服务端忽略 Range 时退化成完整响应：此时 Content-Length 同样是总体积
	if resp.ContentLength > 0 {
		return resp.ContentLength
	}
	return contentRangeTotal(resp.Header.Get(`Content-Range`))
}

// contentRangeTotal 解析 `Content-Range: bytes 0-0/<total>` 的总长（解析不了返回 0）
func contentRangeTotal(contentRange string) int64 {
	contentRange = strings.TrimSpace(contentRange)
	slash := strings.LastIndex(contentRange, `/`)
	if slash < 0 {
		return 0
	}
	total, err := strconv.ParseInt(strings.TrimSpace(contentRange[slash+1:]), 10, 64)
	if err != nil {
		return 0
	}
	return total
}
