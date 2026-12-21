package rbac

import (
	"strings"
	"testing"
)

// 新 RBAC 表名是当前实现规范；与旧 gopanel_user_role* 明确区分。
func TestTableNames(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"Role", (Role{}).TableName(), "auth_role"},
		{"RolePermission", (RolePermission{}).TableName(), "auth_role_permission"},
		{"UserRole", (UserRole{}).TableName(), "auth_user_role"},
	}
	for _, tc := range cases {
		if strings.Compare(tc.got, tc.want) != 0 {
			t.Errorf("%s.TableName() = %q，期望 %q", tc.name, tc.got, tc.want)
		}
	}
}
