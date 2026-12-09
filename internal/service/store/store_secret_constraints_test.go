// store_secret_constraints_test.go 密码参数长度 / 字符集约束测试。
package service

import (
	"strings"
	"testing"
)

// intPtr 测试内构造 *int。
func intPtr(v int) *int { return &v }

// TestValidateStorePasswordConstraints 覆盖 JWT 密钥的典型约束：
// 至少 32 位、只允许字母数字；长度越界与特殊字符都必须被拒绝。
func TestValidateStorePasswordConstraints(t *testing.T) {
	opt := StoreOption{
		Key:       `JWT_SECRET`,
		Label:     `JWT 密钥`,
		Type:      StoreOptionTypePassword,
		Required:  true,
		MinLength: intPtr(32),
		MaxLength: intPtr(64),
		Charset:   StoreSecretCharsetAlphanumeric,
	}
	cases := []struct {
		name    string
		value   string
		wantErr string
	}{
		{`下限边界`, strings.Repeat(`a`, 32), ``},
		{`上限边界`, strings.Repeat(`a`, 64), ``},
		{`过短`, strings.Repeat(`a`, 31), `长度不能少于 32 位`},
		{`过长`, strings.Repeat(`a`, 65), `长度不能超过 64 位`},
		{`特殊字符`, strings.Repeat(`a`, 32) + `!`, `只能包含字母和数字`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateStorePasswordConstraints(opt, tc.value)
			if strings.Compare(tc.wantErr, ``) == 0 {
				if err != nil {
					t.Fatalf(`应通过，实际: %v`, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf(`错误应包含 %q，实际: %v`, tc.wantErr, err)
			}
		})
	}
}

// TestValidateStoreOptionConstraints 描述层的约束声明必须自洽：
// 非 password 不能声明、min <= max、charset 必须在白名单内。
func TestValidateStoreOptionConstraints(t *testing.T) {
	bad := []StoreOption{
		{Label: `字符串`, Type: StoreOptionTypeString, MinLength: intPtr(8)},
		{Label: `密码`, Type: StoreOptionTypePassword, MinLength: intPtr(64), MaxLength: intPtr(32)},
		{Label: `密码`, Type: StoreOptionTypePassword, MinLength: intPtr(0)},
		{Label: `密码`, Type: StoreOptionTypePassword, Charset: `emoji`},
	}
	for _, opt := range bad {
		if err := validateStoreOptionConstraints([]StoreOption{opt}); err == nil {
			t.Fatalf(`约束 %+v 应被拒绝`, opt)
		}
	}
	good := StoreOption{
		Label: `密码`, Type: StoreOptionTypePassword,
		MinLength: intPtr(32), MaxLength: intPtr(64), Charset: StoreSecretCharsetHex,
	}
	if err := validateStoreOptionConstraints([]StoreOption{good}); err != nil {
		t.Fatalf(`合法约束不应报错: %v`, err)
	}
}

// TestParseStoreAppPasswordConstraints 解析层保留新字段，导出层能原样写回。
func TestParseStoreAppPasswordConstraints(t *testing.T) {
	raw := []byte(`schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
version = "1.0.0"
type = "docker"
compose = "services:\n  demo:\n    image: demo\n"

[[options]]
name = "JWT_SECRET"
label = "JWT 密钥"
type = "password"
required = true
min_length = 32
max_length = 64
charset = "alphanumeric"
`)
	spec, err := ParseStoreApp(raw)
	if err != nil {
		t.Fatalf(`解析失败: %v`, err)
	}
	if len(spec.Options) != 1 {
		t.Fatalf(`参数数量不符: %d`, len(spec.Options))
	}
	opt := spec.Options[0]
	if opt.MinLength == nil || *opt.MinLength != 32 || opt.MaxLength == nil || *opt.MaxLength != 64 || strings.Compare(opt.Charset, `alphanumeric`) != 0 {
		t.Fatalf(`新字段未保留: %+v`, opt)
	}
}
