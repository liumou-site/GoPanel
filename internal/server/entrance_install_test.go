package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestEntranceGuardPendingInstall 未完成初始化（尚未创建管理员）时，
// 安装向导接口不要求携带安全入口（EntranceGuard 的安装豁免语义）。
//
// 回归背景：生产装配未注入 SetSafeEntryInstallChecker 时 Installed() 恒为
// true，首次部署阶段 setup/admin、验证码、SM2 密钥等接口全部被 401 拦截，
// 管理员被锁在系统外无法完成初始化。
func TestEntranceGuardPendingInstall(t *testing.T) {
	e, entrance := newEntranceServer(t)
	// 模拟未安装：注入判定函数返回 false；测试结束恢复为已安装，
	// 避免污染同包其他用例（TestEntranceGuard 依赖未注入时的默认已安装语义）
	safeentry.SetSafeEntryInstallChecker(func() bool { return false })
	t.Cleanup(func() { safeentry.SetSafeEntryInstallChecker(func() bool { return true }) })

	// helper 建服时预置了创始人 admin；本用例要模拟「尚未创建任何管理员」的
	// 首次部署，先清空用户，使其与未安装判定一致（已安装后安装接口按 SEC-01
	// 一律 409，不再允许二次建号）。
	dbx, err := store.GetDB()
	if err != nil {
		t.Fatalf("获取数据库失败: %v", err)
	}
	if err := dbx.Where(`1 = 1`).Delete(&ngingdata.User{}).Error; err != nil {
		t.Fatalf("清空预置用户失败: %v", err)
	}

	// 1. 未安装时无入口头访问安装向导 → 放行到业务校验（请求体非法 → 400 参数错误，
	//   而非中间件的 401 安全入口路径无效）
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup/admin", bytes.NewReader([]byte(`{}`)))
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未安装时 setup/admin 应放行（400 参数错误），实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 2. 安装成功后响应携带安全入口登录路径与入口 token，
	//    供前端自动跳转到 #/<入口>/login 并携带 EntranceCode 头
	body, _ := json.Marshal(map[string]string{`admin_user`: `admin2`, `admin_pass`: `admin1234a`})
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/setup/admin", bytes.NewReader(body))
	req2.Header.Set(`Content-Type`, `application/json`)
	e.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("创建管理员应成功，实际 %d: %s", rec2.Code, rec2.Body.String())
	}
	var ar struct {
		Code int `json:"code"`
		Data struct {
			Message       string `json:"message"`
			LoginPath     string `json:"loginPath"`
			EntranceToken string `json:"entranceToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &ar); err != nil || ar.Code != 200 {
		t.Fatalf("setup/admin 响应异常: %s (err=%v)", rec2.Body.String(), err)
	}
	if strings.Compare(ar.Data.LoginPath, `/`+entrance+`/login`) != 0 {
		t.Fatalf("登录路径应为 /%s/login，实际 %q", entrance, ar.Data.LoginPath)
	}
	if strings.Compare(ar.Data.EntranceToken, entrance) != 0 {
		t.Fatalf("入口 token 应为 %q，实际 %q", entrance, ar.Data.EntranceToken)
	}
}
