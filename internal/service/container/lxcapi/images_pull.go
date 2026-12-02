package lxcapi

// images_pull.go 从国内高校 lxc-images 镜像站下载 rootfs 与元数据到 LXC 缓存。
//
// download 模板原本要在“创建容器”时顺带下载并解包；面板把“拉取镜像”
// 拆成独立动作：只填充 /var/cache/lxc/download 缓存，不创建容器，避免用户
// 为了看镜像列表而先造一个容器。真正创建时 download 模板直接命中缓存。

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
}

type lxcIndexEntry struct {
	Dist, Release, Arch, Variant, Build, URL string
}

// PullImage 下载镜像索引并填充 LXC 本地缓存，返回缓存镜像条目。
func PullImage(ctx context.Context, opt PullImageOptions) (ImageEntry, error) {
	for _, part := range []string{opt.Dist, opt.Release, opt.Arch} {
		if !validImagePart(part) {
			return ImageEntry{}, fmt.Errorf(`镜像参数非法（仅字母数字 . _ -）: %q`, part)
		}
	}
	if opt.Variant == `` {
		opt.Variant = `default`
	}
	if !validImagePart(opt.Variant) {
		return ImageEntry{}, fmt.Errorf(`variant 非法: %q`, opt.Variant)
	}
	mirror, server, err := normalizePullMirror(opt.Mirror)
	if err != nil {
		return ImageEntry{}, err
	}
	index, err := fetchIndex(ctx, mirror)
	if err != nil {
		return ImageEntry{}, err
	}
	item, ok := findIndexEntry(index, opt)
	if !ok {
		return ImageEntry{}, fmt.Errorf(`镜像站没有匹配的镜像: %s %s %s %s`, opt.Dist, opt.Release, opt.Arch, opt.Variant)
	}

	final := remoteImageDir(opt.Dist, opt.Release, opt.Arch, opt.Variant)
	tmp := final + `.tmp-` + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := os.MkdirAll(tmp, 0o750); err != nil {
		return ImageEntry{}, fmt.Errorf(`创建缓存临时目录失败: %w`, err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	rootfsURL := mirror + `/` + strings.TrimPrefix(item.URL, `/`) + `/rootfs.tar.xz`
	metaURL := mirror + `/` + strings.TrimPrefix(item.URL, `/`) + `/meta.tar.xz`
	if err := downloadToFile(ctx, rootfsURL, filepath.Join(tmp, `rootfs.tar.xz`)); err != nil {
		return ImageEntry{}, fmt.Errorf(`下载 rootfs 失败: %w`, err)
	}
	if err := downloadToFile(ctx, metaURL, filepath.Join(tmp, `meta.tar.xz`)); err != nil {
		return ImageEntry{}, fmt.Errorf(`下载镜像元数据失败: %w`, err)
	}
	if err := extractMetaArchive(ctx, filepath.Join(tmp, `meta.tar.xz`), tmp); err != nil {
		return ImageEntry{}, err
	}
	_ = os.Remove(filepath.Join(tmp, `meta.tar.xz`))
	// #nosec G306 -- 缓存元数据仅面板进程可读，0640 保留组读权限。
	if err := os.WriteFile(filepath.Join(tmp, `build_id`), []byte(item.Build), 0o640); err != nil {
		return ImageEntry{}, fmt.Errorf(`写入镜像版本失败: %w`, err)
	}
	// #nosec G306 -- 缓存元数据仅面板进程可读，0640 保留组读权限。
	_ = os.WriteFile(filepath.Join(tmp, `.gopanel-server`), []byte(server), 0o640)
	if err := os.RemoveAll(final); err != nil {
		return ImageEntry{}, fmt.Errorf(`清理旧缓存失败: %w`, err)
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		return ImageEntry{}, fmt.Errorf(`创建缓存目录失败: %w`, err)
	}
	// 同一父目录内 rename，失败时保留临时目录由 defer 清理，不会留下半成品。
	if err := os.Rename(tmp, final); err != nil {
		return ImageEntry{}, fmt.Errorf(`写入镜像缓存失败: %w`, err)
	}
	return readRemoteImage(opt.Dist, opt.Release, opt.Arch, opt.Variant)
}

func normalizePullMirror(raw string) (string, string, error) {
	text := strings.TrimSpace(raw)
	if text == `` {
		text = `https://mirrors.sdu.edu.cn/lxc-images`
	}
	if !strings.Contains(text, `://`) {
		text = `https://` + text
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == `` || parsed.User != nil || parsed.RawQuery != `` || parsed.Fragment != `` {
		return ``, ``, fmt.Errorf(`镜像站地址不合法: %s`, raw)
	}
	if parsed.Scheme != `https` {
		return ``, ``, fmt.Errorf(`LXC download 模板只支持 HTTPS 镜像站: %s`, raw)
	}
	path := strings.TrimRight(parsed.EscapedPath(), `/`)
	if path == `` || path == `/` {
		return ``, ``, fmt.Errorf(`镜像站地址需包含路径（如 /lxc-images）: %s`, raw)
	}
	host := parsed.Host + path
	return `https://` + host, host, nil
}

func fetchIndex(ctx context.Context, mirror string) ([]lxcIndexEntry, error) {
	client := &http.Client{Timeout: 20 * time.Minute}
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
		if len(fields) != 6 || fields[5] == `` {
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
		if item.Dist == opt.Dist && item.Release == opt.Release &&
			item.Arch == opt.Arch && item.Variant == opt.Variant {
			return item, true
		}
	}
	return lxcIndexEntry{}, false
}

func downloadToFile(ctx context.Context, rawURL, dst string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set(`User-Agent`, `lxc/5.0.2 compat:7`)
	resp, err := (&http.Client{Timeout: 20 * time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(`HTTP %d: %s`, resp.StatusCode, rawURL)
	}
	// #nosec G304 -- dst 由缓存目录和固定文件名组成，不接受任意用户路径。
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err = io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func extractMetaArchive(ctx context.Context, archive, dst string) error {
	// #nosec G204 G702 -- 固定 tar 二进制，路径参数来自面板缓存目录，不经过 shell。
	cmd := exec.CommandContext(ctx, `tar`, `-xJf`, archive, `-C`, dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf(`解包镜像元数据失败: %w: %s`, err, strings.TrimSpace(string(out)))
	}
	return nil
}
