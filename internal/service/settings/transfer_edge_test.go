// transfer_edge_test.go 配置导入的边界：跳过项、未知键、只保存类设置。
package settings

import (
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// TestTransferPreviewSkipItems 缺项 / 值非法 / 本机缺少图片文件 → 跳过并给出原因。
func TestTransferPreviewSkipItems(t *testing.T) {
	ensureTransferDB(t)
	resetTransferBaseline(t)

	doc := transferDoc()
	doc.Settings.Access = nil // 包内没有这一项
	doc.Settings.ImageMirror = &settingsdata.TransferImageMirror{
		Mirrors: []string{`bad mirror host`}, Custom: true,
	} // 值非法
	doc.Settings.LoginBg = &settingsdata.TransferLoginBg{
		Enabled: true, Source: `upload`, File: `bg-1700000000-000001.png`,
	}
	doc.Settings.DNS = &settingsdata.TransferDNS{Enabled: true, Servers: []string{`9.9.9.9`}}
	doc.Settings.TimeSync = &settingsdata.TransferTimeSync{Servers: []string{`ntp.ntsc.ac.cn`}}

	plan, err := TransferPreview(transferRaw(t, doc))
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	byKey := map[string]settingsdata.TransferItem{}
	for _, item := range plan.Items {
		byKey[item.Key] = item
	}
	if item := byKey[settingsdata.TransferKeyAccess]; strings.Compare(item.Action, settingsdata.TransferActionSkip) != 0 ||
		!strings.Contains(item.Reason, `不含此项`) {
		t.Fatalf("缺项应跳过并说明原因: %+v", item)
	}
	if item := byKey[settingsdata.TransferKeyImageMirror]; strings.Compare(item.Action, settingsdata.TransferActionSkip) != 0 ||
		!strings.Contains(item.Reason, `不合法`) {
		t.Fatalf("非法镜像站应跳过并说明原因: %+v", item)
	}
	if item := byKey[settingsdata.TransferKeyLoginBg]; strings.Compare(item.Action, settingsdata.TransferActionSkip) != 0 ||
		!strings.Contains(item.Reason, `背景图`) {
		t.Fatalf("本机缺少背景图应跳过并说明原因: %+v", item)
	}
	// DNS / NTP 仍可导入
	if item := byKey[settingsdata.TransferKeyDNS]; strings.Compare(item.Action, settingsdata.TransferActionUpdate) != 0 {
		t.Fatalf("DNS 应仍可导入: %+v", item)
	}

	// 应用时不勾选跳过项：跳过项以「未应用 + 原因」如实返回，不影响其它项
	result, err := TransferApply(transferRaw(t, doc), nil)
	if err != nil {
		t.Fatalf("应用失败: %v", err)
	}
	failed := map[string]string{}
	for _, item := range result.Failed {
		failed[item.Key] = item.Reason
	}
	if _, ok := failed[settingsdata.TransferKeyAccess]; !ok {
		t.Fatalf("缺项应报告未应用: %+v", result)
	}
	if len(result.Applied) != 2 { // DNS + 时间同步
		t.Fatalf("应只应用 DNS 与时间同步，实际 %v（失败 %v）", result.Applied, result.Failed)
	}
}

// TestTransferApplyUnknownKey 指定未知配置项时直接报错（不静默忽略）。
func TestTransferApplyUnknownKey(t *testing.T) {
	ensureTransferDB(t)
	if _, err := TransferApply(transferRaw(t, transferDoc()), []string{`nope`}); err == nil ||
		!strings.Contains(err.Error(), `未知配置项`) {
		t.Fatalf("未知配置项应报错，实际 %v", err)
	}
}

// TestTimeSyncSaveServers 只保存服务器列表，返回的状态里带新值。
func TestTimeSyncSaveServers(t *testing.T) {
	ensureTransferDB(t)
	state, err := TimeSyncSaveServers([]string{`ntp.aliyun.com`, `ntp.tencent.com`})
	if err != nil {
		t.Fatalf("保存 NTP 列表失败: %v", err)
	}
	if len(state.Settings.Servers) != 2 {
		t.Fatalf("返回状态应带新列表: %+v", state.Settings.Servers)
	}
	if _, err := TimeSyncSaveServers(nil); err == nil {
		t.Fatal("空列表应被拒绝（不能把 NTP 配置清空）")
	}
}

// TestLoginBgFileExists 文件名判定：空 / 带路径分隔符一律视为不存在。
func TestLoginBgFileExists(t *testing.T) {
	cases := map[string]bool{
		``:                    false,
		`../etc/passwd`:       false,
		`sub/bg.png`:          false,
		`bg-1700000000-1.png`: false, // 该文件未上传过
	}
	for name, want := range cases {
		if got := LoginBgFileExists(name); got != want {
			t.Errorf("LoginBgFileExists(%q) = %v, want %v", name, got, want)
		}
	}
}
