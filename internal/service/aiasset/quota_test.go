package aiasset

import (
	"strings"
	"testing"
)

func TestParseQuotaDeepSeek(t *testing.T) {
	body := []byte(`{"balance_infos":[{"currency":"CNY","granted_balance":"100.00","total_balance":"72.50","used_balance":"27.50"}]}`)
	result := quotaResult{}
	parseQuota(body, &result)
	if strings.Compare(result.Currency, `CNY`) != 0 || result.TotalGranted != 100 || result.TotalAvailable != 72.5 || result.TotalUsed != 27.5 {
		t.Fatalf(`DeepSeek 余额解析有误：%+v`, result)
	}
}

func TestParseQuotaOpenAI(t *testing.T) {
	result := quotaResult{}
	parseQuota([]byte(`{"total_granted":10,"total_used":4,"total_available":6}`), &result)
	if result.TotalAvailable != 6 || result.TotalUsed != 4 {
		t.Fatalf(`OpenAI credit_summary 解析有误：%+v`, result)
	}
}

func TestParseQuotaFallbackAndInvalidJSON(t *testing.T) {
	result := quotaResult{}
	parseQuota([]byte(`{"balance":"18.5","currency":"USD"}`), &result)
	if result.TotalAvailable != 18.5 {
		t.Fatalf(`通用 balance 字段解析有误：%+v`, result)
	}
	invalid := quotaResult{}
	parseQuota([]byte(`not-json`), &invalid)
	if invalid.TotalAvailable != 0 || strings.Compare(invalid.Message, ``) == 0 {
		t.Fatalf(`非法 JSON 应给出提示：%+v`, invalid)
	}
}

func TestParseQuotaZhipuLimits(t *testing.T) {
	result := quotaResult{}
	parseQuota([]byte(`{"data":{"level":"L1","limits":[{"percentage":37.5},{"percentage":62.5}]}}`), &result)
	if result.TotalAvailable != 62.5 || strings.Compare(result.AccountType, `L1`) != 0 {
		t.Fatalf(`智谱额度百分比解析有误：%+v`, result)
	}
}

func TestQuotaURLPriority(t *testing.T) {
	r := &Resolved{BaseURL: `https://api.example.com/v1`}
	if got := quotaURL(r); strings.Compare(got, `https://api.example.com/v1/v1/dashboard/billing/credit_summary`) != 0 {
		t.Fatalf(`默认余额地址有误：%s`, got)
	}
	r.QuotaURL = `https://billing.example.com/balance`
	if got := quotaURL(r); strings.Compare(got, r.QuotaURL) != 0 {
		t.Fatalf(`显式余额地址应优先：%s`, got)
	}
	r.QuotaURL = `/custom/balance`
	if got := quotaURL(r); strings.Compare(got, `https://api.example.com/v1/custom/balance`) != 0 {
		t.Fatalf(`相对余额地址应拼接服务地址：%s`, got)
	}
	r.BaseURL = ``
	r.QuotaURL = ``
	if got := quotaURL(r); strings.Compare(got, ``) != 0 {
		t.Fatalf(`无地址时不应生成余额地址：%s`, got)
	}
}

func TestAIAssetHelpers(t *testing.T) {
	if got := modelsURL(`https://api.example.com/v1/`); strings.Compare(got, `https://api.example.com/v1/models`) != 0 {
		t.Fatalf(`模型清单地址有误：%s`, got)
	}
	raw := marshalModels([]string{` a `, `a`, ``, `b`})
	items := parseModels(raw)
	if len(items) != 2 || strings.Compare(items[0], `a`) != 0 || strings.Compare(items[1], `b`) != 0 {
		t.Fatalf(`模型清单应去重去空白：%v`, items)
	}
	if got := parseModels(`not-json`); len(got) != 0 {
		t.Fatalf(`非法模型清单应回落空数组：%v`, got)
	}
	if got := maskKey(`sk-abcdefgh`); strings.Compare(got, `sk-****efgh`) != 0 {
		t.Fatalf(`密钥脱敏有误：%s`, got)
	}
	if got := redact(`key=sk-secret failed`, `sk-secret`); strings.Compare(got, `key=*** failed`) != 0 {
		t.Fatalf(`错误文案未脱敏：%s`, got)
	}
}
