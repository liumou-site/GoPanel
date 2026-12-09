package aiasset

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

type quotaResult struct {
	HasQuota       bool
	TotalGranted   float64
	TotalUsed      float64
	TotalAvailable float64
	Currency       string
	AccountType    string
	Message        string
}

// queryQuota 查询账户余额：URL 优先级为账户覆盖 > 平台 > OpenAI 风格默认接口。
// 兼容 DeepSeek balance_infos、OpenAI credit_summary、通用 balance 字段、
// StepFun /v1/accounts 与智谱 data.limits[].percentage 等响应形态。
func (s *Service) queryQuota(r *Resolved) quotaResult {
	result := quotaResult{}
	url := quotaURL(r)
	if strings.Compare(url, ``) == 0 || !strings.HasPrefix(url, `http`) {
		result.Message = `未配置余额查询接口`
		return result
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		result.Message = redact(err.Error(), r.APIKey)
		return result
	}
	s.setAuth(req, r, r.QuotaAuthType)
	req.Header.Set(`Accept`, `application/json`)
	req.Header.Set(`User-Agent`, upstreamUserAgent)
	resp, err := httpx.Client(healthTimeout).Do(req)
	if err != nil || resp == nil {
		result.Message = `请求余额接口失败：` + redact(err.Error(), r.APIKey)
		return result
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxQuotaBody))
	if err != nil {
		result.Message = `读取余额响应失败：` + redact(err.Error(), r.APIKey)
		return result
	}
	if resp.StatusCode != http.StatusOK {
		result.Message = fmt.Sprintf(`余额接口返回 HTTP %d：%s`, resp.StatusCode,
			truncate(redact(strings.TrimSpace(string(body)), r.APIKey), 200))
		return result
	}
	result.HasQuota = true
	parseQuota(body, &result)
	return result
}

func quotaURL(r *Resolved) string {
	base := strings.TrimRight(r.BaseURL, `/`)
	if raw := strings.TrimSpace(r.QuotaURL); strings.Compare(raw, ``) != 0 {
		if strings.HasPrefix(raw, `http://`) || strings.HasPrefix(raw, `https://`) {
			return raw
		}
		return base + `/` + strings.TrimLeft(raw, `/`)
	}
	if strings.Compare(base, ``) == 0 {
		return ``
	}
	return base + `/v1/dashboard/billing/credit_summary`
}

func parseQuota(body []byte, result *quotaResult) {
	raw := map[string]any{}
	if err := json.Unmarshal(body, &raw); err != nil {
		result.Message = `余额响应不是合法 JSON`
		return
	}
	if infos, ok := raw[`balance_infos`].([]any); ok && len(infos) > 0 {
		if first, ok := infos[0].(map[string]any); ok {
			if cur, ok := first[`currency`].(string); ok {
				result.Currency = cur
			}
			result.TotalGranted = floatOr(first[`granted_balance`], 0)
			result.TotalAvailable = floatOr(first[`total_balance`], 0)
			result.TotalUsed = floatOr(first[`used_balance`], 0)
		}
		return
	}
	result.TotalGranted = floatOr(raw[`total_granted`], 0)
	result.TotalUsed = floatOr(raw[`total_used`], 0)
	result.TotalAvailable = floatOr(raw[`total_available`], 0)
	if result.TotalAvailable == 0 {
		result.TotalAvailable = floatOr(raw[`balance`], 0)
		if result.TotalAvailable == 0 {
			result.TotalAvailable = floatOr(raw[`available`], floatOr(raw[`remaining`], 0))
		}
	}
	if obj, _ := raw[`object`].(string); result.TotalAvailable == 0 && strings.EqualFold(obj, `account`) {
		result.TotalAvailable = floatOr(raw[`balance`], 0)
		result.TotalGranted = floatOr(raw[`total_voucher_balance`], result.TotalGranted)
		if typ, ok := raw[`type`].(string); ok {
			result.AccountType = typ
		}
	}
	if result.TotalAvailable != 0 {
		return
	}
	// 智谱 GLM：data.limits[].percentage 表示已用百分比，取剩余最多的一档。
	if data, ok := raw[`data`].(map[string]any); ok {
		if limits, ok := data[`limits`].([]any); ok {
			for _, item := range limits {
				lm, ok := item.(map[string]any)
				if !ok {
					continue
				}
				pct := floatOr(lm[`percentage`], -1)
				if pct >= 0 && 100-pct > result.TotalAvailable {
					result.TotalAvailable = 100 - pct
				}
			}
		}
		if lvl, ok := data[`level`].(string); ok {
			result.AccountType = lvl
		}
	}
}

func floatOr(v any, def float64) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case string:
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			return f
		}
	}
	return def
}
