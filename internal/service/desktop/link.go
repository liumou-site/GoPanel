// link.go 画面链路探测：回答「画面到底能不能出来」，而不是「端口在不在」。
//
// 为什么需要单独一项（这条是踩出来的）：guacd 常以 docker 容器的形式部署，
// 与面板不在同一个 netns。面板侧的端口探测（vncReachable / guacdReachable）
// 与「桌面会话存在」全都从宿主视角看，四项全绿；而 guacd 拿到的
// hostname=127.0.0.1 在容器里指向容器自身，连不上采集端，于是握手成功、
// 画面永远出不来（会话 0s 结束）。判据缺口不是「少了一项检查」，
// 而是「已有的检查问的不是同一个 netns 里的事实」。
//
// 所以这里做一次**真实链路**：用与正式连接完全相同的参数走一遍
// select → args → connect → ready，再读到第一条会画东西的指令才算通过。
// 认证失败、地址不通、分辨率协商被拒都会以 guacd 原文直接冒出来。
//
// 三条纪律：
//   - 只探测、不拉起：采集端没在监听时不代替 ensureVNC 启动它（那有副作用）；
//   - 结果分三态：warn 只用于「未验证」，绝不拿来掩盖失败；
//   - 短连接：3 秒预算、结束即 Close；结果缓存 10 秒，避免页面轮询把 guacd
//     打成短连接风暴（Configure 时失效）。
package desktop

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

const (
	// linkProbeTimeout 单次链路探测的读预算（本机握手通常数十毫秒）
	linkProbeTimeout = 3 * time.Second
	// linkProbeTTL 探测结果缓存时长
	linkProbeTTL = 10 * time.Second

	// linkCheckKey 检查项标识（前端按 key 渲染卡片）
	linkCheckKey = `link`
	// linkCheckLabel 检查项名称
	linkCheckLabel = `画面链路`
)

// linkOutcome 一次链路探测的结论。
type linkOutcome struct {
	ok         bool   // 是否读到首帧
	reason     string // 未通过时的原始原因（guacd 原文 / 超时 / 建连失败）
	hint       string // 结论专属修复建议（空 = 用通用 linkHint）
	authFailed bool   // 采集端认证被拒（口令不匹配），供孤儿回收判定
}

// linkCache 探测结果缓存（进程内，单飞：同一时刻只允许一个探测在跑）。
type linkCacheState struct {
	mu         sync.Mutex
	cond       *sync.Cond
	valid      bool
	probing    bool
	generation uint64
	at         time.Time
	outcome    linkOutcome
}

var linkCache linkCacheState

func init() {
	linkCache.cond = sync.NewCond(&linkCache.mu)
}

// invalidateLinkProbe 作废缓存（Configure 变更地址 / 口令时调用）。
func invalidateLinkProbe() {
	linkCache.mu.Lock()
	linkCache.valid = false
	linkCache.generation++
	linkCache.at = time.Time{}
	linkCache.outcome = linkOutcome{}
	linkCache.mu.Unlock()
}

// checkLink 生成「画面链路」卡片。
//
// prior 是前四项的结果：网关/采集端本身不可用时不做真实握手，判 warn 并
// 说明「未验证」—— 那是「还没到能验证的时候」，不是「验证失败」。
func checkLink(opt Options, prior []desktopdata.Check) desktopdata.Check {
	check := desktopdata.Check{Key: linkCheckKey, Label: linkCheckLabel, Status: checkStatusWarn}
	if message, unverified := linkUnverified(prior); unverified {
		// 未验证不给「修复提示」：此刻没有失败可修，给一条命令只会让人去改
		// 一项本来就会自动补齐的配置。
		check.Message = message
		return check
	}
	outcome := probeLink(opt)
	if outcome.ok {
		check.Status = checkStatusOK
		check.Message = fmt.Sprintf(`已完成真实握手并收到画面指令（%s → %s）`,
			opt.GuacdAddr, opt.guacdVNCAddr())
		return check
	}
	// 面板被 kill -9 后重启的场景：自家遗留的 x11vnc（PID 文件在案）持有的是
	// 上一进程的随机口令，本进程无从得知，链路探测必然报「认证被拒」。此时若
	// 只报 fail 会把连接按钮禁用死——而唯一能回收它的 ensureVNC 又只在连接
	// 路径上触发，形成死锁（只能手工 pkill 才能恢复）。这里识别「记录在案的
	// 自家孤儿」并回收，卡片转 warn（未验证语义），连接时由 ensureVNC 重新拉起。
	// 外部 VNC 服务不匹配此分支：没有 PID 文件或 cmdline 不符，行为不变。
	if outcome.authFailed {
		if _, ours := staleVNCPID(opt.vncProbeAddr()); ours {
			if reclaimStaleVNC(opt.vncProbeAddr()) {
				invalidateLinkProbe()
				check.Status = checkStatusWarn
				check.Message = `已回收面板重启前遗留的采集端（其口令随旧进程丢失），` +
					`连接时将自动重新拉起并生成新随机口令`
				return check
			}
		}
	}
	check.Status = checkStatusFail
	check.Message = `画面链路不通：` + outcome.reason
	check.Hint = outcome.hint
	if strings.Compare(check.Hint, ``) == 0 {
		check.Hint = linkHint(opt)
	}
	return check
}

