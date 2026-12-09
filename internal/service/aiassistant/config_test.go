// config_test.go AI 服务草稿解析与保存校验回归测试。
package aiassistant

import (
	"errors"
	"strings"
	"testing"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

const testAPIKey = `sk-test-key`

// TestResolveDraftAllowsEmptyModel 拉取模型清单时无需模型名，官方地址强制固定。
func TestResolveDraftAllowsEmptyModel(t *testing.T) {
	cases := []struct {
		name     string
		provider aidata.Provider
		wantBase string
	}{
		{`DeepSeek 官方`, aidata.ProviderDeepSeek, aidata.DeepSeekBaseURL},
		{`小米 MiMo 官方`, aidata.ProviderXiaomi, aidata.XiaomiBaseURL},
	}
	svc := NewService()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rc, err := svc.ResolveDraft(&aidata.AiDraft{Provider: tc.provider, APIKey: testAPIKey})
			if err != nil {
				t.Fatalf(`空模型应可解析草稿：%v`, err)
			}
			if strings.Compare(rc.Model, ``) != 0 {
				t.Fatalf(`模型名应保持为空，实际 %q`, rc.Model)
			}
			if strings.Compare(rc.BaseURL, tc.wantBase) != 0 {
				t.Fatalf(`官方地址应为 %s，实际 %s`, tc.wantBase, rc.BaseURL)
			}
			if strings.Compare(string(rc.Provider), string(tc.provider)) != 0 || strings.Compare(rc.APIKey, testAPIKey) != 0 {
				t.Fatalf(`服务商或密钥解析有误：%+v`, rc)
			}
		})
	}
}

// TestResolveDraftNormalizesFields 模型名与密钥去空白，自定义地址去尾斜杠。
func TestResolveDraftNormalizesFields(t *testing.T) {
	svc := NewService()
	rc, err := svc.ResolveDraft(&aidata.AiDraft{
		Provider: aidata.ProviderCustom,
		BaseURL:  `https://proxy.example.com/v1/`,
		Model:    `  deepseek-chat  `,
		APIKey:   `  ` + testAPIKey + `  `,
	})
	if err != nil {
		t.Fatalf(`合法草稿应解析成功：%v`, err)
	}
	if strings.Compare(rc.Model, `deepseek-chat`) != 0 {
		t.Fatalf(`模型名应去空白，实际 %q`, rc.Model)
	}
	if strings.Compare(rc.APIKey, testAPIKey) != 0 {
		t.Fatalf(`密钥应去空白，实际 %q`, rc.APIKey)
	}
	if strings.Compare(rc.BaseURL, `https://proxy.example.com/v1`) != 0 {
		t.Fatalf(`自定义地址应去掉尾斜杠，实际 %s`, rc.BaseURL)
	}
}

// TestResolveDraftRejectsInvalidInput 缺密钥、非法服务商与非法地址仍被拒绝。
func TestResolveDraftRejectsInvalidInput(t *testing.T) {
	svc := NewService()
	cases := []struct {
		name  string
		draft *aidata.AiDraft
		want  error
	}{
		{`nil 草稿`, nil, ErrInvalidInput},
		{`官方缺密钥`, &aidata.AiDraft{Provider: aidata.ProviderDeepSeek}, ErrKeyMissing},
		{`官方密钥为空白`, &aidata.AiDraft{Provider: aidata.ProviderDeepSeek, APIKey: `   `}, ErrKeyMissing},
		{`未知服务商`, &aidata.AiDraft{Provider: `unknown`, APIKey: testAPIKey}, ErrInvalidInput},
		{`自定义地址缺失`, &aidata.AiDraft{Provider: aidata.ProviderCustom, APIKey: testAPIKey}, ErrInvalidInput},
		{`自定义地址协议非法`, &aidata.AiDraft{Provider: aidata.ProviderCustom, BaseURL: `ftp://proxy.example.com`, APIKey: testAPIKey}, ErrInvalidInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ResolveDraft(tc.draft)
			if !errors.Is(err, tc.want) {
				t.Fatalf(`期望 %v，实际 %v`, tc.want, err)
			}
		})
	}
}

// TestSaveStillRequiresModel 保存配置仍强制模型名，避免清单接口放宽后影响保存语义。
func TestSaveStillRequiresModel(t *testing.T) {
	svc := NewService()
	cases := []struct {
		name string
		req  *aidata.SaveConfigRequest
	}{
		{`nil 请求`, nil},
		{`空模型`, &aidata.SaveConfigRequest{Provider: aidata.ProviderDeepSeek, APIKey: testAPIKey}},
		{`空白模型`, &aidata.SaveConfigRequest{Provider: aidata.ProviderDeepSeek, Model: `   `, APIKey: testAPIKey}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Save(tc.req)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf(`空模型应拒绝保存，实际 %v`, err)
			}
		})
	}
}
