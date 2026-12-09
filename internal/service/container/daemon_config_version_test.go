// daemon_config_version_test.go 配置项版本边界校验的单测。
//
// 覆盖两种真实故障：低版本写高版本字段（Docker 起不来）、高版本写已移除
// 字段（Docker 起不来），以及「已废弃但不拦」这类不该被误伤的现场。
package container

import (
	"os"
	"strings"
	"testing"
)

// writeTestFile 写入测试文件（0600，与生产 daemon.json 权限一致）
func writeTestFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}

// TestValidateOptionVersionsRejectsTooNew 26 上写 28.1 才支持的字段应被拦下。
func TestValidateOptionVersionsRejectsTooNew(t *testing.T) {
	merged := map[string]any{`firewall-backend`: `nftables`}
	v := DockerVersion{Major: 26, Minor: 1}
	if err := validateOptionVersions(merged, v, true); err == nil {
		t.Fatal("26.1 上写 firewall-backend 应被拦下")
	}
	if err := validateOptionVersions(merged, DockerVersion{Major: 28, Minor: 1}, true); err != nil {
		t.Fatalf("28.1 上写 firewall-backend 应放行: %v", err)
	}
}

// TestValidateOptionVersionsAllowsDeprecated 已废弃字段不拦（Docker 仍接受，只是告警）。
func TestValidateOptionVersionsAllowsDeprecated(t *testing.T) {
	merged := map[string]any{`experimental`: true}
	// 27 起 experimental 已废弃：可以写，只是提醒
	if err := validateOptionVersions(merged, DockerVersion{Major: 27, Minor: 0}, true); err != nil {
		t.Fatalf("已废弃字段不应阻断写入: %v", err)
	}
	issues := collectVersionIssues(merged, DockerVersion{Major: 27, Minor: 0}, true)
	if len(issues) != 1 || issues[0].Blocking {
		t.Fatalf("expected 1 non-blocking advisory, got %+v", issues)
	}
}

// TestValidateOptionVersionsUnknownVersion 版本未知时一律放行（不臆断）。
func TestValidateOptionVersionsUnknownVersion(t *testing.T) {
	merged := map[string]any{`firewall-backend`: `nftables`}
	if err := validateOptionVersions(merged, DockerVersion{}, false); err != nil {
		t.Fatalf("版本未知时不应阻断: %v", err)
	}
	if issues := collectVersionIssues(merged, DockerVersion{}, false); len(issues) != 0 {
		t.Fatalf("版本未知时不应产生版本结论: %+v", issues)
	}
}

// TestValidateOptionVersionsIgnoresUnknownKeys 不在矩阵内的字段不做版本判断。
func TestValidateOptionVersionsIgnoresUnknownKeys(t *testing.T) {
	merged := map[string]any{`storage-driver`: `overlay2`, `log-opts`: map[string]any{`max-size`: `10m`}}
	if err := validateOptionVersions(merged, DockerVersion{Major: 26, Minor: 1}, true); err != nil {
		t.Fatalf("无版本边界的字段不应被拦: %v", err)
	}
}

// TestCollectVersionIssuesOrdering 阻断级问题排在提醒级之前。
func TestCollectVersionIssuesOrdering(t *testing.T) {
	merged := map[string]any{
		`experimental`:     true,       // 27 起废弃 → 提醒
		`firewall-backend`: `nftables`, // 28.1 起支持 → 26 上阻断
	}
	issues := collectVersionIssues(merged, DockerVersion{Major: 26, Minor: 5}, true)
	if len(issues) != 1 {
		t.Fatalf("26.5 上应只有 firewall-backend 一项被标记，实际 %+v", issues)
	}
	if !issues[0].Blocking {
		t.Fatal("26.5 上 firewall-backend 应为阻断级")
	}
}

// TestApplicabilityOf 逐字段的版本适用性结论。
func TestApplicabilityOf(t *testing.T) {
	// ip6tables 一直存在（26 上需 experimental），27 起退出试验并默认开启：
	// 没有版本门槛，任何版本都可用，只是把版本差异写进说明
	if got := applicabilityOf(`ip6tables`, DockerVersion{Major: 26, Minor: 1}, true); !got.Applicable || strings.Compare(got.Note, ``) == 0 {
		t.Fatalf("26 上 ip6tables 应可用且带版本说明: %+v", got)
	}
	if got := applicabilityOf(`ip6tables`, DockerVersion{Major: 27, Minor: 0}, true); !got.Applicable || got.Deprecated {
		t.Fatalf("27 上 ip6tables 应可用且不标废弃: %+v", got)
	}
	// experimental 在 27 起废弃但可用
	got := applicabilityOf(`experimental`, DockerVersion{Major: 27, Minor: 0}, true)
	if !got.Applicable || !got.Deprecated {
		t.Fatalf("27 上 experimental 应可用且标记废弃: %+v", got)
	}
	// 版本未知一律可用
	if got := applicabilityOf(`firewall-backend`, DockerVersion{}, false); !got.Applicable {
		t.Fatalf("版本未知时应标记可用: %+v", got)
	}
	// 无版本边界的字段（如 storage-driver）默认可用
	if got := applicabilityOf(`storage-driver`, DockerVersion{Major: 26, Minor: 1}, true); !got.Applicable {
		t.Fatalf("无版本边界的字段应可用: %+v", got)
	}
}

