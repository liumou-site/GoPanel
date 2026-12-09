// probe_test.go 环境探测与配置类的纯函数验证（不依赖真实桌面 / guacd）。
package desktop

import (
	"errors"
	"os"
	"strings"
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
	if got := displaySocketPath(`:0`); strings.Compare(got, `/tmp/.X11-unix/X0`) != 0 {
		t.Fatalf(`displaySocketPath(":0") = %q`, got)
	}
	if got := displaySocketPath(`:12`); strings.Compare(got, `/tmp/.X11-unix/X12`) != 0 {
		t.Fatalf(`displaySocketPath(":12") = %q`, got)
	}
	for _, invalid := range []string{``, `localhost:0`, `:`, `:abc`} {
		if got := displaySocketPath(invalid); strings.Compare(got, ``) != 0 {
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
	if strings.Compare(randomPassword(), password) == 0 {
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
	// 四项环境检查 + 一项真实链路（link）。链路那一项不在这里断言结论：
	// 它取决于本机是否真的跑着 guacd / x11vnc（开发机常常是跑着的），
	// 「三态各自的判据」由 link_test.go 用假网关固定。
	if len(result.Checks) != 5 {
		t.Fatalf(`自检项数 = %d, want 5`, len(result.Checks))
	}
	if strings.Compare(result.Checks[4].Key, linkCheckKey) != 0 {
		t.Fatalf(`第五项应为 %s，实际 %s`, linkCheckKey, result.Checks[4].Key)
	}
}

// TestSessionTypeWayland 无 X11 socket 但存在 Wayland 线索时识别为 wayland。
func TestSessionTypeWayland(t *testing.T) {
	t.Setenv(`XDG_SESSION_TYPE`, `wayland`)
	if got := sessionType(`:99`); strings.Compare(got, sessionWayland) != 0 {
		t.Fatalf(`sessionType(":99") = %q, want %q`, got, sessionWayland)
	}
}

// TestCheckDisplayWaylandIsWarn Wayland 记为 warn：可用性交给采集端一项判定，不再直接判 fail。
func TestCheckDisplayWaylandIsWarn(t *testing.T) {
	t.Setenv(`XDG_SESSION_TYPE`, `wayland`)
	check, session := checkDisplay(Options{Enabled: true, Display: `:99`})
	if strings.Compare(session, sessionWayland) != 0 {
		t.Fatalf(`会话类型 = %q, want %q`, session, sessionWayland)
	}
	if strings.Compare(check.Status, checkStatusWarn) != 0 {
		t.Fatalf(`Wayland 的桌面会话状态 = %q, want %q`, check.Status, checkStatusWarn)
	}
	if strings.Compare(check.Hint, ``) == 0 {
		t.Fatal(`Wayland 必须给出采集端提示`)
	}
}

// TestCheckVNCWaylandNeedsCapture Wayland 且采集端未监听时判 fail 并给 Wayland 提示。
func TestCheckVNCWaylandNeedsCapture(t *testing.T) {
	// 端口 1 必然无人监听，且属于本机地址（不会走「外网不可达」分支）
	check := checkVNC(Options{Enabled: true, Display: `:99`, VNCAddr: `127.0.0.1:1`, AutoStartVNC: true}, sessionWayland)
	if strings.Compare(check.Status, checkStatusFail) != 0 {
		t.Fatalf(`状态 = %q, want %q`, check.Status, checkStatusFail)
	}
	if strings.Compare(check.Hint, ``) == 0 {
		t.Fatal(`Wayland 采集端缺失必须给出提示`)
	}
}

// TestWaylandHintMentionsConfig Wayland 提示必须包含改配置的关键动作。
func TestWaylandHintMentionsConfig(t *testing.T) {
	hint := waylandHint()
	if !strings.Contains(hint, `auto_start_vnc = false`) {
		t.Fatalf(`提示应包含 auto_start_vnc = false，实际 %q`, hint)
	}
	if !strings.Contains(hint, `vnc_addr`) {
		t.Fatalf(`提示应包含 vnc_addr，实际 %q`, hint)
	}
}

// TestStaleVNCPIDRejectsNonOwner PID 文件内容非法或指向非 x11vnc 进程时不得回收。
func TestStaleVNCPIDRejectsNonOwner(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(desktopDataDir(), 0o700); err != nil {
		t.Fatalf(`创建目录失败: %v`, err)
	}

	// 非法内容：解析失败并清理 PID 文件
	if err := os.WriteFile(vncPIDFile(), []byte(`not-a-pid`), 0o600); err != nil {
		t.Fatalf(`写入 PID 文件失败: %v`, err)
	}
	if pid, ok := staleVNCPID(`127.0.0.1:5900`); ok || pid != 0 {
		t.Fatalf(`非法 PID 文件不应命中，实际 pid=%d ok=%v`, pid, ok)
	}
	if _, err := os.Stat(vncPIDFile()); !os.IsNotExist(err) {
		t.Fatal(`非法 PID 文件应被清理`)
	}

	// 指向测试进程自身：cmdline 不含 x11vnc，必须拒绝（避免误杀任意进程）
	if err := writeVNCPID(os.Getpid()); err != nil {
		t.Fatalf(`写入 PID 失败: %v`, err)
	}
	if pid, ok := staleVNCPID(`127.0.0.1:5900`); ok || pid != 0 {
		t.Fatalf(`非 x11vnc 进程不应命中，实际 pid=%d ok=%v`, pid, ok)
	}
	if reclaimStaleVNC(`127.0.0.1:5900`) {
		t.Fatal(`reclaimStaleVNC 不应回收非自家进程`)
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
