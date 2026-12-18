package lxcapi

// images_pull.go 从国内高校 lxc-images 镜像站下载 rootfs 与元数据到 LXC 缓存。
//
// download 模板原本要在“创建容器”时顺带下载并解包；面板把“拉取镜像”
// 拆成独立动作：只填充 /opt/gopanel/data/lxc/images 缓存，不创建容器，避免用户
// 为了看镜像列表而先造一个容器。真正创建时 download 模板通过缓存链接命中。

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// PullImageOptions 拉取 LXC 远程镜像参数。
type PullImageOptions struct {
	Dist    string `json:"dist"`
	Release string `json:"release"`
	Arch    string `json:"arch"`
	Variant string `json:"variant,omitempty"`
	// Mirror 完整镜像站地址（https://host/path）；空时用默认山东大学镜像。
	Mirror string `json:"mirror,omitempty"`
	// Logf 过程输出通道（任务模式指向任务日志）；不序列化。
	Logf func(format string, args ...any) `json:"-"`
	// OnProgress 步骤内百分比进度回调（0-100）；任务模式指向 Runner.SetStepPercent。
	OnProgress func(percent int) `json:"-"`
}

type lxcIndexEntry struct {
	Dist, Release, Arch, Variant, Build, URL string
}

// NormalizePullImageOptions 校验收敛拉取参数：检查 dist/release/arch/variant
// 合法性并补默认 variant，供任务创建前预检与 PullImage 共用。
func NormalizePullImageOptions(opt PullImageOptions) (PullImageOptions, error) {
	for _, part := range []string{opt.Dist, opt.Release, opt.Arch} {
		if !validImagePart(part) {
			return PullImageOptions{}, fmt.Errorf(`镜像参数非法（仅字母数字 . _ -）: %q`, part)
		}
	}
	if strings.Compare(opt.Variant, ``) == 0 {
		opt.Variant = `default`
	}
	if !validImagePart(opt.Variant) {
		return PullImageOptions{}, fmt.Errorf(`variant 非法: %q`, opt.Variant)
	}
	return opt, nil
}

