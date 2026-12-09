package apikey

import (
	"strings"
	"testing"
)

func TestCatalogExcludesManagementResources(t *testing.T) {
	forbidden := []string{
		`user`, `manager/settings`, `manager/apikey`, `system`, `upgrade`, `backup`,
		`operation-log`, `login-lock`, `config-sync`, `nodeagent`, `ssh`, `desktop`, `bastion`,
	}
	for _, item := range Catalog() {
		for _, bad := range forbidden {
			if strings.Compare(item.Resource, bad) == 0 {
				t.Fatalf(`业务权限目录不应包含管理资源 %s`, bad)
			}
		}
	}
}

func TestValidatePermissions(t *testing.T) {
	if _, err := ValidatePermissions(nil); err == nil {
		t.Fatal(`空权限应拒绝`)
	}
	if _, err := ValidatePermissions([]Permission{{Resource: `user`, Actions: []string{`read`}}}); err == nil {
		t.Fatal(`未列入目录的资源应拒绝`)
	}
	if _, err := ValidatePermissions([]Permission{{Resource: `dashboard`, Actions: []string{`write`}}}); err == nil {
		t.Fatal(`dashboard 只读，write 应拒绝`)
	}
	got, err := ValidatePermissions([]Permission{
		{Resource: `manager/container`, Actions: []string{`write`, `read`, `read`}},
		{Resource: `dashboard`, Actions: []string{`read`}},
	})
	if err != nil {
		t.Fatalf(`合法权限不应报错: %v`, err)
	}
	// 结果按目录顺序归一化：dashboard 在 manager/container 之前。
	if len(got) != 2 || strings.Compare(got[0].Resource, `dashboard`) != 0 || len(got[0].Actions) != 1 {
		t.Fatalf(`权限归一化结果不符: %+v`, got)
	}
	if strings.Compare(got[1].Resource, `manager/container`) != 0 || len(got[1].Actions) != 2 || strings.Compare(got[1].Actions[0], `read`) != 0 {
		t.Fatalf(`动作顺序不符: %+v`, got[1])
	}
}

func TestPermissionsAllowAndAuthorize(t *testing.T) {
	perms := []Permission{{Resource: `tasks`, Actions: []string{`read`}}}
	if !PermissionsAllow(perms, `tasks`, `read`) {
		t.Fatal(`tasks:read 应放行`)
	}
	if PermissionsAllow(perms, `tasks`, `write`) {
		t.Fatal(`任务写权限未授予，不应放行`)
	}
	setCacheForTest(&state{Enabled: true, Keys: []Key{
		{ID: `k1`, Key: KeyPrefix + `secret`, Enabled: true, Permissions: perms},
		{ID: `old`, Key: KeyPrefix + `old`, Enabled: true}, // 旧 Key 无权限 = 全部拒绝
	}})
	t.Cleanup(func() { setCacheForTest(nil) })
	if !Authorize(`k1`, `tasks`, `read`) {
		t.Fatal(`Key 有 tasks:read 应放行`)
	}
	if Authorize(`k1`, `manager/settings`, `read`) || Authorize(`old`, `tasks`, `read`) {
		t.Fatal(`越权资源或旧 Key 应拒绝`)
	}
}

func TestCreateAndUpdatePermissions(t *testing.T) {
	newAPIKeyTestDB(t)
	if err := SetEnabled(true); err != nil {
		t.Fatalf(`开启失败: %v`, err)
	}
	key, err := Create(CreateInput{
		Name: `perm`, Whitelist: []string{`127.0.0.1`}, CreatedBy: `admin`,
		Permissions: []Permission{{Resource: `tasks`, Actions: []string{`read`}}},
	})
	if err != nil {
		t.Fatalf(`创建失败: %v`, err)
	}
	if !Authorize(key.ID, `tasks`, `read`) {
		t.Fatal(`创建后 Key 应具备 tasks:read`)
	}
	// nil 表示不修改；非 nil 时校验并覆盖。
	updated, err := Update(key.ID, UpdateInput{Permissions: []Permission{{Resource: `proxy`, Actions: []string{`read`, `write`}}}})
	if err != nil {
		t.Fatalf(`更新失败: %v`, err)
	}
	if len(updated.Permissions) != 1 || strings.Compare(updated.Permissions[0].Resource, `proxy`) != 0 {
		t.Fatalf(`更新后权限不符: %+v`, updated.Permissions)
	}
	if _, err := Update(key.ID, UpdateInput{Permissions: []Permission{{Resource: `user`, Actions: []string{`read`}}}}); err == nil {
		t.Fatal(`更新为管理资源应拒绝`)
	}
	kept, err := Update(key.ID, UpdateInput{Remark: `仍保留权限`})
	if err != nil {
		t.Fatalf(`更新备注失败: %v`, err)
	}
	if len(kept.Permissions) != 1 || strings.Compare(kept.Permissions[0].Resource, `proxy`) != 0 {
		t.Fatalf(`nil 权限不应修改现有权限: %+v`, kept.Permissions)
	}
}
