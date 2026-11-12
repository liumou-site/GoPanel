package nging

import "testing"

// nging_* 是历史表，表名即与既有数据库的契约，逐个钉住防止迁移时误改。
func TestTableNames(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"Config", (Config{}).TableName(), "nging_config"},
		{"CodeVerification", (CodeVerification{}).TableName(), "nging_code_verification"},
		{"Task", (Task{}).TableName(), "nging_task"},
		{"User", (User{}).TableName(), "nging_user"},
		{"TaskGroup", (TaskGroup{}).TableName(), "nging_task_group"},
		{"TaskLog", (TaskLog{}).TableName(), "nging_task_log"},
		{"LoginLog", (LoginLog{}).TableName(), "nging_login_log"},
		{"UserRole", (UserRole{}).TableName(), "nging_user_role"},
		{"SendingLog", (SendingLog{}).TableName(), "nging_sending_log"},
		{"OperationLog", (OperationLog{}).TableName(), "nging_operation_log"},
		{"UserRolePermission", (UserRolePermission{}).TableName(), "nging_user_role_permission"},
		{"UserOauth", (UserOauth{}).TableName(), "nging_user_oauth"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s.TableName() = %q，期望 %q", tc.name, tc.got, tc.want)
		}
	}
}
