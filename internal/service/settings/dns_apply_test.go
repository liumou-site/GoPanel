package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tempResolvPath 在临时目录中构造 resolv.conf 路径（二进制宿主机安装下
// 文件操作直接作用于传入路径，测试用临时路径隔离真实系统）。
func tempResolvPath(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, `etc`, `resolv.conf`)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf(`创建 etc 目录失败: %v`, err)
	}
	return path
}

// readFile 读取文件内容（不存在返回空串）。
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ``
		}
		t.Fatalf(`读取 %s 失败: %v`, path, err)
	}
	return string(data)
}

func TestResolvConfPath(t *testing.T) {
	// 二进制宿主机安装：固定返回本机 /etc/resolv.conf
	if got := resolvConfPath(); strings.Compare(got, `/etc/resolv.conf`) != 0 {
		t.Fatalf(`resolvConfPath = %q, 期望 /etc/resolv.conf`, got)
	}
}

func TestApplyAndRevert(t *testing.T) {
	path := tempResolvPath(t)
	original := `# 注释行
nameserver 223.5.5.5
nameserver 114.114.114.114
search example.com
options timeout:1
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf(`写入初始文件失败: %v`, err)
	}

	// 应用自定义 DNS
	servers := []string{`1.1.1.1`, `8.8.8.8`}
	if err := applyResolvConf(path, true, servers); err != nil {
		t.Fatalf(`应用失败: %v`, err)
	}
	applied := readFile(t, path)
	for _, want := range []string{blockBegin, `nameserver 1.1.1.1`, `nameserver 8.8.8.8`, blockEnd, `#gopanel-orig-nameserver nameserver 223.5.5.5`, `search example.com`} {
		if !strings.Contains(applied, want) {
			t.Fatalf(`应用后缺少 %q，实际内容:\n%s`, want, applied)
		}
	}
	if !resolvConfApplied(path, servers) {
		t.Fatalf(`应用后 applied 应为 true`)
	}

	// 重复应用（换服务器）不叠加块
	if err := applyResolvConf(path, true, []string{`9.9.9.9`}); err != nil {
		t.Fatalf(`重复应用失败: %v`, err)
	}
	reapplied := readFile(t, path)
	if got := strings.Count(reapplied, blockBegin); got != 1 {
		t.Fatalf(`重复应用后自定义块数量 = %d，期望 1`, got)
	}
	if strings.Contains(reapplied, `1.1.1.1`) || !strings.Contains(reapplied, `9.9.9.9`) {
		t.Fatalf(`重复应用未正确替换服务器，实际内容:\n%s`, reapplied)
	}

	// 恢复：原 nameserver 还原、自定义块移除
	if err := applyResolvConf(path, false, nil); err != nil {
		t.Fatalf(`恢复失败: %v`, err)
	}
	reverted := readFile(t, path)
	if strings.Contains(reverted, `gopanel-dns`) || strings.Contains(reverted, `9.9.9.9`) {
		t.Fatalf(`恢复后仍残留自定义内容:\n%s`, reverted)
	}
	for _, want := range []string{`nameserver 223.5.5.5`, `nameserver 114.114.114.114`, `search example.com`} {
		if !strings.Contains(reverted, want) {
			t.Fatalf(`恢复后缺少 %q，实际内容:\n%s`, want, reverted)
		}
	}
	if resolvConfApplied(path, servers) {
		t.Fatalf(`恢复后 applied 应为 false`)
	}
}