// linkUnverified 判断前四项里是否已有一项让「真实握手」失去意义。
func linkUnverified(prior []desktopdata.Check) (string, bool) {
	if check := checkOf(prior, `guacd`); check == nil || strings.Compare(check.Status, checkStatusOK) != 0 {
		return `远程桌面网关不可用，画面链路未验证`, true
	}
	if check := checkOf(prior, `vnc`); check == nil || strings.Compare(check.Status, checkStatusFail) == 0 {
		return `采集端不可用，画面链路未验证`, true
	}
	if check := checkOf(prior, `vnc`); check != nil && strings.Compare(check.Status, checkStatusWarn) == 0 {
		return `采集端尚未监听（连接时由面板拉起），画面链路未验证`, true
	}
	return ``, false
}

// checkOf 按 key 取前四项里的一项（取不到返回 nil）。
func checkOf(checks []desktopdata.Check, key string) *desktopdata.Check {
	for i := range checks {
		if strings.Compare(checks[i].Key, key) == 0 {
			return &checks[i]
		}
	}
	return nil
}

// probeLink 带缓存与单飞地执行一次链路探测。
func probeLink(opt Options) linkOutcome {
	linkCache.mu.Lock()
	for {
		if linkCache.valid && time.Since(linkCache.at) < linkProbeTTL {
			outcome := linkCache.outcome
			linkCache.mu.Unlock()
			return outcome
		}
		if linkCache.probing {
			// 已有探测在跑：等它结束，再回到循环判断结果是否可用。
			linkCache.cond.Wait()
			continue
		}
		break
	}
	generation := linkCache.generation
	linkCache.probing = true
	linkCache.mu.Unlock()

	outcome := runLinkProbe(opt)

	linkCache.mu.Lock()
	// 探测期间配置被改过：旧参数的结果不能写回缓存，让等待者重新探测。
	if linkCache.generation == generation {
		linkCache.outcome = outcome
		linkCache.at = time.Now()
		linkCache.valid = true
	}
	linkCache.probing = false
	linkCache.cond.Broadcast()
	linkCache.mu.Unlock()
	return outcome
}

// runLinkProbe 用正式连接的同一套参数做一次握手 + 首帧。
func runLinkProbe(opt Options) linkOutcome {
	info := clientInfo{
		Width:  desktopDefaultWidth,
		Height: desktopDefaultHeight,
		DPI:    desktopDefaultDPI,
	}
	session, err := dialGuacdWith(guacdDialParams{
		Addr:             opt.GuacdAddr,
		DialTimeout:      linkProbeTimeout,
		HandshakeTimeout: linkProbeTimeout,
		Info:             info,
		Params:           vncParams(opt.guacdVNCAddr(), vncCredential(opt)),
	})
	if err != nil {
		// 握手阶段也会收到 guacd 的 error（认证失败通常在 connect→ready 之间报出），
		// 这类错误同样需要 RFB 预检才能定位；guacd 建连失败则原因已明，不做预检。
		if strings.Contains(err.Error(), `远程桌面网关返回错误`) {
			return diagnoseLinkFailure(opt, err.Error())
		}
		return linkOutcome{reason: err.Error()}
	}
	defer func() { _ = session.Close() }()
	if err := session.AwaitFirstFrame(linkProbeTimeout); err != nil {
		return diagnoseLinkFailure(opt, err.Error())
	}
	return linkOutcome{ok: true}
}

// diagnoseLinkFailure 链路握手失败后做面板侧 RFB 预检，把 guacd 的笼统错误
// 翻译成「改口令」还是「改网络」（详见 rfb_probe.go 文件头）。
func diagnoseLinkFailure(opt Options, reason string) linkOutcome {
	diag := diagnoseVNC(opt.vncProbeAddr(), vncCredential(opt))
	out := linkOutcome{reason: reason + `；` + diag.text}
	if diag.kind == vncDiagAuthFailed {
		out.authFailed = true
		out.hint = `把 [desktop] vnc_password 改为采集端的实际口令：复用外部 VNC 服务时，` +
			`面板不会修改它的口令，配置口令必须与该服务自身一致；采集端若是面板自动拉起的 x11vnc，` +
			`可在「连接参数」里点「重置 VNC 口令」`
	}
	return out
}

// linkHint 失败时的可执行提示。
//
// 回环地址这条是本次问题的现场：使用者按文档用 `-p 127.0.0.1:4822:4822`
// 起了桥接网络的 guacd，一切都"正常"，只有画面出不来。
func linkHint(opt Options) string {
	target := opt.guacdVNCAddr()
	if hostIsLoopback(target) && strings.Compare(opt.vncBindHost(), ``) == 0 {
		return `guacd 若跑在 docker 容器里，容器内的 127.0.0.1 指向容器自身：` +
			`用 --network host 重跑 guacd，或把 [desktop] vnc_addr_for_guacd 设为容器可达的宿主地址` +
			`（如 172.17.0.1:5900；Kylin/Podman 常为 10.88.0.1:5900）后重启面板，` +
			`面板会自动让 x11vnc 监听该网卡；` +
			`若 5900 已被 vino/旧 x11vnc 占用，面板会直接复用但不知道其口令，先停掉它再重连`
	}
	return `确认采集端 ` + target + ` 可连、[desktop] vnc_password 与该实例一致；` +
		`容器化 guacd 必须能路由到该地址（桥接网络下回环地址不可用）`
}

// hostIsLoopback 判断 host:port 的 host 是否回环（用于识别 netns 陷阱）。
func hostIsLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	host = strings.Trim(host, `[]`)
	if strings.EqualFold(host, `localhost`) {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