// TestAnnotateItemsVersion 版本结论要落到每个配置项上（界面据此禁用 / 标注）。
func TestAnnotateItemsVersion(t *testing.T) {
	items := []ItemStatus{
		{Key: `ip6tables`, Label: `ip6tables`},
		{Key: `experimental`, Label: `试验特性`},
		{Key: `firewall-backend`, Label: `防火墙后端`},
		{Key: `storage-driver`, Label: `存储驱动`},
	}
	out := annotateItemsVersion(items, DockerVersion{Major: 26, Minor: 1}, true)
	byKey := map[string]ItemStatus{}
	for _, it := range out {
		byKey[it.Key] = it
	}
	if !byKey[`ip6tables`].Applicable {
		t.Fatalf("26.1 上 ip6tables 应保持可用: %+v", byKey[`ip6tables`])
	}
	if !byKey[`experimental`].Applicable {
		t.Fatalf("26.1 上 experimental 应仍可用: %+v", byKey[`experimental`])
	}
	if byKey[`firewall-backend`].Applicable {
		t.Fatalf("26.1 上 firewall-backend 应标为不可用: %+v", byKey[`firewall-backend`])
	}
	if !byKey[`storage-driver`].Applicable || strings.Compare(byKey[`storage-driver`].MinVersion, ``) != 0 {
		t.Fatalf("无版本边界的字段应保持可用且无最低版本: %+v", byKey[`storage-driver`])
	}
}

// TestAnnotateVersionSupportUnknownVersion 版本未知时不误报，只标注原因。
func TestAnnotateVersionSupportUnknownVersion(t *testing.T) {
	status := &DaemonStatus{Items: []ItemStatus{{Key: `firewall-backend`}}}
	annotateVersionSupport(status, ``)
	if !status.VersionSupported {
		t.Fatal("版本未知时不应判定为不达标")
	}
	if strings.Compare(status.VersionNote, ``) == 0 {
		t.Fatal("版本未知时应给出说明")
	}
	if !status.Items[0].Applicable {
		t.Fatal("版本未知时不应禁用任何配置项")
	}
}

// TestAnnotateVersionSupportTooLow 低于最低版本时给出明确结论。
func TestAnnotateVersionSupportTooLow(t *testing.T) {
	status := &DaemonStatus{Items: []ItemStatus{{Key: `storage-driver`}}}
	annotateVersionSupport(status, `17.12.1`)
	if status.VersionSupported {
		t.Fatal("17.12.1 应被判为低于最低支持版本")
	}
	if strings.Compare(status.EngineVersion, `17.12.1`) != 0 {
		t.Fatalf("引擎版本原文应保留: %q", status.EngineVersion)
	}
}

// TestVerifyDaemonRestartAt 重启前预检：语法错 → 拦；版本不相容 → 拦；已废弃 → 放行但提醒。
func TestVerifyDaemonRestartAt(t *testing.T) {
	dir := t.TempDir()

	write := func(name, content string) string {
		path := dir + `/` + name
		if err := writeTestFile(path, content); err != nil {
			t.Fatalf("写入测试文件失败: %v", err)
		}
		return path
	}

	v26 := DockerVersion{Major: 26, Minor: 1}
	v28 := DockerVersion{Major: 28, Minor: 2}

	// 语法错误：无论版本都必须拦
	bad := write(`bad.json`, `{"iptables": true,}`)
	if out := verifyDaemonRestartAt(bad, v26, true); !out.Blocked {
		t.Fatal("语法错误的 daemon.json 应拦下重启")
	}

	// 26 上写 28.1 才支持的字段：拦
	tooNew := write(`toonew.json`, `{"firewall-backend": "nftables"}`)
	if out := verifyDaemonRestartAt(tooNew, v26, true); !out.Blocked {
		t.Fatal("26 上写 firewall-backend 应拦下重启")
	}
	if out := verifyDaemonRestartAt(tooNew, v28, true); out.Blocked {
		t.Fatal("28.2 上写 firewall-backend 应放行")
	}

	// 已废弃字段（27 起的 experimental）：放行，但带提醒
	dep := write(`dep.json`, `{"experimental": true}`)
	out := verifyDaemonRestartAt(dep, DockerVersion{Major: 29, Minor: 0}, true)
	if out.Blocked {
		t.Fatal("已废弃字段不应拦下重启")
	}
	if len(out.Advisories) == 0 {
		t.Fatal("已废弃字段应产生提醒")
	}

	// 版本未知：放行并说明未做版本校验
	if out := verifyDaemonRestartAt(tooNew, DockerVersion{}, false); out.Blocked {
		t.Fatal("版本未知时不应拦下重启")
	} else if len(out.Advisories) == 0 {
		t.Fatal("版本未知时应给出说明")
	}

	// 文件不存在：走默认配置，放行
	if out := verifyDaemonRestartAt(dir+`/absent.json`, v26, true); out.Blocked {
		t.Fatal("daemon.json 不存在时应放行")
	}

	// 跨字段硬约束（开 IPv6 却没填地址池）：与引擎版本无关，重启前就拦下。
	// 手写、或由旧版面板写下的文件都可能踩中 —— 这一关不能因为版本未知而跳过。
	fatal := write(`fatal.json`, `{"ipv6": true}`)
	for _, tc := range []struct {
		name  string
		known bool
	}{
		{`版本已知`, true},
		{`版本未知`, false},
	} {
		if out := verifyDaemonRestartAt(fatal, v26, tc.known); !out.Blocked {
			t.Fatalf("%s：开 IPv6 未填地址池应拦下重启", tc.name)
		}
	}
}
