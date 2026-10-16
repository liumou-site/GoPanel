package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/user"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// TestNodeUpgradeAPI 节点 Agent 升级接口。
//
// 全部走「不可达节点」与「空目标」路径：一旦真的去节点查发布源，测试就
// 依赖外网、还受 GOPANEL_UPGRADE_* 配置与更新通道影响，必然变成偶发失败。
// 升级的下发与执行细节由 service/hostnode/upgrade_test.go 用 mock 节点覆盖。
func TestNodeUpgradeAPI(t *testing.T) {
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "node-upgrade.db"))
	db, err := store.Open(config.DB{Type: "sqlite", Database: dbPath})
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
	if err := user.New().CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}

	master := newTestServer(t)
	masterSrv := httptest.NewServer(master.Engine)
	t.Cleanup(masterSrv.Close)
	cookie := proxyLogin(t, master.Engine)

	// 建一台地址不可达的节点：升级调用必然失败，正好覆盖错误映射
	body, _ := json.Marshal(map[string]any{"name": "node-upgrade", "address": "http://127.0.0.1:1"})
	code, out := httpDo(t, httpReq{base: masterSrv.URL, cookie: cookie, method: http.MethodPost, path: "/api/hostnode", body: body})
	if code != http.StatusOK {
		t.Fatalf("建节点应 200，实际 %d: %s", code, out)
	}
	var created struct {
		Data struct {
			Uuid string `json:"uuid"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(out), &created)
	uuid := created.Data.Uuid
	if uuid == "" {
		t.Fatalf("建节点未返回 uuid: %s", out)
	}

	// 单节点查升级状态：节点不可达 → 502（网关错误，不是 500）
	if code, _ := httpDo(t, httpReq{base: masterSrv.URL, cookie: cookie, method: http.MethodGet, path: "/api/hostnode/" + uuid + "/upgrade"}); code != http.StatusBadGateway {
		t.Fatalf("不可达节点的升级查询应 502，实际 %d", code)
	}
	// 单节点下发升级：同样 502
	if code, _ := httpDo(t, httpReq{base: masterSrv.URL, cookie: cookie, method: http.MethodPost, path: "/api/hostnode/" + uuid + "/upgrade", body: []byte(`{"restart":true}`)}); code != http.StatusBadGateway {
		t.Fatalf("不可达节点的升级下发应 502，实际 %d", code)
	}
	// 节点不存在：404（与「不可达」区分开——一个是配置错，一个是网络不通）
	missing := "00000000-0000-0000-0000-000000000000"
	if code, _ := httpDo(t, httpReq{base: masterSrv.URL, cookie: cookie, method: http.MethodGet, path: "/api/hostnode/" + missing + "/upgrade"}); code != http.StatusNotFound {
		t.Fatalf("不存在的节点应 404，实际 %d", code)
	}
	// 批量升级：点名的节点不存在 → 逐条如实报失败，整体仍 200
	code, out = httpDo(t, httpReq{base: masterSrv.URL, cookie: cookie, method: http.MethodPost, path: "/api/hostnode/upgrade", body: []byte(`{"uuids":["no-such-uuid"],"restart":true}`)})
	if code != http.StatusOK || !strings.Contains(out, `"failed":1`) || !strings.Contains(out, `节点不存在`) {
		t.Fatalf("点名不存在的节点应逐条报失败: %d %s", code, out)
	}
	// 批量升级：未指定 uuid 且没有可升级节点 → 400（前提未满足，不是「成功处理 0 台」）
	if code, _ := httpDo(t, httpReq{base: masterSrv.URL, cookie: cookie, method: http.MethodPost, path: "/api/hostnode/upgrade", body: []byte(`{"uuids":[]}`)}); code != http.StatusBadRequest {
		t.Fatalf("无可升级节点应 400，实际 %d", code)
	}
	// 列表回传升级字段（未检查时为 false / 0），列表页据此展示「未检查」
	code, out = httpDo(t, httpReq{base: masterSrv.URL, cookie: cookie, method: http.MethodGet, path: "/api/hostnode?page=1&size=50"})
	if code != http.StatusOK || !strings.Contains(out, `"upgradable":false`) || !strings.Contains(out, `"upgrade_check_at":0`) {
		t.Fatalf("列表应回传升级状态字段: %d %s", code, out)
	}
}
