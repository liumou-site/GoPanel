// hosts_test.go /etc/hosts 解析与保存：混合行往返保真、禁用行还原、
// 校验拒绝（坏 IP / 空主机名 / 全空保存）、备份落盘。
package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// withTempHosts 把 /etc/hosts 指向临时文件，返回还原函数。
func withTempHosts(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, `hosts`)
	if strings.Compare(content, "") != 0 {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("写入临时 hosts 失败：%v", err)
		}
	}
	old := etcHostsPath
	etcHostsPath = path
	t.Cleanup(func() { etcHostsPath = old })
	return path
}

const mixedHosts = `127.0.0.1 localhost
# GoPanel 管理的自定义段
::1 localhost ip6-localhost
# 10.0.0.5 old-node.example.com 已下线
10.0.0.6 node-a.internal node-a # 机房 A
这行不是合法记录
`

func TestHostsGetParsesMixedLines(t *testing.T) {
	withTempHosts(t, mixedHosts)
	view := HostsGet()
	if len(view.Lines) != 6 {
		t.Fatalf("期望 6 行，实际 %d：%+v", len(view.Lines), view.Lines)
	}
	cases := []struct {
		kind    string
		enabled bool
		ip      string
		first   string
	}{
		{kind: `entry`, enabled: true, ip: `127.0.0.1`, first: `localhost`},
		{kind: `raw`}, // 注释行
		{kind: `entry`, enabled: true, ip: `::1`},
		{kind: `raw`}, // 带自由文本备注的禁用行，无法安全启用 → 原样保留
		{kind: `entry`, enabled: true, ip: `10.0.0.6`, first: `node-a.internal`},
		{kind: `raw`}, // 非法行
	}
	for i, c := range cases {
		l := view.Lines[i]
		if strings.Compare(l.Kind, c.kind) != 0 {
			t.Errorf("行 %d kind = %q，期望 %q", i+1, l.Kind, c.kind)
		}
		if strings.Compare(c.ip, "") != 0 && strings.Compare(l.IP, c.ip) != 0 {
			t.Errorf("行 %d ip = %q，期望 %q", i+1, l.IP, c.ip)
		}
		if strings.Compare(c.first, "") != 0 && (len(l.Hostnames) == 0 || strings.Compare(l.Hostnames[0], c.first) != 0) {
			t.Errorf("行 %d hostnames = %v，期望首项 %q", i+1, l.Hostnames, c.first)
		}
		if strings.Compare(c.kind, `entry`) == 0 && l.Enabled != c.enabled {
			t.Errorf("行 %d enabled = %v，期望 %v", i+1, l.Enabled, c.enabled)
		}
	}
	// 行尾备注
	if got := view.Lines[4].Comment; strings.Compare(got, `机房 A`) != 0 {
		t.Errorf("行 5 备注 = %q，期望 %q", got, `机房 A`)
	}
	if !view.Writable {
		t.Errorf("临时文件应可写")
	}
}

func TestHostsSaveRoundTrip(t *testing.T) {
	path := withTempHosts(t, mixedHosts)
	view := HostsGet()
	// 原样保存：raw 行保留、禁用行保持注释、启用行规范化
	saved, err := HostsSave(view.Lines)
	if err != nil {
		t.Fatalf("保存失败：%v", err)
	}
	data, _ := os.ReadFile(path)
	content := string(data)
	for _, want := range []string{
		`127.0.0.1 localhost`,
		`# GoPanel 管理的自定义段`,
		`# 10.0.0.5 old-node.example.com`,
		`10.0.0.6 node-a.internal node-a # 机房 A`,
		`这行不是合法记录`,
	} {
		if !strings.Contains(content, want) {
			t.Errorf("回写内容缺少 %q\n实际：\n%s", want, content)
		}
	}
	if len(saved.Lines) != len(view.Lines) {
		t.Errorf("保存后行数 %d，期望 %d", len(saved.Lines), len(view.Lines))
	}
	// 备份文件存在且为原文
	bak, err := os.ReadFile(path + `.gopanel.bak`)
	if err != nil {
		t.Fatalf("备份文件不存在：%v", err)
	}
	if strings.Compare(string(bak), mixedHosts) != 0 {
		t.Errorf("备份内容与原文不一致：\n%s", bak)
	}
}

func TestHostsSaveToggleAndValidate(t *testing.T) {
	path := withTempHosts(t, "127.0.0.1 localhost\n# 10.0.0.5 old-node.example.com 已下线\n# 10.0.0.9 old.example.com\n")
	view := HostsGet()
	// 自由文本备注的禁用行（第 2 行）应保持 raw 原样
	if strings.Compare(view.Lines[1].Kind, `raw`) != 0 || strings.Compare(view.Lines[1].Raw, `# 10.0.0.5 old-node.example.com 已下线`) != 0 {
		t.Errorf("带自由备注的禁用行应降级 raw，实际 %+v", view.Lines[1])
	}
	// 启用标准形态的禁用行（第 3 行）
	if strings.Compare(view.Lines[2].Kind, `entry`) != 0 || view.Lines[2].Enabled {
		t.Fatalf("第 3 行应为禁用 entry，实际 %+v", view.Lines[2])
	}
	view.Lines[2].Enabled = true
	if _, err := HostsSave(view.Lines); err != nil {
		t.Fatalf("启用保存失败：%v", err)
	}
	data, _ := os.ReadFile(path)
	content := string(data)
	if strings.Contains(content, `# 10.0.0.9`) {
		t.Errorf("启用后不应再是注释行：\n%s", content)
	}
	if !strings.Contains(content, `# 10.0.0.5 old-node.example.com 已下线`) {
		t.Errorf("raw 行应原样保留：\n%s", content)
	}
	// 坏 IP
	bad := settingsdata.HostLine{Kind: `entry`, Enabled: true, IP: `999.1.1.1`, Hostnames: []string{`x`}}
	if _, err := HostsSave(append(view.Lines, bad)); err == nil {
		t.Errorf("坏 IP 应被拒绝")
	}
	// 空主机名
	if _, err := HostsSave([]settingsdata.HostLine{
		{Kind: `entry`, Enabled: true, IP: `1.2.3.4`},
	}); err == nil {
		t.Errorf("空主机名应被拒绝")
	}
	// 全删（无 entry）
	rawOnly := []settingsdata.HostLine{{Kind: `raw`, Raw: `# 只剩注释`}}
	if _, err := HostsSave(rawOnly); err == nil {
		t.Errorf("无解析记录应被拒绝")
	}
	// 空表
	if _, err := HostsSave(nil); err == nil {
		t.Errorf("空文件应被拒绝")
	}
	// 主机名非法字符
	if _, err := HostsSave([]settingsdata.HostLine{
		{Kind: `entry`, Enabled: true, IP: `1.2.3.4`, Hostnames: []string{`a b.com`}},
	}); err == nil {
		t.Errorf("含空格主机名应被拒绝")
	}
}
