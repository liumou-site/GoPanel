// test.go 代理连通性测试（设置页「测试连接」按钮的后端实现）。
package httpx

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultTestTarget 连通性测试默认目标：204 无正文、境外可达，
// 能真实验证「经代理出网」的完整链路。
const DefaultTestTarget = `https://www.gstatic.com/generate_204`

// DefaultTestTimeout 连通性测试默认超时。
const DefaultTestTimeout = 10 * time.Second

// ProxyTest 经指定代理发起一次真实 GET，验证代理链路可用。
// addr 为空时测当前生效配置（均未配置则报错）；target 为空用默认目标。
// 返回 HTTP 状态码与总耗时；err 为 nil 且状态码 < 400 即视为成功。
func ProxyTest(addr, target string, timeout time.Duration) (int, time.Duration, error) {
	addr = strings.TrimSpace(addr)
	if strings.Compare(addr, ``) == 0 {
		addr = CurrentProxyURL()
		if strings.Compare(addr, ``) == 0 {
			return 0, 0, errors.New(`未配置代理地址`)
		}
	}
	u, err := ParseProxyURL(addr)
	if err != nil {
		return 0, 0, err
	}
	target = strings.TrimSpace(target)
	if strings.Compare(target, ``) == 0 {
		target = DefaultTestTarget
	}
	if !strings.Contains(target, `://`) {
		target = `https://` + target
	}
	// 独立 Transport（而非共享 Base）：测试的是**用户填写的**地址，
	// 不应受也不应影响当前生效配置。
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(u)
	client := &http.Client{Transport: tr, Timeout: timeout}
	start := time.Now()
	resp, err := client.Get(target)
	latency := time.Since(start)
	if err != nil || resp == nil {
		return 0, latency, fmt.Errorf(`经代理请求失败: %w`, err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
	if resp.StatusCode >= 400 {
		return resp.StatusCode, latency, fmt.Errorf(`目标返回异常状态 %d`, resp.StatusCode)
	}
	return resp.StatusCode, latency, nil
}