func TestApplyToMissingFile(t *testing.T) {
	path := tempResolvPath(t)
	if err := applyResolvConf(path, true, []string{`223.5.5.5`}); err != nil {
		t.Fatalf(`应用失败: %v`, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf(`应创建 %s: %v`, path, err)
	}
	// 原文件不存在 → 恢复后删除文件
	if err := applyResolvConf(path, false, nil); err != nil {
		t.Fatalf(`恢复失败: %v`, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf(`恢复后应删除 %s（原文件不存在），err = %v`, path, err)
	}
}

func TestCurrentNameservers(t *testing.T) {
	path := tempResolvPath(t)
	original := "nameserver 8.8.8.8\n# nameserver 1.1.1.1\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf(`写入失败: %v`, err)
	}
	got := currentNameservers(path)
	if len(got) != 1 || strings.Compare(got[0], `8.8.8.8`) != 0 {
		t.Fatalf(`currentNameservers = %v，期望 [8.8.8.8]`, got)
	}
}

func TestIncompleteBlockKeepsFile(t *testing.T) {
	path := tempResolvPath(t)
	// 用户手动删除了块结束标记（模拟编辑中断）
	broken := "nameserver 8.8.8.8\n" + blockBegin + "\nnameserver 1.1.1.1\n"
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatalf(`写入失败: %v`, err)
	}
	// 块不完整：removeBlock 保持原样，恢复不破坏文件
	lines, _, err := readResolvConf(path)
	if err != nil {
		t.Fatalf(`读取失败: %v`, err)
	}
	got := removeBlock(lines)
	if len(got) != len(lines) {
		t.Fatalf(`removeBlock 应保持原样（标记不完整），实际行数 %d → %d`, len(lines), len(got))
	}
	if resolvConfApplied(path, []string{`1.1.1.1`}) {
		t.Fatalf(`标记不完整时 applied 应为 false`)
	}
	if err := applyResolvConf(path, false, nil); err != nil {
		t.Fatalf(`恢复失败: %v`, err)
	}
	after := readFile(t, path)
	if !strings.Contains(after, `nameserver 8.8.8.8`) {
		t.Fatalf(`恢复后应保留用户原有 nameserver:\n%s`, after)
	}
}

func TestNormalizeServers(t *testing.T) {
	got, err := NormalizeServers([]string{` 8.8.8.8 `, `8.8.8.8`, ``, `bad`})
	if err == nil {
		t.Fatalf(`应拒绝非法地址 bad，got = %v`, got)
	}
	// 仅支持 IPv4：IPv6 应被拒绝
	if _, err = NormalizeServers([]string{`2001:4860:4860::8888`}); err == nil {
		t.Fatalf(`应拒绝 IPv6 地址 2001:4860:4860::8888`)
	}
	got, err = NormalizeServers([]string{` 8.8.8.8 `, `8.8.8.8`, `114.114.114.114`})
	if err != nil {
		t.Fatalf(`NormalizeServers 失败: %v`, err)
	}
	if len(got) != 2 || strings.Compare(got[0], `8.8.8.8`) != 0 || strings.Compare(got[1], `114.114.114.114`) != 0 {
		t.Fatalf(`NormalizeServers = %v，期望去重后 [8.8.8.8, 114.114.114.114]`, got)
	}
	_, err = NormalizeServers([]string{`1.1.1.1`, `2.2.2.2`, `3.3.3.3`, `4.4.4.4`, `5.5.5.5`, `6.6.6.6`})
	if err == nil {
		t.Fatalf(`应拒绝超过 %d 个服务器`, MaxDnsServers)
	}
}

func TestDnsCheckServersValidation(t *testing.T) {
	// 空列表 = 关闭自定义 DNS：走系统默认 DNS 检测，不报参数错误
	resp, err := DnsCheckServers(nil, ``)
	if err != nil {
		t.Fatalf(`空服务器列表不应报错（系统默认 DNS），err = %v`, err)
	}
	if resp == nil || len(resp.Results) != 1 {
		t.Fatalf(`系统默认 DNS 检测应返回 1 条结果，resp = %+v`, resp)
	}
	if strings.Compare(resp.Results[0].Server, `系统默认 DNS`) != 0 {
		t.Fatalf(`结果应标记为系统默认 DNS，got %q`, resp.Results[0].Server)
	}
	// 含非法地址应报错
	if _, err := DnsCheckServers([]string{`8.8.8.8`, `2001:4860:4860::8888`}, ``); err == nil {
		t.Fatalf(`含 IPv6 地址应报错（仅支持 IPv4）`)
	}
}
