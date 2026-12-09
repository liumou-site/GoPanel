// access_test.go 访问地址设置：规范化与校验（纯函数，不依赖数据库）。
package settings

import (
	"strings"
	"testing"
)

func TestNormalizeAccessAddress(t *testing.T) {
	cases := map[string]string{
		``:                           ``,
		`   `:                        ``,
		`http://1.2.3.4:12395`:       `http://1.2.3.4:12395`,
		`https://panel.example.com/`: `https://panel.example.com`,
		`  http://1.2.3.4/  `:        `http://1.2.3.4`,
	}
	for in, want := range cases {
		if got := NormalizeAccessAddress(in); strings.Compare(got, want) != 0 {
			t.Errorf("NormalizeAccessAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateAccessAddress(t *testing.T) {
	valid := []string{
		``,                          // 留空 = 未配置
		`http://192.168.1.10:12395`, // 面板访问地址（含端口）
		`https://panel.example.com`, // 域名（反代场景）
		`192.168.1.10`,              // 裸 IP（缺协议自动补）
		`192.168.1.10:8080`,         // IP + 端口
		`panel.example.com:8443`,    // 域名 + 端口
	}
	for _, in := range valid {
		got, err := ValidateAccessAddress(in)
		if err != nil {
			t.Errorf("ValidateAccessAddress(%q) 不应报错: %v", in, err)
			continue
		}
		if strings.Compare(strings.TrimSpace(got), got) != 0 {
			t.Errorf("ValidateAccessAddress(%q) 应去掉首尾空白: %q", in, got)
		}
	}

	invalid := []string{
		`http://192.168.1.10/a`,           // 带路径
		`http://example.com?x=1`,          // 带查询参数
		`192.168.1.10\n`,                  // 控制字符
		`http://exa mple.com`,             // URL 解析失败
		strings.Repeat(`a`, 201) + `.com`, // 超长
	}
	for _, in := range invalid {
		if _, err := ValidateAccessAddress(in); err == nil {
			t.Errorf("ValidateAccessAddress(%q) 应被拒绝", in)
		}
	}
}
