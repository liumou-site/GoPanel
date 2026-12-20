// Package aiassistant AI 运维助手业务服务：服务商注册表、配置存储、上游客户端、
// 流式对话、上下文收集与命令审批执行。
package aiassistant

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

// Providers 返回前端服务商下拉元信息（官方地址固定，自定义允许手填）。
func Providers() []aidata.ProviderInfo {
	return []aidata.ProviderInfo{
		{ID: aidata.ProviderDeepSeek, Name: `DeepSeek 官方`, BaseURL: aidata.DeepSeekBaseURL, ModelMode: aidata.ModelModeSelect},
		{ID: aidata.ProviderXiaomi, Name: `小米 MiMo 官方`, BaseURL: aidata.XiaomiBaseURL, ModelMode: aidata.ModelModeSelect},
		{ID: aidata.ProviderCustom, Name: `自定义服务地址`, BaseURL: ``, ModelMode: aidata.ModelModeManual},
	}
}

// IsOfficial 是否为模型清单必须由官方接口提供的服务商。
func IsOfficial(p aidata.Provider) bool {
	return strings.Compare(string(p), string(aidata.ProviderDeepSeek)) == 0 || strings.Compare(string(p), string(aidata.ProviderXiaomi)) == 0
}

// ModelMode 返回该服务商的模型选择模式（select / manual）。
func ModelMode(p aidata.Provider) string {
	if IsOfficial(p) {
		return aidata.ModelModeSelect
	}
	return aidata.ModelModeManual
}

// OfficialBaseURL 返回官方服务商固定地址；非官方返回空串。
func OfficialBaseURL(p aidata.Provider) string {
	switch p {
	case aidata.ProviderDeepSeek:
		return aidata.DeepSeekBaseURL
	case aidata.ProviderXiaomi:
		return aidata.XiaomiBaseURL
	default:
		return ``
	}
}

// ResolveBaseURL 按服务商解析最终请求地址：
// 官方预设忽略前端传值强制用固定地址；自定义地址必须做 scheme/host/userinfo 校验。
func ResolveBaseURL(p aidata.Provider, custom string) (string, error) {
	if official := OfficialBaseURL(p); strings.Compare(official, ``) != 0 {
		return official, nil
	}
	if strings.Compare(string(p), string(aidata.ProviderCustom)) != 0 {
		return ``, fmt.Errorf(`未知的服务商类型：%s`, p)
	}
	return validateBaseURL(custom)
}

// validateBaseURL 校验自定义服务地址，去掉尾斜杠；禁止 userinfo、非 http(s)、空 host。
// 中转地址常带路径前缀（如 https://proxy.example.com/v1），保留 path。
func validateBaseURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if strings.Compare(value, ``) == 0 {
		return ``, fmt.Errorf(`自定义服务地址不能为空`)
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return ``, fmt.Errorf(`自定义服务地址格式错误：%w`, err)
	}
	if strings.Compare(strings.ToLower(parsed.Scheme), `https`) != 0 {
		return ``, fmt.Errorf(`自定义服务地址仅支持 HTTPS`)
	}
	if strings.Compare(parsed.Host, ``) == 0 || parsed.User != nil {
		return ``, fmt.Errorf(`自定义服务地址缺少主机或包含非法凭据信息`)
	}
	host := strings.ToLower(parsed.Hostname())
	if strings.Compare(host, `localhost`) == 0 || strings.HasSuffix(host, `.localhost`) {
		return ``, fmt.Errorf(`自定义服务地址不允许指向本机回环地址`)
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
			return ``, fmt.Errorf(`自定义服务地址不允许指向内网、回环或链路本地地址`)
		}
	}
	return strings.TrimRight(value, `/`), nil
}

// ResolvedConfig 一次上游调用所需的全部参数（APIKey 为明文，仅存在于进程内）。
type ResolvedConfig struct {
	Provider aidata.Provider
	BaseURL  string
	Model    string
	APIKey   string
}
