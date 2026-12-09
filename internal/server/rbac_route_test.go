package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"cnb.cool/liumou178/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/ipwhitelist"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"gorm.io/gorm"
)

// 非 admin 登录会话的路由级验证：
//   - /user/info 属于身份自服务，不能被业务角色权限拦住；
//   - /dashboard 读接口按 viewer 的 read 权限放行，写接口拒绝；
//   - 证明 Authz 用的是真实登录用户，而不是固定放行或固定拒绝。
func TestRBACRouteForNonAdminSession(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "rbac-route.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(operationlog.Reset)
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	settings.ResetStoreSettingsCacheForTest()
	if err = store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if err = createLoginUser(db, "admin", "admin123"); err != nil {
		t.Fatalf("创建管理员失败: %v", err)
	}
	if err = createLoginUser(db, "viewer", "viewer123"); err != nil {
		t.Fatalf("创建只读用户失败: %v", err)
	}
	// 初始化的存量补 admin 只作用于没有角色绑定的账号，必须先把 viewer
	// 绑定到只读角色，否则它会被升级兼容逻辑补成 admin，测试失去意义。
	viewerRole := rbacdata.Role{Name: "viewer", Title: "只读"}
	if err = db.Create(&viewerRole).Error; err != nil {
		t.Fatalf("创建只读角色失败: %v", err)
	}
	if err = db.Create(&rbacdata.RolePermission{
		RoleID: viewerRole.ID, Resource: `dashboard`, Action: rbacdata.ActionRead,
	}).Error; err != nil {
		t.Fatalf("创建只读权限失败: %v", err)
	}
	viewer := &ngingdata.User{}
	if err = db.Where(`username`, `viewer`).First(viewer).Error; err != nil {
		t.Fatalf("查询只读用户失败: %v", err)
	}
	if err = db.Create(&rbacdata.UserRole{UserID: viewer.Id, RoleID: viewerRole.ID}).Error; err != nil {
		t.Fatalf("绑定只读角色失败: %v", err)
	}
	if err = ipwhitelist.SaveEntries([]ipwhitelist.Entry{}); err != nil {
		t.Fatalf("重置白名单失败: %v", err)
	}
	cfg := &config.Config{
		DB:     config.DB{Type: "sqlite", Database: dbPath},
		Sys:    config.Sys{Env: "test"},
		Server: config.Server{Port: 12395},
	}
	s := server.New(cfg)
	if s.RBACErr != nil {
		t.Fatalf("RBAC 初始化失败: %v", s.RBACErr)
	}
	cookie, _ := newLoginSession(t, s.Engine, `viewer`, `viewer123`)

	// 身份自服务：即使 viewer 没有 user 资源权限也必须 200。
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, `/api/user/info`, nil)
	withEntrance(req)
	req.Header.Set(`Cookie`, cookie)
	s.Engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/user/info 状态码 = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var info struct {
		Data struct {
			Roles []string `json:"roles"`
		} `json:"data"`
	}
	if err = json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("解析用户信息失败: %v", err)
	}
	if len(info.Data.Roles) != 1 || strings.Compare(info.Data.Roles[0], `viewer`) != 0 {
		t.Fatalf("用户角色 = %v, want [viewer]", info.Data.Roles)
	}

	// viewer 只授了 dashboard read：GET 放行，POST 拒绝。
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, `/api/dashboard/summary`, nil)
	withEntrance(req)
	req.Header.Set(`Cookie`, cookie)
	s.Engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET dashboard 状态码 = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, `/api/dashboard/check`, nil)
	withEntrance(req)
	req.Header.Set(`Cookie`, cookie)
	s.Engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer POST dashboard 状态码 = %d, want 403: %s", rec.Code, rec.Body.String())
	}
}

func createLoginUser(db *gorm.DB, username, password string) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	u := &ngingdata.User{Username: username, Password: hash, Disabled: `N`, Online: `N`, Gender: `secret`}
	return db.Create(u).Error
}
