package setup

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	setupsvc "cnb.cool/liumou178/GoPanel/internal/service/setup"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "setup-handler.db")})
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
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(setupsvc.New(user.New())).Register(r.Group(`/api`))
	return r
}

func postAdmin(r *gin.Engine, username, password string) int {
	body := `{"admin_user":"` + username + `","admin_pass":"` + password + `"}`
	req := httptest.NewRequest(http.MethodPost, `/api/setup/admin`, bytes.NewBufferString(body))
	req.Header.Set(`Content-Type`, `application/json`)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

// TestAdminRejectsAfterInstalled 安全回归（SEC-01）：安装完成后，
// 换一个新用户名再次调用安装接口必须返回 409，且不得创建新账号。
func TestAdminRejectsAfterInstalled(t *testing.T) {
	r := newTestRouter(t)

	if code := postAdmin(r, `admin`, `admin123`); code != http.StatusOK {
		t.Fatalf("首次安装应成功，实际状态码 %d", code)
	}
	if code := postAdmin(r, `evil`, `admin123`); code != http.StatusConflict {
		t.Fatalf("已安装后用新用户名再安装应返回 409，实际状态码 %d", code)
	}
	if _, err := user.New().GetByUsername(`evil`); err == nil {
		t.Fatal("被拒绝的安装请求不应创建账号")
	}
	if code := postAdmin(r, `admin`, `admin123`); code != http.StatusConflict {
		t.Fatalf("已安装后原用户名再安装应返回 409，实际状态码 %d", code)
	}
}
