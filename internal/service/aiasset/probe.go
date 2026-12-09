package aiasset

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

const (
	healthTimeout     = 5 * time.Second
	healthSlowAfter   = 3 * time.Second
	maxUpstreamBody   = 1 << 20
	maxQuotaBody      = 2 << 20
	upstreamUserAgent = `GoPanel-AIAsset/1.0`
)

type healthResult struct {
	Status     string
	KeyValid   bool
	ResponseMs int64
	HTTPStatus int
	Message    string
}

// checkHealth 用 GET /models 做免费连通性探测（不消耗 token）。
// 401/403 判定密钥无效；2xx 按耗时区分正常/慢；其余为失败。
func (s *Service) checkHealth(r *Resolved) healthResult {
	result := healthResult{Status: aiassetdata.HealthFailed}
	if strings.Compare(strings.TrimSpace(r.APIKey), ``) == 0 {
		result.Message = `API Key 为空`
		return result
	}
	url := firstNonEmpty(r.ModelsURL, modelsURL(r.BaseURL))
	if !strings.HasPrefix(url, `http://`) && !strings.HasPrefix(url, `https://`) {
		result.Message = `服务地址未配置或格式不正确`
		return result
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		result.Message = redact(err.Error(), r.APIKey)
		return result
	}
	s.setAuth(req, r, aiassetdata.QuotaAuthBearer)
	req.Header.Set(`Accept`, `application/json`)
	req.Header.Set(`User-Agent`, upstreamUserAgent)
	start := time.Now()
	resp, err := httpx.Client(healthTimeout).Do(req)
	result.ResponseMs = time.Since(start).Milliseconds()
	if err != nil || resp == nil {
		result.Message = fmt.Sprintf(`连接失败/超时（%ds）：%s`, int(healthTimeout.Seconds()), redact(err.Error(), r.APIKey))
		return result
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxUpstreamBody))
	result.HTTPStatus = resp.StatusCode
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		result.Message = fmt.Sprintf(`认证失败（HTTP %d）`, resp.StatusCode)
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		result.KeyValid = true
		if time.Since(start) > healthSlowAfter {
			result.Status = aiassetdata.HealthSlow
		} else {
			result.Status = aiassetdata.HealthOK
		}
		result.Message = fmt.Sprintf(`连接正常，Key 有效（TTFB %dms）`, result.ResponseMs)
	default:
		result.Message = fmt.Sprintf(`模型清单接口返回 HTTP %d`, resp.StatusCode)
	}
	return result
}

// setAuth 按鉴权方式写入请求头（bearer / raw / x-api-key）。
func (s *Service) setAuth(req *http.Request, r *Resolved, quotaAuth string) {
	mode := strings.ToLower(strings.TrimSpace(quotaAuth))
	if strings.Compare(mode, aiassetdata.QuotaAuthRaw) == 0 {
		req.Header.Set(`Authorization`, r.APIKey)
		return
	}
	if strings.EqualFold(r.AuthMode, `x-api-key`) {
		req.Header.Set(`x-api-key`, r.APIKey)
		req.Header.Set(`anthropic-version`, `2023-06-01`)
		return
	}
	req.Header.Set(`Authorization`, `Bearer `+r.APIKey)
}
