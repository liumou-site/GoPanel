// store_repo_http.go 商店仓库源的远端文件读取。
package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// httpGetBytesContext 在给定上下文内发起 GET 请求并读取完整响应体
// （限制最大 4MiB，避免异常内容打爆内存）。同时返回响应的 Last-Modified
// （取不到返回零值），供「最后更新时间」回退使用。
func httpGetBytesContext(ctx context.Context, target string) ([]byte, time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	req.Header.Set(`User-Agent`, `GoPanel-Store/1.0`)
	resp, err := httpx.DefaultClient().Do(req)
	if err != nil || resp == nil {
		return nil, time.Time{}, fmt.Errorf(`请求 %s 失败: %w`, target, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, time.Time{}, fmt.Errorf(`请求 %s 返回 HTTP %d`, target, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf(`读取 %s 响应失败: %w`, target, err)
	}
	return data, lastModifiedTime(resp.Header), nil
}

// lastModifiedTime 解析响应头的 Last-Modified（缺失或格式异常时返回零值）
func lastModifiedTime(header http.Header) time.Time {
	value := strings.TrimSpace(header.Get(`Last-Modified`))
	if strings.Compare(value, ``) == 0 {
		return time.Time{}
	}
	parsed, err := http.ParseTime(value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}
