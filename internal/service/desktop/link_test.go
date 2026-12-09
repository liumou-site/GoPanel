// link_test.go 画面链路探测：用假 guacd 覆盖「读到首帧 / 回 error / 未验证 / 缓存」。
//
// 这些用例守的是本次故障的判据本身：**握手成功不等于画面能出来** ——
// 容器化 guacd 正是「握手全过、随后回 error」，旧的四项检查对此全绿。
package desktop

import (
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

// startFakeGuacd 起一个假网关：完成 select/size/image → args → connect → ready 握手后，
// 由 tail 决定「交互阶段」写什么。hits 累计建连次数（缓存用例用）。
func startFakeGuacd(t *testing.T, tail func(net.Conn, *instructionReader)) (string, *int32) {
	t.Helper()
	listener, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf(`监听失败: %v`, err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	var hits int32
	go func() {
		for {
			conn, aerr := listener.Accept()
			if aerr != nil {
				return
			}
			atomic.AddInt32(&hits, 1)
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				reader := newInstructionReader(c)
				for i := 0; i < 3; i++ { // select / size / image
					if _, rerr := reader.Read(); rerr != nil {
						return
					}
				}
				_, _ = c.Write(NewInstruction(`args`, `VERSION_1_5_0`, `hostname`, `port`, `password`).Encode())
				if _, rerr := reader.Read(); rerr != nil { // connect
					return
				}
				_, _ = c.Write(NewInstruction(`ready`, `conn-1`).Encode())
				if tail != nil {
					tail(c, reader)
				}
			}(conn)
		}
	}()
	return listener.Addr().String(), &hits
}

// linkPrior 造一份「网关与采集端都正常」的前四项结果。
func linkPrior() []desktopdata.Check {
	return []desktopdata.Check{
		{Key: `guacd`, Status: checkStatusOK},
		{Key: `vnc`, Status: checkStatusOK},
	}
}

// TestCheckLinkOK 读到首帧即通过（nop 只是保活，不能当画面）。
func TestCheckLinkOK(t *testing.T) {
	addr, _ := startFakeGuacd(t, func(c net.Conn, _ *instructionReader) {
		_, _ = c.Write(NewInstruction(`nop`).Encode())
		_, _ = c.Write(NewInstruction(`size`, `0`, `1280`, `800`).Encode())
		_, _ = c.Write(NewInstruction(`blob`, `0`, `0`, `0`, `0`, `AAAA`).Encode())
	})
	invalidateLinkProbe()
	t.Cleanup(invalidateLinkProbe)

	check := checkLink(Options{GuacdAddr: addr, VNCAddr: `127.0.0.1:5999`}, linkPrior())
	if strings.Compare(check.Status, checkStatusOK) != 0 {
		t.Fatalf(`状态 = %s（%s），期望 ok`, check.Status, check.Message)
	}
	if strings.Compare(check.Key, linkCheckKey) != 0 || strings.Compare(check.Label, linkCheckLabel) != 0 {
		t.Fatalf(`卡片标识异常: %+v`, check)
	}
}

// TestCheckLinkFailOnGuacdError 握手成功但网关回 error → 必须判 fail 并带上原文。
func TestCheckLinkFailOnGuacdError(t *testing.T) {
	addr, _ := startFakeGuacd(t, func(c net.Conn, _ *instructionReader) {
		_, _ = c.Write(NewInstruction(`error`, `519`, `Unable to connect to VNC server`).Encode())
	})
	invalidateLinkProbe()
	t.Cleanup(invalidateLinkProbe)

	check := checkLink(Options{GuacdAddr: addr, VNCAddr: `127.0.0.1:5999`}, linkPrior())
	if strings.Compare(check.Status, checkStatusFail) != 0 {
		t.Fatalf(`状态 = %s（%s），期望 fail`, check.Status, check.Message)
	}
	if !strings.Contains(check.Message, `Unable to connect to VNC server`) {
		t.Fatalf(`卡片未带 guacd 原文: %s`, check.Message)
	}
	if strings.Compare(check.Hint, ``) == 0 {
		t.Fatal(`失败必须给修法`)
	}
}

// TestCheckLinkFailOnTimeout 网关保持沉默 → fail，不能挂死。
func TestCheckLinkFailOnTimeout(t *testing.T) {
	addr, _ := startFakeGuacd(t, func(_ net.Conn, _ *instructionReader) {
		// 握手后什么都不写：AwaitFirstFrame 只能靠 3 秒预算兜底
	})
	invalidateLinkProbe()
	t.Cleanup(invalidateLinkProbe)

	started := time.Now()
	check := checkLink(Options{GuacdAddr: addr, VNCAddr: `127.0.0.1:5999`}, linkPrior())
	if strings.Compare(check.Status, checkStatusFail) != 0 {
		t.Fatalf(`状态 = %s（%s），期望 fail`, check.Status, check.Message)
	}
	if elapsed := time.Since(started); elapsed > linkProbeTimeout+2*time.Second {
		t.Fatalf(`探测耗时 %s，超过预算`, elapsed)
	}
}

// TestCheckLinkWarnWhenNotVerified 采集端尚未监听 → warn（未验证），且不发起任何连接。
func TestCheckLinkWarnWhenNotVerified(t *testing.T) {
	addr, hits := startFakeGuacd(t, nil)
	invalidateLinkProbe()
	t.Cleanup(invalidateLinkProbe)

	prior := []desktopdata.Check{
		{Key: `guacd`, Status: checkStatusOK},
		{Key: `vnc`, Status: checkStatusWarn},
	}
	check := checkLink(Options{GuacdAddr: addr, VNCAddr: `127.0.0.1:5999`}, prior)
	if strings.Compare(check.Status, checkStatusWarn) != 0 {
		t.Fatalf(`状态 = %s（%s），期望 warn`, check.Status, check.Message)
	}
	if !strings.Contains(check.Message, `未验证`) {
		t.Fatalf(`warn 必须说清是「未验证」: %s`, check.Message)
	}
	if got := atomic.LoadInt32(hits); got != 0 {
		t.Fatalf(`未验证场景不该建连，实际 %d 次`, got)
	}
}

// TestProbeLinkSingleFlight 并发探测必须合并成一次 guacd 握手，不能每个请求各建一条。
func TestProbeLinkSingleFlight(t *testing.T) {
	addr, hits := startFakeGuacd(t, func(c net.Conn, _ *instructionReader) {
		time.Sleep(200 * time.Millisecond)
		_, _ = c.Write(NewInstruction(`blob`, `0`, `0`, `0`, `0`, `AAAA`).Encode())
	})
	invalidateLinkProbe()
	t.Cleanup(invalidateLinkProbe)

	opt := Options{GuacdAddr: addr, VNCAddr: `127.0.0.1:5999`}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if outcome := probeLink(opt); !outcome.ok {
				t.Errorf(`并发探测失败: %s`, outcome.reason)
			}
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(hits); got != 1 {
		t.Fatalf(`并发探测建连次数 = %d，期望 1`, got)
	}
}

// TestProbeLinkCache 10 秒缓存：页面轮询不能把 guacd 打成短连接风暴。
func TestProbeLinkCache(t *testing.T) {
	addr, hits := startFakeGuacd(t, func(c net.Conn, _ *instructionReader) {
		_, _ = c.Write(NewInstruction(`blob`, `0`, `0`, `0`, `0`, `AAAA`).Encode())
	})
	invalidateLinkProbe()
	t.Cleanup(invalidateLinkProbe)

	opt := Options{GuacdAddr: addr, VNCAddr: `127.0.0.1:5999`}
	if outcome := probeLink(opt); !outcome.ok {
		t.Fatalf(`首次探测应通过: %s`, outcome.reason)
	}
	if outcome := probeLink(opt); !outcome.ok {
		t.Fatalf(`缓存命中应通过: %s`, outcome.reason)
	}
	if got := atomic.LoadInt32(hits); got != 1 {
		t.Fatalf(`缓存期内建连次数 = %d，期望 1`, got)
	}

	// 配置变更（地址 / 口令）后必须重新探测
	invalidateLinkProbe()
	if outcome := probeLink(opt); !outcome.ok {
		t.Fatalf(`缓存失效后应通过: %s`, outcome.reason)
	}
	if got := atomic.LoadInt32(hits); got != 2 {
		t.Fatalf(`缓存失效后建连次数 = %d，期望 2`, got)
	}
}

// TestLinkHintMentionsContainerFix 回环地址 + 失败时，提示必须给出「容器里的 127.0.0.1」修法。
func TestLinkHintMentionsContainerFix(t *testing.T) {
	hint := linkHint(Options{VNCAddr: `127.0.0.1:5900`})
	if !strings.Contains(hint, `--network host`) || !strings.Contains(hint, `vnc_addr_for_guacd`) {
		t.Fatalf(`提示未给出两条修法: %s`, hint)
	}
}
