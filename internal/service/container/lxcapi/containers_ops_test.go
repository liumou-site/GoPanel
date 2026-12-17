package lxcapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func doRename(t *testing.T, name, newName string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, `/containers/`+name+`/rename?name=`+url.QueryEscape(newName), nil)
	rr := httptest.NewRecorder()
	handleRename(rr, req, name)
	return rr
}

func doRenameJSON(t *testing.T, name, newName string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, `/containers/`+name+`/rename`,
		strings.NewReader(`{"name":"`+newName+`"}`))
	req.Header.Set(`Content-Type`, `application/json`)
	rr := httptest.NewRecorder()
	handleRename(rr, req, name)
	return rr
}

// TestHandleRenameQueryParam 回归 Docker Engine API 的 query name 传参：
// Moby 客户端 ContainerRename 不会发送 JSON body，旧实现会误判为空名。
func TestHandleRenameQueryParam(t *testing.T) {
	setupFakeLXC(t)
	if rr := doRename(t, `alpha`, `gamma`); rr.Code != http.StatusNoContent {
		t.Fatalf(`query 改名应返回 204，实际 %d: %s`, rr.Code, rr.Body.String())
	}
}

// TestHandleRenameJSONFallback 保留旧 JSON 调用方式的兼容性。
func TestHandleRenameJSONFallback(t *testing.T) {
	setupFakeLXC(t)
	if rr := doRenameJSON(t, `alpha`, `gamma`); rr.Code != http.StatusNoContent {
		t.Fatalf(`JSON 改名应返回 204，实际 %d: %s`, rr.Code, rr.Body.String())
	}
}

func TestHandleRenameValidatesName(t *testing.T) {
	setupFakeLXC(t)
	// 名称合法性缺失属纵深防御缺口：非法名必须 400 拦下，不触达 lxc-copy。
	for _, bad := range []string{`-bad`, `.hidden`, `bad name`, `a/b`, `x/../y`, strings.Repeat(`a`, 129)} {
		if rr := doRename(t, `alpha`, bad); rr.Code != http.StatusBadRequest {
			t.Fatalf(`非法名 %q 应返回 400，实际 %d`, bad, rr.Code)
		}
	}
	if rr := doRename(t, `alpha`, `   `); rr.Code != http.StatusBadRequest {
		t.Fatalf(`空名应返回 400，实际 %d`, rr.Code)
	}
}

func TestHandleRenameDuplicateRejected(t *testing.T) {
	setupFakeLXC(t)
	if rr := doRename(t, `alpha`, `beta`); rr.Code != http.StatusConflict {
		t.Fatalf(`重名应返回 409，实际 %d`, rr.Code)
	}
}

func TestHandleRenameOK(t *testing.T) {
	setupFakeLXC(t)
	if rr := doRename(t, `alpha`, `gamma`); rr.Code != http.StatusNoContent {
		t.Fatalf(`合法改名应返回 204，实际 %d: %s`, rr.Code, rr.Body.String())
	}
}

// TestHandleRenameMovesDirInline 重命名必须原地移动目录并重写配置引用，
// 不能再调用 lxc-copy -R 复制 rootfs；运行中的容器停止后按新名称恢复。
func TestHandleRenameMovesDirInline(t *testing.T) {
	root := setupFakeLXC(t)
	lxcDir := filepath.Join(root, `lxc`)
	if err := os.MkdirAll(filepath.Join(lxcDir, `alpha`, `apparmor`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lxcDir, `alpha`, `apparmor`, `lxc-alpha_profile`), []byte(`profile`), 0o600); err != nil {
		t.Fatal(err)
	}
	if rr := doRename(t, `alpha`, `gamma`); rr.Code != http.StatusNoContent {
		t.Fatalf(`改名应返回 204，实际 %d: %s`, rr.Code, rr.Body.String())
	}
	if _, err := os.Stat(filepath.Join(lxcDir, `alpha`)); !os.IsNotExist(err) {
		t.Fatalf(`旧容器目录应已移除，err=%v`, err)
	}
	cfg, err := os.ReadFile(filepath.Join(lxcDir, `gamma`, `config`))
	if err != nil {
		t.Fatalf(`新容器配置应存在: %v`, err)
	}
	text := string(cfg)
	if !strings.Contains(text, `lxc.uts.name = gamma`) {
		t.Fatalf(`utm.name 未更新: %s`, text)
	}
	if !strings.Contains(text, `lxc.rootfs.path = dir:`+filepath.Join(lxcDir, `gamma`, `rootfs`)) {
		t.Fatalf(`rootfs 路径未迁移: %s`, text)
	}
	if strings.Contains(text, filepath.Join(lxcDir, `alpha`)) {
		t.Fatalf(`配置仍残留旧目录引用: %s`, text)
	}
	if _, err := os.Stat(filepath.Join(lxcDir, `gamma`, `apparmor`)); !os.IsNotExist(err) {
		t.Fatalf(`旧 AppArmor profile 目录应被清理，err=%v`, err)
	}
	logged, _ := os.ReadFile(filepath.Join(root, `calls.log`))
	calls := string(logged)
	if strings.Contains(calls, `copy`) {
		t.Fatalf(`不应再调用 lxc-copy: %s`, calls)
	}
	if !strings.Contains(calls, `stop -P `+lxcDir+` -n alpha`) || !strings.Contains(calls, `start -P `+lxcDir+` -n gamma -d`) {
		t.Fatalf(`运行中容器应停止后以新名恢复启动: %s`, calls)
	}
}

// TestHandleRenameStoppedContainerNoLifecycle 已停止容器改名不应触发启停。
func TestHandleRenameStoppedContainerNoLifecycle(t *testing.T) {
	root := setupFakeLXC(t)
	if rr := doRename(t, `beta`, `delta`); rr.Code != http.StatusNoContent {
		t.Fatalf(`改名应返回 204，实际 %d: %s`, rr.Code, rr.Body.String())
	}
	logged, _ := os.ReadFile(filepath.Join(root, `calls.log`))
	calls := string(logged)
	if strings.Contains(calls, `lxc-stop`) || strings.Contains(calls, `lxc-start`) {
		t.Fatalf(`已停止容器不应启停: %s`, calls)
	}
}

func TestRewriteRenameConfigPreservesUnrelatedPaths(t *testing.T) {
	oldDir := `/var/lib/lxc/old`
	newDir := `/var/lib/lxc/new`
	in := `# lxc.rootfs.path = loop:/var/lib/lxc/old/rootdev 注释保留
lxc.rootfs.path = loop:/var/lib/lxc/old/rootdev
lxc.mount.entry = /var/lib/lxc/old/data root/data none bind,create=dir 0 0
lxc.mount.entry = /var/lib/lxc/old2/other root/other none bind,create=dir 0 0
`
	out := string(rewriteRenameConfig([]byte(in), oldDir, newDir, `new`))
	for _, want := range []string{
		`# lxc.rootfs.path = loop:/var/lib/lxc/old/rootdev 注释保留`,
		`lxc.rootfs.path = loop:/var/lib/lxc/new/rootdev`,
		`lxc.mount.entry = /var/lib/lxc/new/data root/data none bind,create=dir 0 0`,
		`lxc.mount.entry = /var/lib/lxc/old2/other root/other none bind,create=dir 0 0`,
		`lxc.uts.name = new`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf(`缺少 %q，实际：\n%s`, want, out)
		}
	}
}
