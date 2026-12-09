// transfer_test.go 系统配置导入导出：差异预览、逐项应用与拒绝路径。
package settings

import (
	"os"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// TestTransferPreviewAndApply 差异预览 → 逐项应用 → 再预览应全部一致。
func TestTransferPreviewAndApply(t *testing.T) {
	ensureTransferDB(t)
	resetTransferBaseline(t)
	resolvFile := resolvConfPath()

	raw := transferRaw(t, transferDoc())
	plan, err := TransferPreview(raw)
	if err != nil {
		t.Fatalf("预览失败: %v", err)
	}
	if !plan.Applicable {
		t.Fatalf("包内值与本机不同，应可应用: %+v", plan.Items)
	}
	actions := map[string]settingsdata.TransferItem{}
	for _, item := range plan.Items {
		actions[item.Key] = item
	}
	for _, key := range []string{
		settingsdata.TransferKeyAccess, settingsdata.TransferKeyDNS,
		settingsdata.TransferKeyLoginBg, settingsdata.TransferKeyTimeSync,
		settingsdata.TransferKeyImageMirror,
	} {
		item, ok := actions[key]
		if !ok {
			t.Fatalf("预览缺少配置项 %s", key)
		}
		if strings.Compare(item.Action, settingsdata.TransferActionUpdate) != 0 || !item.Selected {
			t.Fatalf("%s 应可导入，实际 %s（%s）", key, item.Action, item.Reason)
		}
		if strings.Compare(item.Current, item.Incoming) == 0 {
			t.Fatalf("%s 的当前值与包内值不应相同", key)
		}
	}

	// 只应用访问地址：其余项不受影响
	result, err := TransferApply(raw, []string{settingsdata.TransferKeyAccess})
	if err != nil {
		t.Fatalf("应用失败: %v", err)
	}
	if len(result.Applied) != 1 || strings.Compare(result.Applied[0], settingsdata.TransferKeyAccess) != 0 {
		t.Fatalf("应只应用访问地址，实际 %v（失败 %v）", result.Applied, result.Failed)
	}
	if got := AccessGet().Address; strings.Compare(got, `https://panel.example.com`) != 0 {
		t.Fatalf("访问地址未生效: %q", got)
	}

	// 应用全部：DNS 落到临时 resolv.conf，镜像站被归一化
	result, err = TransferApply(raw, nil)
	if err != nil {
		t.Fatalf("应用全部失败: %v", err)
	}
	if len(result.Failed) != 0 {
		t.Fatalf("不应有失败项: %+v", result.Failed)
	}
	if len(result.Applied) != 5 {
		t.Fatalf("应应用 5 项，实际 %v", result.Applied)
	}
	if dns := DnsSettingsGet(); !dns.Enabled || len(dns.Servers) != 2 {
		t.Fatalf("DNS 配置未生效: %+v", dns)
	}
	content, err := os.ReadFile(resolvFile)
	if err != nil {
		t.Fatalf("读取临时 resolv.conf 失败: %v", err)
	}
	if !strings.Contains(string(content), "nameserver 1.1.1.1") {
		t.Fatalf("自定义 DNS 应写入 resolv.conf: %s", content)
	}
	if mirrors := containersvc.ImageMirrorGet().Mirrors; len(mirrors) != 1 || strings.Compare(mirrors[0], `docker.1ms.run`) != 0 {
		t.Fatalf("镜像池应归一化为主机名，实际 %v", mirrors)
	}
	if ntp := loadTimeSyncSettings().Servers; len(ntp) != 1 || strings.Compare(ntp[0], `ntp.tencent.com`) != 0 {
		t.Fatalf("NTP 服务器未生效: %v", ntp)
	}
	if bg := LoginBgSettingsGet(); !bg.Enabled || strings.Compare(bg.URL, `https://cdn.example.com/bg.png`) != 0 || bg.Mask != 40 {
		t.Fatalf("登录背景未生效: %+v", bg)
	}

	// 再预览：全部与本机一致，且默认不勾选
	plan, err = TransferPreview(raw)
	if err != nil {
		t.Fatalf("二次预览失败: %v", err)
	}
	if plan.Applicable {
		t.Fatal("已全部导入，二次预览不应还有可应用项")
	}
	for _, item := range plan.Items {
		if strings.Compare(item.Action, settingsdata.TransferActionSame) != 0 || item.Selected {
			t.Fatalf("%s 应判定为一致，实际 %s（selected=%v）", item.Key, item.Action, item.Selected)
		}
	}
}

// TestTransferPreviewRejectsBadDoc 非本面板的包 / 版本不符 / 非法 JSON 一律拒绝。
func TestTransferPreviewRejectsBadDoc(t *testing.T) {
	ensureTransferDB(t)

	badKind := transferDoc()
	badKind.Kind = `something-else`
	badVersion := transferDoc()
	badVersion.Version = settingsdata.TransferVersion + 1

	cases := []struct {
		name string
		raw  []byte
		want string
	}{
		{`空内容`, nil, `配置文件为空`},
		{`非法 JSON`, []byte(`{`), `不是合法的 JSON`},
		{`别人的包`, transferRaw(t, badKind), `不是本面板的配置包`},
		{`版本不支持`, transferRaw(t, badVersion), `版本不支持`},
		{`超出上限`, []byte(strings.Repeat(`a`, settingsdata.TransferMaxBytes+1)), `配置文件过大`},
	}
	for _, tc := range cases {
		if _, err := TransferPreview(tc.raw); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: 期望错误包含 %q，实际 %v", tc.name, tc.want, err)
		}
	}
}
