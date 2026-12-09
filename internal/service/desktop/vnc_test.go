// vnc_test.go 采集端监听策略与「两个视角地址」的判据。
//
// 默认必须仍然只监听回环；只有显式配置了本机非回环的 vnc_addr_for_guacd 时，
// 才允许绑到那块网卡（跨 netns 的 guacd 只能经它访问），且永不绑 0.0.0.0。
package desktop

import (
	"net"
	"strings"
	"testing"
)

// hasArg 判断参数表里是否有某个开关。
func hasArg(args []string, flag string) bool {
	for _, arg := range args {
		if strings.Compare(arg, flag) == 0 {
			return true
		}
	}
	return false
}

// argValue 取开关后面的值（取不到返回空串）。
func argValue(args []string, flag string) string {
	for i, arg := range args {
		if strings.Compare(arg, flag) == 0 && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ``
}

// localNonLoopbackIPv4 找一个本机非回环 IPv4 地址（没有则跳过用例）。
func localNonLoopbackIPv4(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Skipf(`读取网卡地址失败: %v`, err)
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.To4() == nil || ipNet.IP.IsLinkLocalUnicast() {
			continue
		}
		return ipNet.IP.String()
	}
	t.Skip(`本机没有非回环 IPv4 地址`)
	return ``
}

// TestStartX11VNCArgsDefaultsToLoopback 未配置 guacd 视角地址时仍是 -localhost。
func TestStartX11VNCArgsDefaultsToLoopback(t *testing.T) {
	args := startX11VNCArgs(Options{VNCAddr: `127.0.0.1:5900`}, `5900`, `/tmp/pass`)
	if !hasArg(args, `-localhost`) {
		t.Fatalf(`默认应只监听回环: %v`, args)
	}
	if hasArg(args, `-listen`) {
		t.Fatalf(`默认不该出现 -listen: %v`, args)
	}
	if strings.Compare(argValue(args, `-rfbport`), `5900`) != 0 {
		t.Fatalf(`端口参数丢了: %v`, args)
	}
}

// TestStartX11VNCArgsBindsConfiguredHost 显式配置本机非回环地址时只绑该网卡。
func TestStartX11VNCArgsBindsConfiguredHost(t *testing.T) {
	host := localNonLoopbackIPv4(t)
	opt := Options{VNCAddr: `127.0.0.1:5900`, VNCAddrForGuacd: net.JoinHostPort(host, `5900`)}

	args := startX11VNCArgs(opt, `5900`, `/tmp/pass`)
	if hasArg(args, `-localhost`) {
		t.Fatalf(`已配置跨 netns 地址时不能再带 -localhost: %v`, args)
	}
	if got := argValue(args, `-listen`); strings.Compare(got, host) != 0 {
		t.Fatalf(`-listen = %q，期望 %q`, got, host)
	}

	// 探测地址必须跟着绑定地址走，否则 waitVNCListening 永远等不到
	if got, want := opt.vncProbeAddr(), net.JoinHostPort(host, `5900`); strings.Compare(got, want) != 0 {
		t.Fatalf(`vncProbeAddr = %q，期望 %q`, got, want)
	}
}

// TestStartX11VNCArgsRejectsUnsafeHosts 通配地址与外部主机名一律回到 -localhost。
func TestStartX11VNCArgsRejectsUnsafeHosts(t *testing.T) {
	cases := []string{`0.0.0.0:5900`, `[::]:5900`, `host.docker.internal:5900`, `10.1.2.3:5900`}
	for _, target := range cases {
		opt := Options{VNCAddr: `127.0.0.1:5900`, VNCAddrForGuacd: target}
		args := startX11VNCArgs(opt, `5900`, `/tmp/pass`)
		if hasArg(args, `-listen`) {
			t.Errorf(`%s 不该被绑定（会外扩或绑不上）: %v`, target, args)
		}
		if !hasArg(args, `-localhost`) {
			t.Errorf(`%s 应回到 -localhost: %v`, target, args)
		}
		if strings.Compare(opt.vncProbeAddr(), `127.0.0.1:5900`) != 0 {
			t.Errorf(`%s 的探测地址应保持 VNCAddr，实际 %q`, target, opt.vncProbeAddr())
		}
	}
}

