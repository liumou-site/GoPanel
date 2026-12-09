package service

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// builtinStoreVarPrefix 内置变量前缀（由系统注入，供 compose 模板引用）
const builtinStoreVarPrefix = `STORE_`

// StoreVariable 安装时确定的单个变量（key → value）
type StoreVariable struct {
	Key   string `json:"key"`   // 变量名
	Value string `json:"value"` // 变量值
}

// StoreRenderResult 变量渲染结果
type StoreRenderResult struct {
	Compose string            `json:"compose"` // 渲染后的编排文件
	Vars    map[string]string `json:"vars"`    // 合并后的变量表
	Values  []StoreVariable   `json:"values"`  // 变量列表（按 key 升序）
}

// ValidateStoreValues 校验用户提交的参数值（必填、类型、枚举、范围、正则）
func ValidateStoreValues(options []StoreOption, values map[string]string) error {
	return ValidateStoreValuesCustom(options, values, nil)
}

// ValidateStoreValuesCustom 校验参数值，custom 中的键允许脱离 select 枚举自由取值
// （安装向导「自定义标签」场景，如枚举里没有的 MySQL 5.7）
func ValidateStoreValuesCustom(options []StoreOption, values map[string]string, custom map[string]struct{}) error {
	// 校验基于并入声明默认值后的生效值：用户未填的键取 app.toml 的 default，
	// 与 BuildStoreVars 渲染时的取值规则一致，避免「表单有默认值仍报必填」
	effective := storeEffectiveValues(options, values)
	for _, opt := range options {
		_, allowCustom := custom[strings.TrimSpace(opt.Key)]
		if err := validateStoreOption(opt, effective[opt.Key], allowCustom); err != nil {
			return err
		}
	}
	return nil
}

// storeEffectiveValues 合并声明默认值：提交为空（或缺失）的键回退到 default
func storeEffectiveValues(options []StoreOption, values map[string]string) map[string]string {
	merged := make(map[string]string, len(values)+len(options))
	for key, value := range values {
		merged[key] = value
	}
	for _, opt := range options {
		if strings.Compare(merged[opt.Key], ``) == 0 && strings.Compare(opt.Default, ``) != 0 {
			merged[opt.Key] = opt.Default
		}
	}
	return merged
}

// validateStoreOption 校验单个参数值（allowCustom 时 select 可脱离枚举取值）
func validateStoreOption(opt StoreOption, value string, allowCustom bool) error {
	if opt.Required && strings.Compare(value, ``) == 0 {
		return fmt.Errorf(`参数 %s 不能为空`, opt.Label)
	}
	if strings.Compare(value, ``) == 0 {
		return nil
	}
	switch opt.Type {
	case StoreOptionTypeNumber:
		number, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fmt.Errorf(`参数 %s 必须是数字`, opt.Label)
		}
		if opt.Min != nil && number < *opt.Min {
			return fmt.Errorf(`参数 %s 不能小于 %v`, opt.Label, *opt.Min)
		}
		if opt.Max != nil && number > *opt.Max {
			return fmt.Errorf(`参数 %s 不能大于 %v`, opt.Label, *opt.Max)
		}
	case StoreOptionTypePort:
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf(`参数 %s 必须是 1-65535 之间的端口号`, opt.Label)
		}
	case StoreOptionTypeBoolean:
		if !isBoolLiteral(value) {
			return fmt.Errorf(`参数 %s 必须是 true 或 false`, opt.Label)
		}
	case StoreOptionTypeSelect:
		if !allowCustom && !storeChoiceExists(opt.Options, value) {
			return fmt.Errorf(`参数 %s 的取值不在可选项内`, opt.Label)
		}
	case StoreOptionTypePassword:
		if err := validateStorePasswordConstraints(opt, value); err != nil {
			return err
		}
	}
	if strings.Compare(opt.Pattern, ``) != 0 {
		if !matchOptPattern(opt.Pattern, value) {
			return fmt.Errorf(`参数 %s 不符合格式要求`, opt.Label)
		}
	}
	return nil
}

// matchOptPattern 正则匹配（正则非法时放行，避免因定义错误阻塞安装）
func matchOptPattern(pattern, value string) bool {
	matched, err := regexp.MatchString(pattern, value)
	if err != nil {
		return true
	}
	return matched
}

