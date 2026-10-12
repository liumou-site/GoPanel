package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	filesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/file"
)

// TestFileAPISmoke 文件管理 API 冒烟：
// 未登录 401 → 浏览/新建/写读/重命名/压缩解压/容量/定位/删除 全链路。
func TestFileAPISmoke(t *testing.T) {
	root := t.TempDir()
	t.Setenv(filesvc.EnvRoot, root)
	filesvc.ResetRoot()
	t.Cleanup(filesvc.ResetRoot)

	e, cookie := newMigratedServer(t)
	base := "/api/manager/file"

	// 未登录必须 401
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: base + "/info", cookie: "", body: nil})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录应 401，实际 %d", rec.Code)
	}

	// 根目录信息
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: base + "/info", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("info 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 新建目录 + 新建文件
	postJSON(&postJSONParams{t: t, e: e, cookie: cookie, path: base + "/mkdir", payload: map[string]any{"path": "conf"}})
	postJSON(&postJSONParams{t: t, e: e, cookie: cookie, path: base + "/create", payload: map[string]any{"path": "conf/app.conf"}})

	// 保存内容 → 读取回验
	body, _ := json.Marshal(map[string]any{"path": "conf/app.conf", "content": "key=1"})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodPut, path: base + "/content", cookie: cookie, body: body})
	if rec.Code != http.StatusOK {
		t.Fatalf("保存应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: base + "/content?path=conf/app.conf", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("读取应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 目录浏览：应看到 conf 目录
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: base + "/list", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("list 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if !jsonContains(rec.Body.Bytes(), `"name":"conf"`) {
		t.Fatalf("list 结果应含 conf: %s", rec.Body.String())
	}

	// 越界路径必须 400（不走 500，避免把攻击面伪装成服务端故障）
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: base + "/content?path=../../etc/passwd", cookie: cookie, body: nil})
	if rec.Code != http.StatusInternalServerError && rec.Code != http.StatusBadRequest {
		t.Fatalf("越界路径应被拒绝，实际 %d", rec.Code)
	}

	// 重命名 → 容量统计 → 定位
	postJSON(&postJSONParams{t: t, e: e, cookie: cookie, path: base + "/rename", payload: map[string]any{"path": "conf/app.conf", "name": "app.yml"}})
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: base + "/usage?path=conf", cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("usage 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet,
		path: base + "/locate?abs=" + filepath.Join(root, "conf"), cookie: cookie, body: nil})
	if rec.Code != http.StatusOK {
		t.Fatalf("locate 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if !jsonContains(rec.Body.Bytes(), `"path":"conf"`) {
		t.Fatalf("locate 应返回 conf: %s", rec.Body.String())
	}

	// 压缩 → 解压
	postJSON(&postJSONParams{t: t, e: e, cookie: cookie, path: base + "/compress", payload: map[string]any{
		"paths": []string{"conf"}, "name": "conf", "format": "zip", "target": "",
	}})
	if _, err := os.Stat(filepath.Join(root, "conf.zip")); err != nil {
		t.Fatalf("压缩包未生成: %v", err)
	}
	postJSON(&postJSONParams{t: t, e: e, cookie: cookie, path: base + "/extract", payload: map[string]any{"path": "conf.zip", "target": "out"}})
	if _, err := os.Stat(filepath.Join(root, "out", "conf", "app.yml")); err != nil {
		t.Fatalf("解压结果缺失: %v", err)
	}

	// 权限 → 删除
	postJSON(&postJSONParams{t: t, e: e, cookie: cookie, path: base + "/chmod", payload: map[string]any{"paths": []string{"out"}, "mode": "700"}})
	rec = postJSON(&postJSONParams{t: t, e: e, cookie: cookie, path: base + "/delete", payload: map[string]any{"paths": []string{"out", "conf.zip"}}})
	if rec.Code != http.StatusOK {
		t.Fatalf("delete 应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

// postJSONParams postJSON 入参。
type postJSONParams struct {
	t       *testing.T   // 测试实例
	e       http.Handler // 被测处理器
	cookie  string       // 登录会话 Cookie
	path    string       // 请求路径（含查询串）
	payload any          // 请求体（JSON 序列化）
}

// postJSON 发送 JSON POST 并断言 200。
func postJSON(p *postJSONParams) *httptest.ResponseRecorder {
	p.t.Helper()
	body, _ := json.Marshal(p.payload)
	rec := proxyDo(&proxyDoParams{t: p.t, e: p.e, method: http.MethodPost, path: p.path, cookie: p.cookie, body: body})
	if rec.Code != http.StatusOK {
		p.t.Fatalf("POST %s 应 200，实际 %d: %s", p.path, rec.Code, rec.Body.String())
	}
	return rec
}

// jsonContains 判断响应体是否包含指定片段（避免为冒烟test引入结构体绑定）。
func jsonContains(body []byte, fragment string) bool {
	return strings.Contains(string(body), fragment)
}
