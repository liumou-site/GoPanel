package waf

import "testing"

// 表名是 GORM 与既有数据库表之间的契约：改错会让迁移查到不存在的表。
func TestTableNames(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"WafSetting", (WafSetting{}).TableName(), "waf_setting"},
		{"WafCustomRule", (WafCustomRule{}).TableName(), "waf_custom_rule"},
		{"WafSiteRule", (WafSiteRule{}).TableName(), "waf_site_rule"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s.TableName() = %q，期望 %q", tc.name, tc.got, tc.want)
		}
	}
}