// TestGuacdVNCAddr 留空沿用面板视角地址，显式值去空白后生效。
func TestGuacdVNCAddr(t *testing.T) {
	opt := Options{VNCAddr: `127.0.0.1:5900`}
	if got := opt.guacdVNCAddr(); strings.Compare(got, `127.0.0.1:5900`) != 0 {
		t.Fatalf(`留空应沿用 vnc_addr，实际 %q`, got)
	}
	opt.VNCAddrForGuacd = ` 172.17.0.1:5900 `
	if got := opt.guacdVNCAddr(); strings.Compare(got, `172.17.0.1:5900`) != 0 {
		t.Fatalf(`显式值应去空白生效，实际 %q`, got)
	}
}

// TestVNCCredentialFromConfig 面板未拉起采集端时用配置里的口令。
func TestVNCCredentialFromConfig(t *testing.T) {
	if got := vncCredential(Options{VNCPassword: ` secret `}); strings.Compare(got, `secret`) != 0 {
		t.Fatalf(`口令应取配置并去空白，实际 %q`, got)
	}
}

// TestVNCCredentialUsesRuntimePassword 面板自己的进程存活时必须用运行时随机口令，
// 不能回退到通常为空的 vnc_password。
func TestVNCCredentialUsesRuntimePassword(t *testing.T) {
	vncState.mu.Lock()
	originProc, originPassword := vncState.proc, vncState.password
	vncState.proc = &vncProcess{done: make(chan struct{})}
	vncState.password = `runtime-pass`
	vncState.mu.Unlock()
	t.Cleanup(func() {
		vncState.mu.Lock()
		vncState.proc, vncState.password = originProc, originPassword
		vncState.mu.Unlock()
	})

	if got := vncCredential(Options{VNCPassword: ``}); strings.Compare(got, `runtime-pass`) != 0 {
		t.Fatalf(`应使用运行时口令，实际 %q`, got)
	}
}

// TestVNCCredentialFallsBackWhenProcessDead 进程已退出时不能继续复用旧随机口令。
func TestVNCCredentialFallsBackWhenProcessDead(t *testing.T) {
	done := make(chan struct{})
	close(done)
	vncState.mu.Lock()
	originProc, originPassword := vncState.proc, vncState.password
	vncState.proc = &vncProcess{done: done}
	vncState.password = `stale-pass`
	vncState.mu.Unlock()
	t.Cleanup(func() {
		vncState.mu.Lock()
		vncState.proc, vncState.password = originProc, originPassword
		vncState.mu.Unlock()
	})

	if got := vncCredential(Options{VNCPassword: ` config-pass `}); strings.Compare(got, `config-pass`) != 0 {
		t.Fatalf(`进程退出后应回退配置口令，实际 %q`, got)
	}
}

// TestVNCProcessAlive done 关闭前存活、关闭后死亡。
func TestVNCProcessAlive(t *testing.T) {
	done := make(chan struct{})
	proc := &vncProcess{done: done}
	if !vncProcessAlive(proc) {
		t.Fatal(`done 未关闭时应判为存活`)
	}
	close(done)
	if vncProcessAlive(proc) {
		t.Fatal(`done 关闭后应判为死亡`)
	}
	if vncProcessAlive(nil) {
		t.Fatal(`nil 句柄应判为死亡`)
	}
}

// TestHostIsLoopback 只把真正的回环写法判成回环（host.docker.internal 不是）。
func TestHostIsLoopback(t *testing.T) {
	for _, addr := range []string{`127.0.0.1:5900`, `localhost:5900`, `[::1]:5900`} {
		if !hostIsLoopback(addr) {
			t.Errorf(`%s 应判为回环`, addr)
		}
	}
	for _, addr := range []string{`172.17.0.1:5900`, `host.docker.internal:5900`, `bad`} {
		if hostIsLoopback(addr) {
			t.Errorf(`%s 不该判为回环`, addr)
		}
	}
}

// TestVNCParamsUsesGivenAddr guacd 视角地址必须是拼装参数的唯一来源。
func TestVNCParamsUsesGivenAddr(t *testing.T) {
	params := vncParams(`172.17.0.1:5900`, `secret`)
	if strings.Compare(params[`hostname`], `172.17.0.1`) != 0 || strings.Compare(params[`port`], `5900`) != 0 {
		t.Fatalf(`connect 参数用了错误地址: %v`, params)
	}
	if strings.Contains(params[`hostname`], `127.0.0.1`) {
		t.Fatalf(`不该回落到宿主回环地址: %v`, params)
	}
}
