package nging

import (
	"strings"
	"testing"
)

// nging_* 中仍在使用的表名是数据库契约，逐个钉住防止迁移时误改；
// 旧任务/旧配置/旧角色/第三方登录表已被启动迁移清理，不再有模型。
func TestTableNames(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"CodeVerification", (CodeVerification{}).TableName(), "nging_code_verification"},
		{"User", (User{}).TableName(), "nging_user"},
		{"LoginLog", (LoginLog{}).TableName(), "nging_login_log"},
		{"SendingLog", (SendingLog{}).TableName(), "nging_sending_log"},
		{"OperationLog", (OperationLog{}).TableName(), "nging_operation_log"},
	}
	for _, tc := range cases {
		if strings.Compare(tc.got, tc.want) != 0 {
			t.Errorf("%s.TableName() = %q，期望 %q", tc.name, tc.got, tc.want)
		}
	}
}
