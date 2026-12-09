// vnc_bind.go 采集端的「监听策略」与「交给 guacd 的口令」。
//
// 与 vnc.go 分开的原因：vnc.go 管进程生命周期（拉起 / 等待监听 / 回收孤儿 /
// PID 文件），这里管的是**两个视角**带来的一处差异 —— 面板探什么地址、
// guacd 连什么地址、采集端该绑哪块网卡、用哪一份口令。
// 这一组判据一起变（配了 vnc_addr_for_guacd 就同时影响绑定与探测），
// 混进生命周期文件里会让人以为它们是独立的两件事。
package desktop

import "strings"

// startX11VNCArgs 拼装采集进程参数（监听策略随 guacd 视角地址变化）。
//
// 默认仍是 `-localhost`：采集端只监听回环，端口不暴露到任何网络。
// 只有当使用者显式配置了 `vnc_addr_for_guacd` 且其 host 是本机非回环网卡
// （典型是 docker0 网关 172.17.0.1）时，才改为 `-listen <该地址>` ——
// 容器里的 guacd 只能经这块网卡访问宿主采集端，绑定它既够用又不外扩；
// 0.0.0.0 / :: 由 vncBindHost 拒绝，不会走到这里。
func startX11VNCArgs(opt Options, port, passwdFile string) []string {
	args := []string{`-display`, opt.Display, `-auth`, `guess`}
	if host := opt.vncBindHost(); strings.Compare(host, ``) != 0 {
		args = append(args, `-listen`, host)
	} else {
		args = append(args, `-localhost`)
	}
	return append(args,
		`-rfbauth`, passwdFile,
		`-forever`, `-shared`, `-noxdamage`,
		`-rfbport`, port,
		`-quiet`,
	)
}

// vncCredential 返回当前应交给 guacd 的 VNC 口令。
//
// 面板自己拉起的实例用的是进程内随机口令（不在配置里），只有复用外部实例时
// 才取 [desktop] vnc_password。链路探测与真实连接必须用同一份口令，
// 否则自检会把「口令其实是面板自己设的」误报成 Authentication failure。
func vncCredential(opt Options) string {
	vncState.mu.Lock()
	defer vncState.mu.Unlock()
	return vncCredentialLocked(opt)
}

// vncCredentialLocked 是持有 vncState.mu 时的口令选择逻辑。
func vncCredentialLocked(opt Options) string {
	if vncState.proc != nil && vncProcessAlive(vncState.proc) && strings.Compare(vncState.password, ``) != 0 {
		return vncState.password
	}
	return strings.TrimSpace(opt.VNCPassword)
}
