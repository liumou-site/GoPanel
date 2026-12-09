package lxcapi

// images_pull_checksum.go 镜像下载完整性校验与拉取链路统一 HTTP 客户端：
// 获取镜像站构建目录的 SHA256SUMS（标准 sha256sum 格式）并在下载后校验
// rootfs.tar.xz / meta.tar.xz，校验和不匹配即拒绝写入缓存；同时拒绝
// HTTPS→HTTP 的降级跳转，防止镜像站用 302 把拉取链路劫持到明文通道。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// pullHTTPClient 拉取链路统一客户端：拒绝 https→http 降级跳转。
func pullHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 20 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf(`跳转次数过多`)
			}
			if len(via) > 0 && strings.Compare(via[len(via)-1].URL.Scheme, `https`) == 0 && strings.Compare(req.URL.Scheme, `https`) != 0 {
				return fmt.Errorf(`拒绝 HTTPS 降级跳转到 %s`, req.URL)
			}
			return nil
		},
	}
}

// fetchSHA256SUMS 获取构建目录的 SHA256SUMS。镜像站未提供（HTTP 404）时
// 返回 (nil, nil)，由调用方降级为跳过校验并告警；其余错误直接上抛。
func fetchSHA256SUMS(ctx context.Context, mirror, buildPath string) (map[string]string, error) {
	target := mirror + `/` + strings.TrimPrefix(buildPath, `/`) + `/SHA256SUMS`
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(`User-Agent`, `lxc/5.0.2 compat:7`)
	resp, err := pullHTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf(`获取 SHA256SUMS 失败: %w`, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(`SHA256SUMS 返回 HTTP %d`, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf(`读取 SHA256SUMS 失败: %w`, err)
	}
	sums := parseSHA256SUMS(string(body))
	if len(sums) == 0 {
		return nil, fmt.Errorf(`SHA256SUMS 内容为空或格式非法`)
	}
	return sums, nil
}

// parseSHA256SUMS 解析标准 sha256sum 文本（"<hex>  <file>"，文件名可带 * 前缀）。
func parseSHA256SUMS(body string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 || len(fields[0]) != 64 {
			continue
		}
		if _, err := hex.DecodeString(fields[0]); err != nil {
			continue
		}
		name := strings.TrimPrefix(fields[1], `*`)
		if strings.Compare(name, ``) == 0 {
			continue
		}
		out[name] = strings.ToLower(fields[0])
	}
	return out
}

// verifyDownloaded 按 SHA256SUMS 校验已下载文件；sums 为 nil 表示镜像站
// 未提供校验和（调用方已告警），跳过校验。
func verifyDownloaded(p pullLogger, path string, sums map[string]string) error {
	if sums == nil {
		return nil
	}
	base := filepath.Base(path)
	want, ok := sums[base]
	if !ok {
		return fmt.Errorf(`SHA256SUMS 不含 %s 的校验和，拒绝使用未经校验的镜像`, base)
	}
	// #nosec G304 -- path 由缓存临时目录与固定文件名组成，不接受任意用户路径。
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf(`计算 %s 校验和失败: %w`, base, err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if strings.Compare(got, want) != 0 {
		return fmt.Errorf(`%s SHA256 不匹配（期望 %s，实际 %s），镜像可能已被篡改`, base, want, got)
	}
	p.log(`✔ %s SHA256 校验通过`, base)
	return nil
}
