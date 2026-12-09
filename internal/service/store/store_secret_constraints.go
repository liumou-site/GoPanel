// store_secret_constraints.go 密码类安装参数的长度 / 字符集约束。
//
// JWT 密钥、会话密钥、Safeline token 等字段对长度和字符集有硬要求：
// 短于下限应用会拒绝启动，含特殊字符会破坏连接串 / 启动脚本。约束在
// app.toml 的 [[options]] 中声明，安装向导据此生成合规随机值并在提交前校验，
// 后端在安装时再校验一次（前端可绕过，后端不能信任）。
package service

import (
	"fmt"
	"regexp"
	"strings"
)

// 密码字段支持的字符集（空字符串 = 不限制，生成器默认使用 alphanumeric）
const (
	StoreSecretCharsetAlphanumeric = `alphanumeric`
	StoreSecretCharsetLetters      = `letters`
	StoreSecretCharsetDigits       = `digits`
	StoreSecretCharsetHex          = `hex`
	StoreSecretCharsetBase64       = `base64`
)

// storeSecretCharsetRule 字符集白名单与展示名
type storeSecretCharsetRule struct {
	label string
	re    *regexp.Regexp
}

var storeSecretCharsetRules = map[string]storeSecretCharsetRule{
	StoreSecretCharsetAlphanumeric: {`字母和数字`, regexp.MustCompile(`^[A-Za-z0-9]+$`)},
	StoreSecretCharsetLetters:      {`英文字母`, regexp.MustCompile(`^[A-Za-z]+$`)},
	StoreSecretCharsetDigits:       {`数字`, regexp.MustCompile(`^[0-9]+$`)},
	StoreSecretCharsetHex:          {`十六进制字符（0-9a-f）`, regexp.MustCompile(`^[0-9a-fA-F]+$`)},
	StoreSecretCharsetBase64:       {`Base64 字符`, regexp.MustCompile(`^[A-Za-z0-9+/]+={0,2}$`)},
}

// validateStoreOptionConstraints 校验 app.toml 中声明的密码约束本身是否合法。
// 放在 ParseStoreApp 阶段，描述写错时同步直接失败，而不是安装到一半才报错。
func validateStoreOptionConstraints(options []StoreOption) error {
	for _, opt := range options {
		if strings.Compare(opt.Type, StoreOptionTypePassword) != 0 {
			if opt.MinLength != nil || opt.MaxLength != nil || strings.Compare(opt.Charset, ``) != 0 {
				return fmt.Errorf(`参数 %s 声明了 min_length / max_length / charset，但这些约束仅支持 password 类型`, opt.Label)
			}
			continue
		}
		if opt.MinLength != nil && *opt.MinLength < 1 {
			return fmt.Errorf(`参数 %s 的 min_length 必须大于 0`, opt.Label)
		}
		if opt.MaxLength != nil && *opt.MaxLength < 1 {
			return fmt.Errorf(`参数 %s 的 max_length 必须大于 0`, opt.Label)
		}
		if opt.MinLength != nil && opt.MaxLength != nil && *opt.MinLength > *opt.MaxLength {
			return fmt.Errorf(`参数 %s 的 min_length 不能大于 max_length`, opt.Label)
		}
		if strings.Compare(opt.Charset, ``) != 0 {
			if _, ok := storeSecretCharsetRules[opt.Charset]; !ok {
				return fmt.Errorf(`参数 %s 的 charset=%q 不支持（可选：alphanumeric / letters / digits / hex / base64）`, opt.Label, opt.Charset)
			}
		}
	}
	return nil
}

// validateStorePasswordConstraints 校验提交的密码值是否满足长度与字符集约束。
// 只处理 password 类型；空值由必填校验负责，这里不重复报错。
func validateStorePasswordConstraints(opt StoreOption, value string) error {
	if strings.Compare(value, ``) == 0 {
		return nil
	}
	if opt.MinLength != nil && len(value) < *opt.MinLength {
		return fmt.Errorf(`参数 %s 长度不能少于 %d 位`, opt.Label, *opt.MinLength)
	}
	if opt.MaxLength != nil && len(value) > *opt.MaxLength {
		return fmt.Errorf(`参数 %s 长度不能超过 %d 位`, opt.Label, *opt.MaxLength)
	}
	if strings.Compare(opt.Charset, ``) == 0 {
		return nil
	}
	rule, ok := storeSecretCharsetRules[opt.Charset]
	if !ok || rule.re.MatchString(value) {
		return nil
	}
	return fmt.Errorf(`参数 %s 只能包含%s`, opt.Label, rule.label)
}
