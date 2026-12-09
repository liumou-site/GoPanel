package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
	rbacsvc "cnb.cool/liumou178/GoPanel/internal/service/rbac"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func TestAuthzRejectsUnauthenticatedAndUnknownResource(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "authz-failclosed.db")})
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
	if err = db.Create(admin).Error; err != nil {
		t.Fatalf("创建管理员失败: %v", err)
	}
	if err = rbacrepo.New().AssignAdminByUserID(admin.Id); err != nil {
		t.Fatalf("绑定 admin 失败: %v", err)
	}
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	// 初始化之后创建，避免被存量补 admin 动作覆盖。
	if err = db.Create(&ngingdata.User{Username: "ghost", Disabled: `N`, Online: `N`, Gender: `secret`}).Error; err != nil {
		t.Fatalf("创建无角色用户失败: %v", err)
	}

	var gotRoles []string
	r := gin.New()
	setUser := func(c *gin.Context) {
		if v := c.GetHeader(`X-Test-User`); strings.Compare(v, ``) != 0 {
			c.Set(middleware.CtxUserID, v)
		}
	}
	r.GET(`/api/dashboard/summary`, setUser, middleware.Authz(svc), func(c *gin.Context) {
		if v, ok := c.Get(middleware.CtxUserRoles); ok {
			gotRoles, _ = v.([]string)
		}
		c.Status(http.StatusNoContent)
	})
	// 根路由没有可识别的资源域，必须拒绝而不是默认放行。
	r.GET(`/`, setUser, middleware.Authz(svc), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	cases := []struct {
		name, path, user string
		want             int
	}{
		{"未认证拒绝", `/api/dashboard/summary`, ``, http.StatusUnauthorized},
		{"无角色拒绝", `/api/dashboard/summary`, `ghost`, http.StatusForbidden},
		{"资源域无法识别拒绝", `/`, `admin`, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if strings.Compare(tc.user, ``) != 0 {
				req.Header.Set(`X-Test-User`, tc.user)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("状态码 = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}

	t.Run("放行时写入真实角色", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, `/api/dashboard/summary`, nil)
		req.Header.Set(`X-Test-User`, `admin`)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("状态码 = %d, want %d: %s", rec.Code, http.StatusNoContent, rec.Body.String())
		}
		if len(gotRoles) != 1 || strings.Compare(gotRoles[0], rbacrepo.AdminRoleName) != 0 {
			t.Fatalf("上下文角色 = %v, want [%s]", gotRoles, rbacrepo.AdminRoleName)
		}
	})
}
