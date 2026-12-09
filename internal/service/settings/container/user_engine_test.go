// user_engine_test.go 用户级引擎纳管：端点推导、持久化与受限豁免。
package container

import (
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// TestBuildUserEngineEndpoint 端点推导与用户校验（root 恒存在）。
func TestBuildUserEngineEndpoint(t *testing.T) {
	engine, err := BuildUserEngine(settingsdata.KindPodman, `root`)
	if err != nil {
		t.Fatalf("root + podman 推导失败: %v", err)
	}
	if strings.Compare(engine.Endpoint, `unix:///run/user/0/podman/podman.sock`) != 0 || strings.Compare(engine.Owner, `root`) != 0 {
		t.Fatalf("端点推导错误: %+v", engine)
	}
	engine, err = BuildUserEngine(settingsdata.KindKiri, `root`)
	if err != nil {
		t.Fatalf("root + kiri 推导失败: %v", err)
	}
	if strings.Compare(engine.Endpoint, `unix:///root/.kiri/run/docker.sock`) != 0 {
		t.Fatalf("kiri 端点推导错误: %+v", engine)
	}
	for _, tc := range []struct {
		name    string
		kind    string
		user    string
		wantErr string
	}{
		{name: `类型不支持`, kind: `docker`, user: `root`, wantErr: `仅支持 kiri / podman`},
		{name: `用户为空`, kind: `podman`, user: ``, wantErr: `请选择系统用户`},
		{name: `用户不存在`, kind: `podman`, user: `no-such-user-xyz`, wantErr: `不存在`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := BuildUserEngine(tc.kind, tc.user)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("应拒绝并提示 %q，实际 %v", tc.wantErr, err)
			}
		})
	}
}

// TestSaveAndRemoveUserEngine KV 持久化、去重覆盖与移除。
func TestSaveAndRemoveUserEngine(t *testing.T) {
	newSettingsTestEnv(t)
	ResetUserEnginesForTest()

	kiri := settingsdata.UserEngine{
		Kind: settingsdata.KindKiri, Owner: `alice`,
		Endpoint: `unix:///home/alice/.kiri/run/docker.sock`,
	}
	if err := SaveUserEngine(kiri); err != nil {
		t.Fatalf("保存纳管失败: %v", err)
	}
	// 同端点覆盖（不重复追加）
	if err := SaveUserEngine(kiri); err != nil {
		t.Fatalf("重复保存失败: %v", err)
	}
	if got := UserEnginesGet(); len(got.Engines) != 1 {
		t.Fatalf("同端点应去重覆盖，实际 %+v", got.Engines)
	}
	if !IsManagedUserEngine(kiri.Endpoint) {
		t.Fatal("纳管端点应命中 IsManagedUserEngine")
	}
	// 豁免：用户态 Kiri 不再受限
	if reason := EndpointRestriction(settingsdata.KindKiri, kiri.Endpoint); strings.Compare(reason, ``) != 0 {
		t.Fatalf("纳管后应豁免受限规则，实际 %q", reason)
	}
	if err := UserEngineRemove(strings.ToUpper(kiri.Endpoint)); err != nil {
		t.Fatalf("移除失败（端点比较应忽略大小写）: %v", err)
	}
	if IsManagedUserEngine(kiri.Endpoint) {
		t.Fatal("移除后不应再命中纳管")
	}
	if reason := EndpointRestriction(settingsdata.KindKiri, kiri.Endpoint); strings.Compare(reason, ``) == 0 {
		t.Fatal("移除后应恢复用户态 Kiri 的受限规则")
	}
	if err := UserEngineRemove(kiri.Endpoint); err == nil {
		t.Fatal("重复移除应报未纳管")
	}
}

