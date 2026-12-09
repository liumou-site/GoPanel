package rbac_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
	rbacsvc "cnb.cool/liumou178/GoPanel/internal/service/rbac"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"gorm.io/gorm"
)

func newTestDB(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "rbac.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
}

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := store.GetDB()
	if err != nil {
		t.Fatalf("读取数据库失败: %v", err)
	}
	return db
}

func createUser(t *testing.T, username string) uint {
	t.Helper()
	u := &ngingdata.User{Username: username, Disabled: `N`, Online: `N`, Gender: `secret`}
	if err := testDB(t).Create(u).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return u.Id
}

func TestAdminRoleAndAuthorization(t *testing.T) {
	newTestDB(t)
	userID := createUser(t, "admin")
	if err := rbacrepo.New().AssignAdminByUserID(userID); err != nil {
		t.Fatalf("绑定管理员失败: %v", err)
	}
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	if !svc.Ready() {
		t.Fatal("RBAC 策略应已装载")
	}
	if roles := svc.RolesForUser("admin"); len(roles) != 1 || strings.Compare(roles[0], rbacrepo.AdminRoleName) != 0 {
		t.Fatalf("角色列表异常: %v", roles)
	}
	// 内置管理员是通配策略：任意资源/动作都放行。
	for _, tc := range []struct{ resource, action string }{
		{"dashboard", `GET`}, {"manager/container", `POST`}, {"rbac", `DELETE`},
	} {
		if !svc.Authorize("admin", tc.resource, tc.action) {
			t.Errorf("admin 应放行 %s %s", tc.resource, tc.action)
		}
	}
	// 未绑定角色一律拒绝（fail-closed）。
	if svc.Authorize("nobody", "dashboard", `GET`) {
		t.Fatal("无角色用户不应放行")
	}
}

func TestViewerReadOnlyAndReload(t *testing.T) {
	newTestDB(t)
	userID := createUser(t, "viewer")
	adminID := createUser(t, "admin")
	dbx := testDB(t)
	admin, err := rbacrepo.New().EnsureAdminRole()
	if err != nil {
		t.Fatalf("初始化 admin 角色失败: %v", err)
	}
	if err = dbx.Create(&rbacdata.UserRole{UserID: adminID, RoleID: admin.ID}).Error; err != nil {
		t.Fatalf("绑定 admin 失败: %v", err)
	}
	viewer := rbacdata.Role{Name: "viewer", Title: "只读", Description: "只读角色"}
	if err = dbx.Create(&viewer).Error; err != nil {
		t.Fatalf("创建角色失败: %v", err)
	}
	if err = dbx.Create(&rbacdata.RolePermission{
		RoleID: viewer.ID, Resource: `dashboard`, Action: rbacdata.ActionRead,
	}).Error; err != nil {
		t.Fatalf("创建权限失败: %v", err)
	}
	if err = dbx.Create(&rbacdata.UserRole{UserID: userID, RoleID: viewer.ID}).Error; err != nil {
		t.Fatalf("绑定角色失败: %v", err)
	}
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	if !svc.Authorize("viewer", "dashboard", `GET`) {
		t.Fatal("viewer 应可读 dashboard")
	}
	if svc.Authorize("viewer", "dashboard", `POST`) {
		t.Fatal("viewer 不应可写 dashboard")
	}
	if svc.Authorize("viewer", "manager/container", `GET`) {
		t.Fatal("viewer 不应访问未授权资源")
	}
	// 运行期补授权后 Reload 生效。
	if err = dbx.Create(&rbacdata.RolePermission{
		RoleID: viewer.ID, Resource: `manager/container`, Action: rbacdata.ActionRead,
	}).Error; err != nil {
		t.Fatalf("补授权失败: %v", err)
	}
	if err = svc.Reload(); err != nil {
		t.Fatalf("重载策略失败: %v", err)
	}
	if !svc.Authorize("viewer", "manager/container", `GET`) {
		t.Fatal("Reload 后应可读容器域")
	}
	// admin 角色不受 viewer 影响。
	if !svc.Authorize("admin", "rbac", `GET`) {
		t.Fatal("admin 通配策略应仍然生效")
	}
}

