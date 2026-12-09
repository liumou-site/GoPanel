// route_api_test.go 系统路由管理域 API 集成测试。
//
// 断言三件事：未登录一律 401；只读端点结构正确；写端点在非法入参时
// 稳定回 400（而不是把内核报错当 500），保证「参数错」与「环境错」可区分。
package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestRouteAPIAuthRequired(t *testing.T) {
	e, _ := newMigratedServer(t)
	for _, path := range []string{
		"/api/route/status", "/api/route/list", "/api/route/policies", "/api/route/devices",
	} {
		rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: path, cookie: "", body: nil})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s 未登录应 401，实际 %d", path, rec.Code)
		}
	}
}

func TestRouteStatusAndList(t *testing.T) {
	e, cookie := newMigratedServer(t)
	rec := proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/route/status", cookie: cookie, body: nil})
	if !apiOK(rec) || rec.Code == http.StatusInternalServerError {
		t.Fatalf("status 异常: %d %s", rec.Code, rec.Body.String())
	}
	var st struct {
		Data struct {
			Supported  bool   `json:"supported"`
			Available  bool   `json:"available"`
			Message    string `json:"message"`
			Permission *struct {
				CanRead  bool   `json:"can_read"`
				CanWrite bool   `json:"can_write"`
				Reason   string `json:"reason"`
				Hint     string `json:"hint"`
			} `json:"permission"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("status 响应解析失败: %v", err)
	}
	// 权限结论必须存在（无论充足与否）：缺 ip 命令时也要说明环境缺失，
	// 否则前端只能渲染一片空白。
	if st.Data.Permission == nil {
		t.Fatalf("status 必须带权限结论: %s", rec.Body.String())
	}
	if strings.Compare(st.Data.Permission.Hint, ``) == 0 || strings.Compare(st.Data.Permission.Reason, ``) == 0 {
		t.Errorf("权限结论应给出原因与补齐方式: %s", rec.Body.String())
	}
	if strings.Compare(st.Data.Message, ``) == 0 {
		t.Errorf("status 应给出状态说明: %s", rec.Body.String())
	}
	// 不支持时（无 iproute2）必须显式告知，而不是静默返回空状态
	if !st.Data.Supported && st.Data.Available {
		t.Errorf("supported 与 available 不应互相矛盾: %s", rec.Body.String())
	}

	// 路由表：数据形态固定为 {list, total}，环境无 ip 命令时为空列表而非报错
	rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: "/api/route/list", cookie: cookie, body: nil})
	if !apiOK(rec) || rec.Code == http.StatusInternalServerError {
		t.Fatalf("list 异常: %d %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Data struct {
			List  []json.RawMessage `json:"list"`
			Total int               `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("list 响应解析失败: %v", err)
	}
	if list.Data.Total != len(list.Data.List) {
		t.Errorf("total(%d) 应与 list 长度(%d) 一致", list.Data.Total, len(list.Data.List))
	}

	// 策略路由与网卡：只断言信封可用（非 Linux / 无权限环境下为空列表）
	for _, path := range []string{"/api/route/policies", "/api/route/devices"} {
		rec = proxyDo(&proxyDoParams{t: t, e: e, method: http.MethodGet, path: path, cookie: cookie, body: nil})
		if !apiOK(rec) || rec.Code == http.StatusInternalServerError {
			t.Errorf("%s 异常: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestRouteCreateValidation(t *testing.T) {
	e, cookie := newMigratedServer(t)
	cases := []struct {
		name string
		body map[string]any
		want int
	}{
		{
			name: "目标网段非法",
			body: map[string]any{"destination": "10.0.0.0/33", "gateway": "192.168.1.1"},
			want: http.StatusBadRequest,
		},
		{
			name: "网关与网卡都缺",
			body: map[string]any{"destination": "10.0.0.0/8"},
			want: http.StatusBadRequest,
		},
		{
			name: "local 表禁写",
			body: map[string]any{"destination": "10.0.0.0/8", "gateway": "192.168.1.1", "table": "local"},
			want: http.StatusBadRequest,
		},
		{
			name: "地址族不匹配",
			body: map[string]any{"family": "ipv6", "destination": "2001:db8::/32", "gateway": "192.168.1.1"},
			want: http.StatusBadRequest,
		},
	}
	for _, tc := range cases {
		body, _ := json.Marshal(tc.body)
		rec := proxyDo(&proxyDoParams{
			t: t, e: e, method: http.MethodPost, path: "/api/route/rules", cookie: cookie, body: body,
		})
		if rec.Code != tc.want {
			t.Errorf("%s：应 %d，实际 %d（%s）", tc.name, tc.want, rec.Code, rec.Body.String())
		}
	}
}

func TestRoutePolicyValidation(t *testing.T) {
	e, cookie := newMigratedServer(t)
	body, _ := json.Marshal(map[string]any{"priority": 40000, "from": "192.168.2.0/24"})
	rec := proxyDo(&proxyDoParams{
		t: t, e: e, method: http.MethodPost, path: "/api/route/policies", cookie: cookie, body: body,
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("优先级越界应 400，实际 %d（%s）", rec.Code, rec.Body.String())
	}

	// 删除策略路由必须带优先级（否则无法定位）
	body, _ = json.Marshal(map[string]any{"from": "192.168.2.0/24"})
	rec = proxyDo(&proxyDoParams{
		t: t, e: e, method: http.MethodDelete, path: "/api/route/policies", cookie: cookie, body: body,
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("删除缺优先级应 400，实际 %d（%s）", rec.Code, rec.Body.String())
	}
}
