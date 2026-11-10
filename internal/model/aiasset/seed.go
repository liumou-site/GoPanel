package aiasset

// BuiltinPlatforms 内置 AI 平台清单（迁移时按 Key 幂等 upsert）。
//
// 字段参考 AkSwitch vendor_data_*.go 与 1Panel provider/catalog.go：
// BaseURL 为 OpenAI 兼容对话地址，QuotaURL 为余额接口，EnvKey 为应用注入变量名。
// 内置平台允许编辑，删除前由服务层校验是否被账户引用。
func BuiltinPlatforms() []Platform {
	return []Platform{
		{
			Key: `deepseek`, Name: `DeepSeek`, BaseURL: `https://api.deepseek.com`,
			ModelsURL: `https://api.deepseek.com/v1/models`, QuotaURL: `https://api.deepseek.com/user/balance`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `DEEPSEEK_API_KEY`, DefaultModel: `deepseek-chat`,
			Models: `["deepseek-chat","deepseek-reasoner"]`, WebsiteURL: `https://platform.deepseek.com`,
			APIKeyURL: `https://platform.deepseek.com/api_keys`, Builtin: true, Sort: 10,
		},
		{
			Key: `xiaomi`, Name: `小米 MiMo`, BaseURL: `https://api.xiaomimimo.com/v1`,
			ModelsURL:     `https://api.xiaomimimo.com/v1/models`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `XIAOMI_API_KEY`, DefaultModel: `mimo-v2.6-pro`,
			Models: `["mimo-v2.6-pro","mimo-v2.6-flash"]`, Builtin: true, Sort: 20,
		},
		{
			Key: `zhipu`, Name: `智谱 GLM`, BaseURL: `https://open.bigmodel.cn/api/paas/v4`,
			ModelsURL: `https://open.bigmodel.cn/api/paas/v4/models`,
			QuotaURL:  `https://open.bigmodel.cn/api/monitor/usage/quota/limit`, QuotaAuthType: QuotaAuthRaw,
			EnvKey: `ZHIPU_API_KEY`, DefaultModel: `glm-4.7`, Models: `["glm-4.7","glm-4.7-flash"]`,
			WebsiteURL: `https://bigmodel.cn`, Builtin: true, Sort: 30,
		},
		{
			Key: `kimi`, Name: `Kimi`, BaseURL: `https://api.moonshot.cn/v1`,
			ModelsURL:     `https://api.moonshot.cn/v1/models`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `MOONSHOT_API_KEY`, DefaultModel: `kimi-k2.5`,
			Models: `["kimi-k2.5","kimi-k2-thinking"]`, WebsiteURL: `https://platform.moonshot.cn`,
			Builtin: true, Sort: 40,
		},
		{
			Key: `bailian`, Name: `阿里云百炼`, BaseURL: `https://dashscope.aliyuncs.com/compatible-mode/v1`,
			ModelsURL:     `https://dashscope.aliyuncs.com/compatible-mode/v1/models`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `DASHSCOPE_API_KEY`, DefaultModel: `qwen-plus`,
			Models: `["qwen-plus","qwen3-max","qwen-turbo"]`, WebsiteURL: `https://bailian.console.aliyun.com`,
			Builtin: true, Sort: 50,
		},
		{
			Key: `openai`, Name: `OpenAI`, BaseURL: `https://api.openai.com/v1`,
			ModelsURL:     `https://api.openai.com/v1/models`,
			QuotaURL:      `https://api.openai.com/v1/dashboard/billing/credit_summary`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `OPENAI_API_KEY`, DefaultModel: `gpt-4o-mini`,
			Models: `["gpt-4o-mini","gpt-4o"]`, WebsiteURL: `https://platform.openai.com`,
			Builtin: true, Sort: 60,
		},
		{
			Key: `custom`, Name: `自定义 OpenAI 兼容服务`, BaseURL: ``,
			ModelsURL: ``, QuotaAuthType: QuotaAuthBearer, EnvKey: `CUSTOM_API_KEY`,
			DefaultModel: ``, Models: `[]`, Builtin: true, Sort: 90,
		},
	}
}