// TestDetectEnginesIncludesManaged 纳管条目并入候选并覆盖扫描出的受限同名端点。
func TestDetectEnginesIncludesManaged(t *testing.T) {
	newSettingsTestEnv(t)
	ResetUserEnginesForTest()
	defer SetUserEngineRootsForTest(t.TempDir(), t.TempDir())()

	managed := settingsdata.UserEngine{
		Kind: settingsdata.KindKiri, Owner: `alice`,
		Endpoint: `unix:///home/alice/.kiri/run/docker.sock`,
	}
	if err := SaveUserEngine(managed); err != nil {
		t.Fatalf("保存纳管失败: %v", err)
	}
	defer fakeExists(managed.Endpoint)()

	found := false
	for _, c := range DetectEngines() {
		if strings.Compare(c.Endpoint, managed.Endpoint) == 0 {
			found = true
			if strings.Compare(c.Kind, settingsdata.KindKiri) != 0 || strings.Compare(c.Owner, `alice`) != 0 {
				t.Fatalf("纳管候选字段错误: %+v", c)
			}
			if !c.Exists || !c.Accessible || strings.Compare(c.RestrictedReason, ``) != 0 {
				t.Fatalf("纳管候选应为可用且不受限: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("DetectEngines 应包含纳管的用户级引擎")
	}
	available := false
	for _, c := range AvailableEngines(``) {
		if strings.Compare(c.Endpoint, managed.Endpoint) == 0 {
			available = true
		}
	}
	if !available {
		t.Fatal("AvailableEngines 应包含纳管的用户级引擎（豁免受限）")
	}
}

// TestCheckUserSocketOwner socket 属主校验：归属不符拒绝、归属一致（当前用户）通过。
func TestCheckUserSocketOwner(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, `podman.sock`)
	listener, err := net.Listen(`unix`, sockPath)
	if err != nil {
		t.Skipf("无法创建 unix socket（环境限制）: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	endpoint := `unix://` + sockPath

	current, err := user.Current()
	if err != nil {
		t.Skipf("取当前用户失败: %v", err)
	}

	// 归属一致：当前用户即 socket 属主
	engine := settingsdata.UserEngine{Kind: settingsdata.KindPodman, Owner: current.Username, Endpoint: endpoint}
	if err := checkUserSocketOwner(engine); err != nil {
		t.Fatalf("归属一致应通过: %v", err)
	}

	// 归属不符：挑一个 uid 不同于当前用户且真实存在的用户（通常 nobody）
	mismatch := ``
	for _, name := range ListLoginUsers() {
		u, err := user.Lookup(name)
		if err == nil && strings.Compare(u.Uid, current.Uid) != 0 && strings.Compare(u.Uid, ``) != 0 {
			mismatch = name
			break
		}
	}
	if strings.Compare(mismatch, ``) == 0 {
		t.Skip("宿主机没有 uid 不同的可登录用户，跳过不符用例")
	}
	bad := settingsdata.UserEngine{Kind: settingsdata.KindPodman, Owner: mismatch, Endpoint: endpoint}
	if err := checkUserSocketOwner(bad); err == nil || !strings.Contains(err.Error(), `不一致`) {
		t.Fatalf("归属不符应拒绝并提示不一致，实际 %v", err)
	}

	// 非 socket 文件也应拒绝
	plain := filepath.Join(dir, `plain.txt`)
	if err := os.WriteFile(plain, []byte(`x`), 0o600); err != nil {
		t.Fatal(err)
	}
	notSock := settingsdata.UserEngine{Kind: settingsdata.KindPodman, Owner: current.Username, Endpoint: `unix://` + plain}
	if err := checkUserSocketOwner(notSock); err == nil || !strings.Contains(err.Error(), `不是 socket`) {
		t.Fatalf("普通文件应拒绝，实际 %v", err)
	}

	// socket 不存在时跳过校验（交给连通性探测）
	missing := settingsdata.UserEngine{Kind: settingsdata.KindPodman, Owner: `alice`, Endpoint: `unix://` + filepath.Join(dir, `missing.sock`)}
	if err := checkUserSocketOwner(missing); err != nil {
		t.Fatalf("socket 缺失应跳过校验，实际 %v", err)
	}
}
