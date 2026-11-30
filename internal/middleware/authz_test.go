package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
	rbacsvc "cnb.cool/liumou178/GoPanel/internal/service/rbac"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func TestAuthzEnforcesResourceAndAction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "authz.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err = store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	admin := &ngingdata.User{Username: "admin", Disabled: `N`, Online: `N`, Gender: `secret`}
	viewer := &ngingdata.User{Username: "viewer", Disabled: `N`, Online: `N`, Gender: `secret`}
	for _, u := range []*ngingdata.User{admin, viewer} {
		if err = db.Create(u).Error; err != nil {
			t.Fatalf("创建用户失败: %v", err)
		}
	}
	if err = rbacrepo.New().AssignAdminByUserID(admin.Id); err != nil {
		t.Fatalf("绑定 admin 失败: %v", err)
	}
	role := rbacdata.Role{Name: "viewer", Title: "只读"}
	if err = db.Create(&role).Error; err != nil {
		t.Fatalf("创建 viewer 角色失败: %v", err)
	}
	if err = db.Create(&rbacdata.RolePermission{
		RoleID: role.ID, Resource: `dashboard`, Action: rbacdata.ActionRead,
	}).Error; err != nil {
		t.Fatalf("创建 viewer 权限失败: %v", err)
	}
	if err = db.Create(&rbacdata.UserRole{UserID: viewer.Id, RoleID: role.ID}).Error; err != nil {
		t.Fatalf("绑定 viewer 失败: %v", err)
	}
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	// 初始化之后再建的无角色账号才用于验证 fail-closed；初始化时存量账号
	// 会被补绑 admin（升级兼容），不能在同一轮里拿来测「无角色拒绝」。
	if err = db.Create(&ngingdata.User{Username: "ghost", Disabled: `N`, Online: `N`, Gender: `secret`}).Error; err != nil {
		t.Fatalf("创建无角色用户失败: %v", err)
	}

	r := gin.New()
	handler := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r.Handle(method, `/api/dashboard/summary`, func(c *gin.Context) {
			c.Set(middleware.CtxUserID, c.GetHeader(`X-Test-User`))
		}, middleware.Authz(svc), handler)
	}
	cases := []struct {
		name, user, method string
		want               int
	}{
		{"管理员可读", "admin", http.MethodGet, http.StatusNoContent},
		{"管理员可写", "admin", http.MethodPost, http.StatusNoContent},
		{"只读角色可读", "viewer", http.MethodGet, http.StatusNoContent},
		{"只读角色不可写", "viewer", http.MethodPost, http.StatusForbidden},
		{"无角色拒绝", "ghost", http.MethodGet, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, `/api/dashboard/summary`, nil)
			req.Header.Set(`X-Test-User`, tc.user)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("状态码 = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
