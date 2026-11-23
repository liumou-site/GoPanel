// http.go ACME 相关外呼的统一 HTTP 客户端与响应处理。
//
// 说明：签发/续期是后台任务，请求必须带超时，避免网络异常时 goroutine 悬挂；
// 响应体在返回给上层时统一截断，防止把厂商返回的大段内容写进日志或数据库。
package acme

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

const (
	// httpTimeout 单次外呼超时
	httpTimeout = 20 * time.Second
	// maxResponseBytes 读取响应体的上限（防止异常响应撑爆内存）
	maxResponseBytes = 1 << 20
	// maxErrorBody 错误信息中保留的响应体长度
	maxErrorBody = 300
)

// client 共享 HTTP 客户端（连接复用）。Transport 经 httpx 走面板「代理地址」
// 设置（NameSilo / DNSPod 旧版 API 等外呼可能需要代理）。
var client = httpx.Client(httpTimeout)

// doRequest 执行请求并读取响应体（返回状态码供调用方分诊）
func doRequest(req *http.Request) ([]byte, int, error) {
	resp, err := client.Do(req)
	if err != nil || resp == nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

// truncate 截断过长文本（用于错误信息）
func truncate(s string, limit int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", ` `))
	if limit <= 0 || len(s) <= limit {
		return s
	}
	return s[:limit] + `...`
}

// statusError 构造带响应体摘要的错误
func statusError(name string, status int, body []byte) error {
	return fmt.Errorf(`%s 接口返回 HTTP %d: %s`, name, status, truncate(string(body), maxErrorBody))
}
