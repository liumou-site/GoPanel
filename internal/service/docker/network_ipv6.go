// network_ipv6.go 创建 IPv6 网络前的能力预检。
//
// 为什么要预检，而不是等 Docker 报错再翻译：
//   - 引擎的报错是**结果导向**的（「找不到可用地址池」），可它既可能是因为
//     daemon 没开 ipv6，也可能是因为默认池分完了 —— 光看报错分不清，猜错就
//     把用户引到错误的设置页；
//   - 预检能在**发请求之前**判断，用户少等一次往返，且提示可以精确到
//     「哪一项没开、去哪儿开」。
//
// 预检只做能确定性判断的事：daemon.json 里 `ipv6` 是否开启。
// 地址池是否够用不在这里判 —— 那要模拟 Docker 的分配算法，猜错了比不猜更糟，
// 交给引擎报错 + classifyNetworkError 兜底。
package docker

import berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"

// checkIPv6Available 校验「现在能不能建 IPv6 网络」。
//
// wantV6 为 false 时直接放行（不建 IPv6 网络的请求与这件事无关）。
// daemon.json 读不到时**不拦**：读不到的原因可能是面板没权限、也可能配置
// 在别处（Docker Desktop、systemd unit 里写 -ipv6），此时拦下会误伤 ——
// 让引擎去判，报错仍会被 classifyNetworkError 翻译成可读文案。
func (s *Service) checkIPv6Available(wantV6 bool) error {
	if !wantV6 {
		return nil
	}
	cfg, err := s.GetDaemonConfig()
	if err != nil || cfg == nil {
		return nil
	}
	return ipv6AvailabilityError(cfg.IPv6)
}

// ipv6AvailabilityError 把「daemon 的 ipv6 开关」翻译成预检结论。
//
// 抽成纯函数（而非直接写在 checkIPv6Available 里）是为了它能被单测覆盖 ——
// checkIPv6Available 要读宿主机的 daemon.json，测试机上的内容不由我们决定。
func ipv6AvailabilityError(daemonIPv6 bool) error {
	if daemonIPv6 {
		return nil
	}
	return berrors.New(berrors.CodeDockerIPv6Disabled,
		`Docker 守护进程未启用 IPv6，无法创建 IPv6 网络。`+
			`请到「Docker 配置」开启 IPv6（地址池可填 fd00:abcd::/64）并重启 Docker 后重试`)
}

// ipv6Requested 判断本次请求是否要建 / 改出一条 IPv6 网络。
//
// 判据是「勾了 IPv6」而不是「填了 IPv6 子网」：勾了但没填子网同样会走
// Docker 的自动分配 —— 正是 ISSUE #118 里报错的那条路径。
func ipv6Requested(in *NetworkCreateInput) bool {
	return in != nil && in.ipv6Enabled()
}

// ipv6UpdateRequested 判断更新请求改完之后是否要 IPv6。
//
// 更新是「在现状上叠加」，所以要看改动后的结果而不是入参：
// 入参没提 IPv6 但网络本来就是双栈、且这次改了子网触发重建 —— 重建出来的
// 仍是 IPv6 网络，同样需要 daemon 开着 ipv6。
func ipv6UpdateRequested(after networkDraft) bool {
	return after.IPv6
}
