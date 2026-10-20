// probe_test.go 环境探测与配置类的纯函数验证（不依赖真实桌面 / guacd）。
package desktop

import (
	"errors"
	"testing"
)

// TestGuacdVersionSupported 新握手要求 guacd ≥ 1.5.0。
func TestGuacdVersionSupported(t *testing.T) {
	cases := map[string]bool{
		`1.5.0`:  true,
		`1.6.0`:  true,
		`2.0.0`:  true,
		`1.4.0`:  false,
		`0.9.14`: false,
		`bad`:    false,
	}
	for version, want := range cases {
		if got := guacdVersionSupported(version); got != want {
			t.Fatalf(`guacdVersionSupported(%q) = %v, want %v`, version, got, want)
		}
	}
}

// TestDisplaySocketPath 显示号到 X11 socket 路径的推导。
func TestDisplaySocketPath(t *testing.T) {
	if got := displaySocketPath(`:0`); got != `/tmp/.X11-unix/X0` {
		t.Fatalf(`displaySocketPath(":0") = %q`, got)
	}
	if got := displaySocketPath(`:12`); got != `/tmp/.X11-unix/X12` {
		t.Fatalf(`displaySocketPath(":12") = %q`, got)
	}
	for _, invalid := range []string{``, `localhost:0`, `:`, `:abc`} {
		if got := displaySocketPath(invalid); got != `` {
			t.Fatalf(`displaySocketPath(%q) 应为空，实际 %q`, invalid, got)
		}
	}
}

// TestIsLocalAddr 判断地址是否指向本机（决定能否由面板拉起 x11vnc）。
func TestIsLocalAddr(t *testing.T) {
	locals := []string{`127.0.0.1:5900`, `localhost:5900`, `[::1]:5900`, `0.0.0.0:5900`}
	for _, addr := range locals {
		if !isLocalAddr(addr) {
			t.Fatalf(`%q 应识别为本机地址`, addr)
		}
	}
	remotes := []string{`10.0.0.2:5900`, `example.com:5900`, `bad-addr`}
	for _, addr := range remotes {
		if isLocalAddr(addr) {
			t.Fatalf(`%q 不应识别为本机地址`, addr)
		}
	}
}

// TestRandomPassword 随机口令长度与字符集。
func TestRandomPassword(t *testing.T) {
	password := randomPassword()
	if len(password) != vncPasswordChars {
		t.Fatalf(`口令长度 = %d, want %d`, len(password), vncPasswordChars)
	}
	for _, char := range password {
		if !containsRune(vncPasswordCharset, char) {
			t.Fatalf(`口令含非法字符 %q`, string(char))
		}
	}
	if randomPassword() == password {
		t.Fatal(`两次生成的口令不应相同`)
	}
}

// TestPreflightDisabled 关闭开关时直接返回 ErrDisabled（不做任何探测）。
func TestPreflightDisabled(t *testing.T) {
	restore := stubOptions()
	defer restore()
	Configure(Options{Enabled: false})
	if err := preflight(currentOptions()); !errors.Is(err, ErrDisabled) {
		t.Fatalf(`preflight = %v, want ErrDisabled`, err)
	}
}

// TestStatusDisabled 关闭开关时自检仍返回结果（绝不 panic），且不可用。
func TestStatusDisabled(t *testing.T) {
	restore := stubOptions()
	defer restore()
	Configure(Options{Enabled: false})
	result := Status()
	if result.Enabled {
		t.Fatal(`关闭后 enabled 应为 false`)
	}
	if result.Available {
		t.Fatal(`关闭后 available 应为 false`)
	}
	if len(result.Checks) != 4 {
		t.Fatalf(`自检项数 = %d, want 4`, len(result.Checks))
	}
}

// stubOptions 备份并重置进程内配置（测试之间互不污染）。
func stubOptions() func() {
	origin := currentOptions()
	vncState.mu.Lock()
	originProgress := vncState.proc
	originPassword := vncState.password
	vncState.proc = nil
	vncState.password = ``
	vncState.mu.Unlock()
	return func() {
		Configure(origin)
		vncState.mu.Lock()
		vncState.proc = originProgress
		vncState.password = originPassword
		vncState.mu.Unlock()
	}
}

// containsRune 判断字符是否在字符集中（避免额外引入 strings.ContainsRune 的语义差异）。
func containsRune(set string, target rune) bool {
	for _, char := range set {
		if char == target {
			return true
		}
	}
	return false
}
