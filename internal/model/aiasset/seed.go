package aiasset

// BuiltinPlatforms 内置 AI 平台清单（迁移时按 Key 幂等 upsert）。
//
// 字段参考 AkSwitch vendor_data_*.go 与 1Panel provider/catalog.go：
// BaseURL 为 OpenAI 兼容对话地址，QuotaURL 为余额接口，EnvKey 为应用注入变量名。
// 内置平台允许编辑，删除前由服务层校验是否被账户引用。
//
// ⚠️ 这里**不写** Models 清单：可用模型一律通过 ModelsURL 指向的官方 /models
// 接口实时获取（service/aiasset/models.go 的 FetchModels），面板只缓存同步结果。
// 预置清单一旦写死就会与服务商实际可用的模型脱节（下线、改名、区域差异）。
// DefaultModel 只是「留空时的回退默认值」，不是可用模型清单，仍可在此预置。
func BuiltinPlatforms() []Platform {
	return []Platform{
		{ // #nosec G101 -- 内置平台清单只有接口地址与注入变量名，不含任何密钥值
			Key: `deepseek`, Name: `DeepSeek`, BaseURL: `https://api.deepseek.com`,
			ModelsURL: `https://api.deepseek.com/v1/models`, QuotaURL: `https://api.deepseek.com/user/balance`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `DEEPSEEK_API_KEY`, DefaultModel: `deepseek-chat`,
			WebsiteURL: `https://platform.deepseek.com`,
			APIKeyURL:  `https://platform.deepseek.com/api_keys`, Builtin: true, Sort: 10,
		},
		{
			Key: `xiaomi`, Name: `小米 MiMo`, BaseURL: `https://api.xiaomimimo.com/v1`,
			ModelsURL:     `https://api.xiaomimimo.com/v1/models`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `XIAOMI_API_KEY`, DefaultModel: `mimo-v2.6-pro`,
			Builtin: true, Sort: 20,
		},
		{
			Key: `zhipu`, Name: `智谱 GLM`, BaseURL: `https://open.bigmodel.cn/api/paas/v4`,
			ModelsURL: `https://open.bigmodel.cn/api/paas/v4/models`,
			QuotaURL:  `https://open.bigmodel.cn/api/monitor/usage/quota/limit`, QuotaAuthType: QuotaAuthRaw,
			EnvKey: `ZHIPU_API_KEY`, DefaultModel: `glm-4.7`,
			WebsiteURL: `https://bigmodel.cn`, Builtin: true, Sort: 30,
		},
		{
			Key: `kimi`, Name: `Kimi`, BaseURL: `https://api.moonshot.cn/v1`,
			ModelsURL:     `https://api.moonshot.cn/v1/models`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `MOONSHOT_API_KEY`, DefaultModel: `kimi-k2.5`,
			WebsiteURL: `https://platform.moonshot.cn`,
			Builtin:    true, Sort: 40,
		},
		{
			Key: `bailian`, Name: `阿里云百炼`, BaseURL: `https://dashscope.aliyuncs.com/compatible-mode/v1`,
			ModelsURL:     `https://dashscope.aliyuncs.com/compatible-mode/v1/models`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `DASHSCOPE_API_KEY`, DefaultModel: `qwen-plus`,
			WebsiteURL: `https://bailian.console.aliyun.com`,
			Builtin:    true, Sort: 50,
		},
		{
			Key: `openai`, Name: `OpenAI`, BaseURL: `https://api.openai.com/v1`,
			ModelsURL:     `https://api.openai.com/v1/models`,
			QuotaURL:      `https://api.openai.com/v1/dashboard/billing/credit_summary`,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `OPENAI_API_KEY`, DefaultModel: `gpt-4o-mini`,
			WebsiteURL: `https://platform.openai.com`,
			Builtin:    true, Sort: 60,
		},
		{
			Key: `custom`, Name: `自定义 OpenAI 兼容服务`, BaseURL: ``,
			QuotaAuthType: QuotaAuthBearer, EnvKey: `CUSTOM_API_KEY`,
			DefaultModel: ``, Builtin: true, Sort: 90,
		},
	}
}
