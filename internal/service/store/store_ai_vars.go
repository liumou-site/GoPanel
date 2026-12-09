// store_ai_vars.go AI 平台账户绑定的校验与环境变量注入。
//
// 参考 1Panel AgentAccount 范式：只接受已验证账户，按平台 EnvKey（或应用
// [ai.env] 声明）把 API Key / 服务地址 / 模型写入 .env 与编排变量表；
// 计划预览只返回变量名，绝不回传密钥。
package service

import (
	"fmt"
	"sort"
	"strings"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	aiassetsvc "cnb.cool/liumou178/GoPanel/internal/service/aiasset"
)

const (
	aiFieldAccountUuid = `ai_0_account_uuid`
	aiFieldModel       = `ai_0_model`
	aiDefaultKeyVar    = `OPENAI_API_KEY`
	aiDefaultBaseVar   = `OPENAI_BASE_URL`
	aiDefaultModelVar  = `AI_MODEL`
)

// NormalizeAIRequest 从安装表单值中拆出 AI 绑定字段，返回清理后的变量表。
func NormalizeAIRequest(values map[string]string) (map[string]string, string, string) {
	cleaned := make(map[string]string, len(values))
	for key, value := range values {
		cleaned[key] = value
	}
	uuid, model := strings.TrimSpace(cleaned[aiFieldAccountUuid]), strings.TrimSpace(cleaned[aiFieldModel])
	delete(cleaned, aiFieldAccountUuid)
	delete(cleaned, aiFieldModel)
	return cleaned, uuid, model
}

// StorePlanAI 安装计划中的 AI 账户绑定概要（只展示变量名，不回传密钥）。
type StorePlanAI struct {
	AccountUuid  string   `json:"account_uuid"`
	AccountName  string   `json:"account_name"`
	PlatformName string   `json:"platform_name"`
	Model        string   `json:"model"`
	EnvKeys      []string `json:"env_keys"`
}

type storeAIResolve struct {
	vars map[string]string
	link *StorePlanAI
}

// aiTagKeywords 用于识别「AI 相关应用」：这类应用即使未在 app.toml 声明 [ai]，
// 安装向导也提供可选的账户绑定（参考 1Panel 对 Agent 类应用的内置识别）。
var aiTagKeywords = []string{`ai`, `llm`, `gpt`, `openai`, `claude`, `ollama`, `dify`, `agent`, `chatbot`, `deepseek`}

func storeAppNeedsAI(spec *StoreAppSpec) bool {
	for _, tag := range spec.Tags {
		lower := strings.ToLower(strings.TrimSpace(tag))
		for _, keyword := range aiTagKeywords {
			if strings.Compare(lower, keyword) == 0 || strings.Contains(lower, keyword+`-`) || strings.HasSuffix(lower, `-`+keyword) {
				return true
			}
		}
	}
	// 跳过短词 ai，避免 mail / tail 之类名称误判
	joined := strings.ToLower(spec.Category + `|` + spec.Ident + `|` + spec.Name)
	for _, keyword := range aiTagKeywords[1:] {
		if strings.Contains(joined, keyword) {
			return true
		}
	}
	return false
}

// normalizeStoreAI 规范化 app.toml 的 [ai] 声明。
func normalizeStoreAI(raw *appAIRaw) *StoreAI {
	if raw == nil {
		return nil
	}
	ai := &StoreAI{Required: raw.Required}
	if raw.Env != nil {
		ai.Env = StoreAIEnv{
			APIKey:  strings.TrimSpace(raw.Env.APIKey),
			BaseURL: strings.TrimSpace(raw.Env.BaseURL),
			Model:   strings.TrimSpace(raw.Env.Model),
		}
	}
	return ai
}

// resolveStoreAI 校验绑定账户并生成注入变量；未声明 [ai] 或未选择账户时返回 nil。
func resolveStoreAI(spec *StoreAppSpec, req *StoreApplyRequest) (*storeAIResolve, error) {
	if spec == nil || spec.AI == nil {
		return nil, nil
	}
	uuid := strings.TrimSpace(req.AIAccountUuid)
	if strings.Compare(uuid, ``) == 0 {
		if spec.AI.Required {
			return nil, fmt.Errorf(`该应用需要绑定 AI 平台账户，请先选择一个已验证账户`)
		}
		return nil, nil
	}
	account, err := aiassetsvc.Svc.GetAccount(uuid)
	if err != nil {
		return nil, fmt.Errorf(`绑定的 AI 平台账户不存在`)
	}
	if !account.Verified {
		return nil, fmt.Errorf(`所选 AI 平台账户尚未通过连接验证，请先在账户资产页执行验证`)
	}
	if strings.Compare(account.Enabled, aiassetdata.EnabledOff) == 0 {
		return nil, fmt.Errorf(`所选 AI 平台账户已停用`)
	}
	resolved, err := aiassetsvc.Svc.Resolve(uuid)
	if err != nil {
		return nil, err
	}
	keyVar := storeAIChoose(spec.AI.Env.APIKey, resolved.EnvKey, aiDefaultKeyVar)
	baseVar := storeAIChoose(spec.AI.Env.BaseURL, aiDefaultBaseVar)
	modelVar := storeAIChoose(spec.AI.Env.Model, aiDefaultModelVar)
	model := storeAIChoose(req.AIModel, resolved.Model)
	vars := map[string]string{
		keyVar: resolved.APIKey, baseVar: resolved.BaseURL, modelVar: model,
	}
	// 平台专用变量名（如 DEEPSEEK_API_KEY）与通用键同时注入，兼容只认平台键的应用。
	if strings.Compare(resolved.EnvKey, ``) != 0 && strings.Compare(resolved.EnvKey, keyVar) != 0 &&
		strings.Compare(resolved.EnvKey, baseVar) != 0 && strings.Compare(resolved.EnvKey, modelVar) != 0 {
		vars[resolved.EnvKey] = resolved.APIKey
	}
	keys := make([]string, 0, len(vars))
	for key := range vars {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return &storeAIResolve{vars: vars, link: &StorePlanAI{
		AccountUuid: uuid, AccountName: account.Name,
		PlatformName: resolved.PlatformName, Model: model, EnvKeys: keys,
	}}, nil
}

// aiBindingOf 从计划概要提取要落库的绑定关系。
func aiBindingOf(ai *StorePlanAI) (string, string) {
	if ai == nil {
		return ``, ``
	}
	return ai.AccountUuid, ai.Model
}

func storeAIChoose(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); strings.Compare(value, ``) != 0 {
			return value
		}
	}
	return ``
}