// BuildStoreVars 合并默认值与用户输入，并注入 STORE_* 内置变量
func BuildStoreVars(spec *StoreAppSpec, values map[string]string, extra map[string]string) (map[string]string, []StoreVariable) {
	vars := map[string]string{}
	for key, value := range extra {
		vars[key] = value
	}
	for _, opt := range spec.Options {
		if value, ok := values[opt.Key]; ok && strings.Compare(value, ``) != 0 {
			vars[opt.Key] = value
			continue
		}
		if strings.Compare(opt.Default, ``) != 0 {
			vars[opt.Key] = opt.Default
		}
	}
	vars[builtinStoreVarPrefix+`APP_IDENT`] = spec.Ident
	vars[builtinStoreVarPrefix+`APP_NAME`] = spec.Name
	vars[builtinStoreVarPrefix+`APP_VERSION`] = spec.Version
	// STORE_WAF_DIR 面板 WAF 规则目录（data/waf）的宿主机绝对路径：
	// 容器模式 nginx 应用把它挂载到容器 /waf 即可启用面板 WAF
	// （约定见 docs/store/spec.md「WAF 规则目录挂载」）。
	if abs, err := filepath.Abs(filepath.Join(`data`, `waf`)); err == nil {
		vars[builtinStoreVarPrefix+`WAF_DIR`] = abs
	}
	return vars, storeVariablesOf(vars)
}

// storeVariablesOf 把变量表转换为按 key 升序的列表（安装记录展示与落盘共用）
func storeVariablesOf(vars map[string]string) []StoreVariable {
	keys := make([]string, 0, len(vars))
	for key := range vars {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	list := make([]StoreVariable, 0, len(keys))
	for _, key := range keys {
		list = append(list, StoreVariable{Key: key, Value: vars[key]})
	}
	return list
}

// RenderStoreTemplate 渲染 ${VAR} 模板；未定义的变量渲染为空字符串
func RenderStoreTemplate(text string, vars map[string]string) string {
	if !strings.Contains(text, `${`) {
		return text
	}
	var sb strings.Builder
	sb.Grow(len(text))
	for i := 0; i < len(text); {
		start := strings.Index(text[i:], `${`)
		if start < 0 {
			sb.WriteString(text[i:])
			break
		}
		sb.WriteString(text[i : i+start])
		rest := text[i+start+2:]
		end := strings.Index(rest, `}`)
		if end < 0 {
			sb.WriteString(text[i+start:])
			break
		}
		key := strings.TrimSpace(rest[:end])
		sb.WriteString(storeVarString(vars[key]))
		i += start + 2 + end + 1
	}
	return sb.String()
}

// StoreComposeTemplate 说明（编排文件的变量处理约定）：
//
// 面板落盘的 compose.yaml 保留应用描述模板里的 ${VAR} 变量占位、不内联实际值；
// 实际取值（安装参数、渠道镜像 CHANNEL_IMAGE、数据库注入 DB_*/CACHE_* 等）只
// 写入同目录明文 .env。docker compose 创建/重建容器时自动读取项目目录 .env
// 完成插值（shell 环境 > .env，与 compose 官方一致性相同）——用户修改 .env
// 同名键即覆盖生效，改配置无需重装；.env 缺失的键插值为空字符串，行为与旧版
// 「未定义变量渲染为空串」一致。
//
// 因此安装链路上不再对模板做整体替换渲染；RenderStoreTemplate 仅用于局部取值
// （健康检查端口、渠道镜像解析等），见 store_healthcheck_inject.go / store_channel.go。

// CheckStoreRequired 检查应用声明的必填参数是否齐备（用于安装前校验）。
// custom 为用户标记「自定义取值」的参数键集合（select 脱离枚举）。
func CheckStoreRequired(spec *StoreAppSpec, values map[string]string, custom map[string]struct{}) error {
	if strings.Compare(spec.Ident, ``) == 0 {
		return berrors.ErrInvalidInput
	}
	// 安装版本 == 镜像标签：被后端接管的独立标签参数由安装版本注入，
	// 前端不再渲染这些控件，必填校验不能反过来要求用户提交它们。
	tagKeys := storeImageTagOptionKeys(spec)
	if len(tagKeys) == 0 {
		return ValidateStoreValuesCustom(spec.Options, values, custom)
	}
	hidden := make(map[string]bool, len(tagKeys))
	for _, key := range tagKeys {
		hidden[key] = true
	}
	options := make([]StoreOption, 0, len(spec.Options))
	for _, opt := range spec.Options {
		if !hidden[opt.Key] {
			options = append(options, opt)
		}
	}
	return ValidateStoreValuesCustom(options, values, custom)
}

// storeVarString 变量值转字符串（nil 视为空）
func storeVarString(v string) string { return v }

// isBoolLiteral 判断是否为布尔字面量
func isBoolLiteral(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case `1`, `0`, `true`, `false`, `yes`, `no`, `on`, `off`:
		return true
	}
	return false
}

// storeChoiceExists 判断取值是否命中枚举候选项
func storeChoiceExists(choices []StoreOptionChoice, value string) bool {
	for _, c := range choices {
		if strings.Compare(c.Value, value) == 0 {
			return true
		}
	}
	return false
}