func TestAssignUnassignedUsersToAdmin(t *testing.T) {
	newTestDB(t)
	createUser(t, "legacy")
	// 模拟升级前没有 auth_user_role 记录的账号。
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	if !svc.Authorize("legacy", "dashboard", `GET`) {
		t.Fatal("存量无角色账号应由启动迁移补为 admin")
	}
}

func TestResourceForPath(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/api/dashboard/summary", "dashboard"},
		{"/api/manager/container/list", "manager/container"},
		{"/api/manager/database/db_instances", "manager/database"},
		{"/api/system/info", "system"},
		{"/api/mcp", "mcp"},
		{"/api/node/abc", "node"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := rbacsvc.ResourceForPath(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Errorf("ResourceForPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := rbacsvc.NormalizeAction(`get`); strings.Compare(got, rbacdata.ActionRead) != 0 {
		t.Errorf("GET 应归一为 read, got %q", got)
	}
	if got := rbacsvc.NormalizeAction(`PATCH`); strings.Compare(got, rbacdata.ActionWrite) != 0 {
		t.Errorf("PATCH 应归一为 write, got %q", got)
	}
}

func TestRoleInheritance(t *testing.T) {
	newTestDB(t)
	userID := createUser(t, "delegate")
	dbx := testDB(t)

	parent := rbacdata.Role{Name: "ops", Title: "运维父角色"}
	if err := dbx.Create(&parent).Error; err != nil {
		t.Fatalf("创建父角色失败: %v", err)
	}
	if err := dbx.Create(&rbacdata.RolePermission{
		RoleID: parent.ID, Resource: `manager/container`, Action: rbacdata.ActionWrite,
	}).Error; err != nil {
		t.Fatalf("创建父角色权限失败: %v", err)
	}
	child := rbacdata.Role{Name: "ops-child", Title: "运维子角色", ParentID: parent.ID}
	if err := dbx.Create(&child).Error; err != nil {
		t.Fatalf("创建子角色失败: %v", err)
	}
	if err := dbx.Create(&rbacdata.UserRole{UserID: userID, RoleID: child.ID}).Error; err != nil {
		t.Fatalf("绑定子角色失败: %v", err)
	}

	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	if !svc.Authorize("delegate", "manager/container", http.MethodPost) {
		t.Fatal("子角色应继承父角色的写权限")
	}
	if svc.Authorize("delegate", "manager/database", http.MethodGet) {
		t.Fatal("父角色未授权的资源不应放行")
	}
}

func TestEnsureAdminRoleRepairsMissingWildcard(t *testing.T) {
	newTestDB(t)
	admin, err := rbacrepo.New().EnsureAdminRole()
	if err != nil {
		t.Fatalf("初始化 admin 失败: %v", err)
	}
	dbx := testDB(t)
	if err = dbx.Where(`role_id = ?`, admin.ID).Delete(&rbacdata.RolePermission{}).Error; err != nil {
		t.Fatalf("删除 admin 权限失败: %v", err)
	}
	if err = rbacsvc.EnsureAdminRole(); err != nil {
		t.Fatalf("自愈 admin 权限失败: %v", err)
	}
	var count int64
	if err = dbx.Model(&rbacdata.RolePermission{}).
		Where(`role_id = ? AND resource = ? AND action = ?`, admin.ID, rbacdata.ResourceAll, rbacdata.ActionAll).
		Count(&count).Error; err != nil {
		t.Fatalf("统计 admin 权限失败: %v", err)
	}
	if count != 1 {
		t.Fatalf("admin 通配权限数量 = %d, want 1", count)
	}
	// 再次初始化必须幂等，不能重复插入复合主键行。
	if _, err = rbacrepo.New().EnsureAdminRole(); err != nil {
		t.Fatalf("重复初始化 admin 失败: %v", err)
	}
	_ = dbx.Model(&rbacdata.RolePermission{}).
		Where(`role_id = ? AND resource = ? AND action = ?`, admin.ID, rbacdata.ResourceAll, rbacdata.ActionAll).
		Count(&count).Error
	if count != 1 {
		t.Fatalf("重复初始化后 admin 权限数量 = %d, want 1", count)
	}
}

func TestAssignAdminByUsername(t *testing.T) {
	newTestDB(t)
	createUser(t, "root")
	if err := rbacsvc.AssignAdminByUsername("root"); err != nil {
		t.Fatalf("按用户名绑定 admin 失败: %v", err)
	}
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	if !svc.Authorize("root", "manager/container", http.MethodPost) {
		t.Fatal("按用户名绑定的 admin 应获得通配权限")
	}
	if err := rbacsvc.AssignAdminByUsername("missing"); err == nil {
		t.Fatal("不存在的用户名应返回错误")
	}
}

func TestReloadFailureStaysFailClosed(t *testing.T) {
	newTestDB(t)
	userID := createUser(t, "operator")
	if err := rbacrepo.New().AssignAdminByUserID(userID); err != nil {
		t.Fatalf("绑定 admin 失败: %v", err)
	}
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	if !svc.Authorize("operator", "dashboard", http.MethodGet) {
		t.Fatal("重载前 admin 应可读 dashboard")
	}
	// 删除策略表模拟数据库异常：Reload 必须报错，且服务停留在 fail-closed，
	// 不能继续用清空前的旧策略放行。
	dbx := testDB(t)
	if err = dbx.Migrator().DropTable(&rbacdata.RolePermission{}); err != nil {
		t.Fatalf("删除策略表失败: %v", err)
	}
	if err = svc.Reload(); err == nil {
		t.Fatal("策略表缺失时 Reload 应失败")
	}
	if svc.Ready() {
		t.Fatal("Reload 失败后 Ready 必须为 false")
	}
	if svc.Authorize("operator", "dashboard", http.MethodGet) {
		t.Fatal("Reload 失败后必须拒绝所有授权")
	}
	// 恢复表并重建内置权限后重载应重新就绪，证明失败状态不是永久锁死。
	if err = dbx.AutoMigrate(&rbacdata.RolePermission{}); err != nil {
		t.Fatalf("恢复策略表失败: %v", err)
	}
	if _, err = rbacrepo.New().EnsureAdminRole(); err != nil {
		t.Fatalf("恢复 admin 权限失败: %v", err)
	}
	if err = svc.Reload(); err != nil {
		t.Fatalf("恢复后 Reload 失败: %v", err)
	}
	if !svc.Ready() || !svc.Authorize("operator", "dashboard", http.MethodGet) {
		t.Fatal("恢复后应重新放行 admin")
	}
}

func TestRolesForUnknownUserIsEmpty(t *testing.T) {
	newTestDB(t)
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	if roles := svc.RolesForUser("nobody"); len(roles) != 0 {
		t.Fatalf("未知用户角色 = %v, want 空集合", roles)
	}
}

func TestServiceNilAndEmptyGuards(t *testing.T) {
	newTestDB(t)
	var nilSvc *rbacsvc.Service
	if nilSvc.Ready() {
		t.Fatal("nil 服务 Ready 必须为 false")
	}
	if err := nilSvc.Reload(); err == nil {
		t.Fatal("nil 服务 Reload 必须返回错误")
	}
	if roles := nilSvc.RolesForUser("admin"); len(roles) != 0 {
		t.Fatalf("nil 服务角色 = %v, want 空集合", roles)
	}
	svc, err := rbacsvc.New()
	if err != nil {
		t.Fatalf("初始化 RBAC 失败: %v", err)
	}
	if roles := svc.RolesForUser("   "); len(roles) != 0 {
		t.Fatalf("空用户名角色 = %v, want 空集合", roles)
	}
}