// PullImage 下载镜像索引并填充 LXC 本地缓存，返回缓存镜像条目。
func PullImage(ctx context.Context, opt PullImageOptions) (ImageEntry, error) {
	norm, err := NormalizePullImageOptions(opt)
	if err != nil {
		return ImageEntry{}, err
	}
	opt = norm
	p := pullLogger{ctx: ctx, logf: opt.Logf}
	report := pullProgressReporter(opt.OnProgress)
	report(1)
	mirror, server, err := normalizePullMirror(opt.Mirror)
	if err != nil {
		return ImageEntry{}, err
	}
	p.log(`解析镜像站：%s`, mirror)
	index, err := fetchIndex(ctx, mirror)
	if err != nil {
		return ImageEntry{}, err
	}
	item, ok := findIndexEntry(index, opt)
	if !ok {
		return ImageEntry{}, fmt.Errorf(`镜像站没有匹配的镜像: %s %s %s %s`, opt.Dist, opt.Release, opt.Arch, opt.Variant)
	}
	p.log(`匹配镜像 %s %s %s %s（构建 %s）`, opt.Dist, opt.Release, opt.Arch, opt.Variant, item.Build)
	final := remoteImageDir(opt.Dist, opt.Release, opt.Arch, opt.Variant)
	tmp := final + `.tmp-` + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := os.MkdirAll(tmp, 0o750); err != nil {
		return ImageEntry{}, fmt.Errorf(`创建缓存临时目录失败: %w`, err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := downloadPullImageFiles(pullDownloadTask{
		ctx: ctx, mirror: mirror, item: item, tmp: tmp, p: p, report: report,
	}); err != nil {
		return ImageEntry{}, err
	}
	if err := commitPullImageCache(item, tmp, final, server); err != nil {
		return ImageEntry{}, err
	}
	p.log(`✔ 拉取完成，镜像已写入缓存 %s`, final)
	entry, err := readRemoteImage(opt.Dist, opt.Release, opt.Arch, opt.Variant)
	if err != nil {
		return ImageEntry{}, err
	}
	// 拉取是后台任务，成功后立即刷新进程内镜像缓存，镜像页无需再等下一次全盘扫描。
	_, _ = RefreshImages()
	return entry, nil
}

func pullProgressReporter(onProgress func(int)) func(int) {
	return func(percent int) {
		if onProgress == nil {
			return
		}
		if percent < 0 {
			percent = 0
		} else if percent > 100 {
			percent = 100
		}
		onProgress(percent)
	}
}

type pullDownloadTask struct {
	ctx    context.Context
	mirror string
	item   lxcIndexEntry
	tmp    string
	p      pullLogger
	report func(int)
}

func downloadPullImageFiles(t pullDownloadTask) error {
	baseURL := t.mirror + `/` + strings.TrimPrefix(t.item.URL, `/`)
	sums, err := fetchSHA256SUMS(t.ctx, t.mirror, t.item.URL)
	if err != nil {
		return err
	}
	if sums == nil {
		t.p.log(`⚠ 镜像站未提供 SHA256SUMS，跳过完整性校验`)
	} else {
		t.p.log(`已获取 SHA256SUMS（%d 项），下载后逐项校验`, len(sums))
	}
	rootfsPath := filepath.Join(t.tmp, `rootfs.tar.xz`)
	metaPath := filepath.Join(t.tmp, `meta.tar.xz`)
	rootP := t.p
	rootP.percent = func(pct int) { t.report(2 + pct*88/100) }
	if err := downloadToFile(rootP, baseURL+`/rootfs.tar.xz`, rootfsPath); err != nil {
		return fmt.Errorf(`下载 rootfs 失败: %w`, err)
	}
	t.report(91)
	if err := verifyDownloaded(t.p, rootfsPath, sums); err != nil {
		return fmt.Errorf(`rootfs 完整性校验失败: %w`, err)
	}
	t.report(93)
	metaP := t.p
	metaP.percent = func(pct int) { t.report(94 + pct*4/100) }
	if err := downloadToFile(metaP, baseURL+`/meta.tar.xz`, metaPath); err != nil {
		return fmt.Errorf(`下载镜像元数据失败: %w`, err)
	}
	t.report(98)
	if err := verifyDownloaded(t.p, metaPath, sums); err != nil {
		return fmt.Errorf(`镜像元数据完整性校验失败: %w`, err)
	}
	t.report(99)
	t.p.log(`解包镜像元数据…`)
	if err := extractMetaArchive(t.ctx, metaPath, t.tmp); err != nil {
		return err
	}
	_ = os.Remove(metaPath)
	return nil
}

func commitPullImageCache(item lxcIndexEntry, tmp, final, server string) error {
	// #nosec G306 -- 缓存元数据仅面板进程可读，0640 保留组读权限。
	if err := os.WriteFile(filepath.Join(tmp, `build_id`), []byte(item.Build), 0o640); err != nil {
		return fmt.Errorf(`写入镜像版本失败: %w`, err)
	}
	// #nosec G306 -- 缓存元数据仅面板进程可读，0640 保留组读权限。
	_ = os.WriteFile(filepath.Join(tmp, `.gopanel-server`), []byte(server), 0o640)
	if err := os.RemoveAll(final); err != nil {
		return fmt.Errorf(`清理旧缓存失败: %w`, err)
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		return fmt.Errorf(`创建缓存目录失败: %w`, err)
	}
	// 同一父目录内 rename，失败时保留临时目录由 defer 清理，不会留下半成品。
	if err := os.Rename(tmp, final); err != nil {
		return fmt.Errorf(`写入镜像缓存失败: %w`, err)
	}
	return nil
}

func normalizePullMirror(raw string) (string, string, error) {
	text := strings.TrimSpace(raw)
	if strings.Compare(text, ``) == 0 {
		text = `https://mirrors.sdu.edu.cn/lxc-images`
	}
	if !strings.Contains(text, `://`) {
		text = `https://` + text
	}
	parsed, err := url.Parse(text)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 || parsed.User != nil || strings.Compare(parsed.RawQuery, ``) != 0 || strings.Compare(parsed.Fragment, ``) != 0 {
		return ``, ``, fmt.Errorf(`镜像站地址不合法: %s`, raw)
	}
	if strings.Compare(parsed.Scheme, `https`) != 0 {
		return ``, ``, fmt.Errorf(`LXC download 模板只支持 HTTPS 镜像站: %s`, raw)
	}
	path := strings.TrimRight(parsed.EscapedPath(), `/`)
	if strings.Compare(path, ``) == 0 || strings.Compare(path, `/`) == 0 {
		return ``, ``, fmt.Errorf(`镜像站地址需包含路径（如 /lxc-images）: %s`, raw)
	}
	host := parsed.Host + path
	return `https://` + host, host, nil
}

func fetchIndex(ctx context.Context, mirror string) ([]lxcIndexEntry, error) {
	client := pullHTTPClient()
	var lastErr error
	for _, suffix := range []string{`/meta/1.0/index-system.7`, `/meta/1.0/index-system`} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, mirror+suffix, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set(`User-Agent`, `lxc/5.0.2 compat:7`)
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || readErr != nil {
			lastErr = fmt.Errorf(`镜像索引返回 HTTP %d`, resp.StatusCode)
			continue
		}
		entries := parseIndex(string(body))
		if len(entries) > 0 {
			return entries, nil
		}
		lastErr = fmt.Errorf(`镜像索引为空`)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf(`镜像索引不可达`)
	}
	return nil, fmt.Errorf(`获取 LXC 镜像索引失败: %w`, lastErr)
}

func parseIndex(body string) []lxcIndexEntry {
	out := []lxcIndexEntry{}
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Split(strings.TrimSpace(line), `;`)
		if len(fields) != 6 || strings.Compare(fields[5], ``) == 0 {
			continue
		}
		out = append(out, lxcIndexEntry{
			Dist: fields[0], Release: fields[1], Arch: fields[2],
			Variant: fields[3], Build: fields[4], URL: fields[5],
		})
	}
	return out
}

func findIndexEntry(items []lxcIndexEntry, opt PullImageOptions) (lxcIndexEntry, bool) {
	for _, item := range items {
		if strings.Compare(item.Dist, opt.Dist) == 0 && strings.Compare(item.Release, opt.Release) == 0 &&
			strings.Compare(item.Arch, opt.Arch) == 0 && strings.Compare(item.Variant, opt.Variant) == 0 {
			return item, true
		}
	}
	return lxcIndexEntry{}, false
}

func extractMetaArchive(ctx context.Context, archive, dst string) error {
	// #nosec G204 G702 -- 固定 tar 二进制，路径参数来自面板缓存目录，不经过 shell。
	cmd := exec.CommandContext(ctx, `tar`, `-xJf`, archive, `-C`, dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf(`解包镜像元数据失败: %w: %s`, err, strings.TrimSpace(string(out)))
	}
	return nil
}
