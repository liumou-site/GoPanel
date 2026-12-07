package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	apikeysvc "cnb.cool/liumou178/GoPanel/internal/service/apikey"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// seedRestrictedIdentity 造一个只有 tasks:read 的普通角色与账号。
// 用于验证「Key 权限 ∩ 创建人 RBAC」：Key 即使勾了 dashboard，创建人角色
// 不具备 dashboard 时仍必须被拒绝。
func seedRestrictedIdentity() error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := uint(time.Now().Unix())
	u := &ngingdata.User{
		Username: `limited`, Password: `x`, Disabled: `N`, Online: `N`, Gender: `secret`,
	}
	if err = dbx.Create(u).Error; err != nil {
		return err
	}
	role := &rbacdata.Role{
		Name: `ops`, Title: `运维`, Description: `仅任务只读`, Created: now, Updated: now,
	}
	if err = dbx.Create(role).Error; err != nil {
		return err
	}
	if err = dbx.Create(&rbacdata.RolePermission{
		RoleID: role.ID, Resource: `tasks`, Action: rbacdata.ActionRead,
	}).Error; err != nil {
		return err
	}
	return dbx.Create(&rbacdata.UserRole{UserID: u.Id, RoleID: role.ID}).Error
}

// TestAPIKeyScopeIntersectsCreatorRBAC Key 自带 dashboard:read，但创建人
// 角色没有 dashboard 权限，业务请求必须 403；同 Key 的越权系统设置也必须 403。
func TestAPIKeyScopeIntersectsCreatorRBAC(t *testing.T) {
	e, _ := newApiKeyServer(t)
	if err := apikeysvc.SetEnabled(true); err != nil {
		t.Fatalf("开启 API Key 失败: %v", err)
	}
	key, err := apikeysvc.Create(apikeysvc.CreateInput{
		Name: `limited-key`, Whitelist: []string{`192.0.2.1`}, CreatedBy: `limited`,
		Permissions: []apikeysvc.Permission{{Resource: `dashboard`, Actions: []string{`read`}}},
	})
	if err != nil {
		t.Fatalf("创建受限 Key 失败: %v", err)
	}
	cases := []struct {
		path string
		want int
	}{
		{`/api/dashboard/summary`, http.StatusForbidden},
		{`/api/manager/settings/access`, http.StatusForbidden},
		{`/api/user/info`, http.StatusForbidden},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		withEntrance(req)
		req.Header.Set(`X-API-Key`, key.Key)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf(`%s 状态码 = %d，期望 %d：%s`, tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

// TestAPIKeyGuardMCPRequiresReadScope MCP 的 POST 按 read 判定：
// 无 mcp:read 的 Key 必须在进入 JSON-RPC 前被 403 拦截。
func TestAPIKeyGuardMCPRequiresReadScope(t *testing.T) {
	e, _ := newApiKeyServer(t)
	if err := apikeysvc.SetEnabled(true); err != nil {
		t.Fatalf("开启 API Key 失败: %v", err)
	}
	mcpKey, err := apikeysvc.Create(apikeysvc.CreateInput{
		Name: `mcp-key`, Whitelist: []string{`192.0.2.1`}, CreatedBy: `admin`,
		Permissions: []apikeysvc.Permission{
			{Resource: `mcp`, Actions: []string{`read`}},
		},
	})
	if err != nil {
		t.Fatalf("创建 MCP Key 失败: %v", err)
	}
	noMCPKey, err := apikeysvc.Create(apikeysvc.CreateInput{
		Name: `dashboard-key`, Whitelist: []string{`192.0.2.1`}, CreatedBy: `admin`,
		Permissions: []apikeysvc.Permission{{Resource: `dashboard`, Actions: []string{`read`}}},
	})
	if err != nil {
		t.Fatalf("创建普通 Key 失败: %v", err)
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	cases := []struct {
		key  string
		want int
	}{{mcpKey.Key, http.StatusOK}, {noMCPKey.Key, http.StatusForbidden}}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, `/api/mcp`, strings.NewReader(body))
		withEntrance(req)
		req.Header.Set(`Content-Type`, `application/json`)
		req.Header.Set(`X-API-Key`, tc.key)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf(`MCP 状态码 = %d，期望 %d：%s`, rec.Code, tc.want, rec.Body.String())
		}
	}
}
