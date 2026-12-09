package service

import (
	"fmt"
	"strings"
)

// 支持的参数类型（前端按类型自动渲染控件）
const (
	StoreOptionTypeString   = `string`
	StoreOptionTypeText     = `text`
	StoreOptionTypePassword = `password`
	StoreOptionTypeNumber   = `number`
	StoreOptionTypeBoolean  = `boolean`
	StoreOptionTypeSelect   = `select`
	StoreOptionTypePort     = `port`
	StoreOptionTypeURL      = `url`
	StoreOptionTypeEmail    = `email`
	StoreOptionTypePath     = `path`
)

// storeOptionTypes 白名单：未知类型一律降级为 string，避免前端渲染异常
var storeOptionTypes = map[string]bool{
	StoreOptionTypeString: true, StoreOptionTypeText: true, StoreOptionTypePassword: true,
	StoreOptionTypeNumber: true, StoreOptionTypeBoolean: true, StoreOptionTypeSelect: true,
	StoreOptionTypePort: true, StoreOptionTypeURL: true, StoreOptionTypeEmail: true,
	StoreOptionTypePath: true,
}

// normalizeOptions 规范化参数定义数组
func normalizeOptions(raw []optionRaw) []StoreOption {
	out := make([]StoreOption, 0, len(raw))
	for _, o := range raw {
		if opt, ok := normalizeOption(o); ok {
			out = append(out, opt)
		}
	}
	return out
}

// normalizeOption 规范化单个参数定义；缺少 name/key 的定义视为无效
func normalizeOption(raw optionRaw) (StoreOption, bool) {
	opt := StoreOption{
		Name:        strings.TrimSpace(raw.Name),
		Key:         strings.TrimSpace(raw.Key),
		Label:       strings.TrimSpace(raw.Label),
		Type:        strings.ToLower(strings.TrimSpace(raw.Type)),
		Required:    raw.Required,
		Placeholder: strings.TrimSpace(raw.Placeholder),
		Description: strings.TrimSpace(raw.Description),
		Group:       strings.TrimSpace(raw.Group),
		Advanced:    raw.Advanced,
		Pattern:     strings.TrimSpace(raw.Pattern),
		Min:         raw.Min,
		Max:         raw.Max,
		MinLength:   raw.MinLength,
		MaxLength:   raw.MaxLength,
		Charset:     strings.ToLower(strings.TrimSpace(raw.Charset)),
		VisibleWhen: strings.TrimSpace(raw.VisibleWhen),
	}
	if strings.Compare(opt.Key, ``) == 0 {
		opt.Key = opt.Name
	}
	if strings.Compare(opt.Name, ``) == 0 || strings.Compare(opt.Key, ``) == 0 {
		return StoreOption{}, false
	}
	if !storeOptionTypes[opt.Type] {
		opt.Type = StoreOptionTypeString
	}
	if strings.Compare(opt.Label, ``) == 0 {
		opt.Label = opt.Name
	}
	if strings.Compare(opt.Type, StoreOptionTypeSelect) == 0 && len(raw.Options) == 0 {
		opt.Type = StoreOptionTypeString
	}
	opt.Default = stringifyOptionValue(raw.Default)
	opt.Recommended = stringifyOptionValue(raw.Recommended)
	for _, c := range raw.Options {
		value := strings.TrimSpace(c.Value)
		if strings.Compare(value, ``) == 0 {
			continue
		}
		label := strings.TrimSpace(c.Label)
		if strings.Compare(label, ``) == 0 {
			label = value
		}
		opt.Options = append(opt.Options, StoreOptionChoice{Value: value, Label: label})
	}
	return opt, true
}

// stringifyOptionValue 把 YAML/TOML 中的任意默认值统一转成字符串
func stringifyOptionValue(v any) string {
	switch value := v.(type) {
	case nil:
		return ``
	case string:
		return value
	case bool:
		if value {
			return `true`
		}
		return `false`
	case int64:
		return fmt.Sprintf(`%d`, value)
	case int:
		return fmt.Sprintf(`%d`, value)
	case float64:
		return trimFloat(value)
	default:
		return fmt.Sprintf(`%v`, value)
	}
}

// trimFloat 去掉浮点数无意义的小数尾巴（8080.0 → 8080）
func trimFloat(v float64) string {
	s := fmt.Sprintf(`%f`, v)
	s = strings.TrimRight(s, `0`)
	return strings.TrimSuffix(s, `.`)
}
