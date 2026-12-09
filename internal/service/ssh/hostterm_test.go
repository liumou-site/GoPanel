// hostterm_test.go 宿主机终端 WS 桥接的集成验证（真实 PTY + WebSocket 拨号）。
package ssh

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// TestServeHostTerminal 签发票据 → WS 连接 → 读取 Shell 提示输出 →
// 发送命令并等待回显，验证票据核销与 PTY 双向泵接。
func TestServeHostTerminal(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skip(`仅 Linux 环境执行（宿主机终端限定 Linux）`)
	}
	if !HostTerminalAvailable() {
		t.Skip(`非 root 环境跳过（宿主机终端需要 root）`)
	}

	token, expires, err := IssueHostTerminalTicket(false)
	if err != nil {
		t.Fatalf(`签发票据失败: %v`, err)
	}
	if strings.Compare(token, ``) == 0 || expires <= time.Now().Unix() {
		t.Fatalf(`票据内容异常: token=%q expires=%d`, token, expires)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = ServeHostTerminal(w, r)
	}))
	defer srv.Close()

	url := `ws` + strings.TrimPrefix(srv.URL, `http`) + `/terminal?ticket=` + token + `&cols=80&rows=24`
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf(`WS 连接失败: %v`, err)
	}
	defer ws.Close()

	// 汇聚 PTY 输出（后台持续读，主流程轮询匹配标记）
	out := make(chan string, 256)
	go func() {
		var sb strings.Builder
		for {
			_, data, rerr := ws.ReadMessage()
			if rerr != nil {
				out <- sb.String()
				return
			}
			sb.Write(data)
			out <- sb.String()
		}
	}()

	waitFor := func(needle string, timeout time.Duration) string {
		deadline := time.Now().Add(timeout)
		var last string
		for time.Now().Before(deadline) {
			select {
			case last = <-out:
				if strings.Contains(last, needle) {
					return last
				}
			case <-time.After(100 * time.Millisecond):
			}
		}
		return last
	}

	// 1. Shell 就绪：提示符输出（root 提示符 # 或 sh 的 $）
	if final := waitFor(`#`, 5*time.Second); !strings.Contains(final, `#`) && !strings.Contains(final, `$`) {
		t.Fatalf(`5 秒内未收到 Shell 提示输出，最后收到的内容: %q`, final)
	}

	// 2. 命令执行与回显（经 PTY 输入，标记值含运算避免与输入回显误判）
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte("echo gopanel_term_$((40+2))\r\n")); err != nil {
		t.Fatalf(`发送命令失败: %v`, err)
	}
	if final := waitFor(`gopanel_term_42`, 5*time.Second); !strings.Contains(final, `gopanel_term_42`) {
		t.Fatalf(`5 秒内未收到命令回显，最后收到的内容: %q`, final)
	}

	// 3. 票据单次有效：同一票据再次连接应失败
	ws.Close()
	ws2, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil {
		ws2.Close()
		t.Fatal(`已核销票据再次连接竟然成功`)
	}
}

// TestIssueHostTerminalTicketUnavailable 非 root 环境签发票据必须被拒绝。
// （root 环境下该用例退化为正向签发，covered by TestServeHostTerminal）
func TestIssueHostTerminalTicketUnavailable(t *testing.T) {
	if HostTerminalAvailable() {
		return // root 环境无法走本用例，正向路径已由集成用例覆盖
	}
	if _, _, err := IssueHostTerminalTicket(false); err == nil {
		t.Fatal(`非 root 环境签发票据应失败`)
	}
}
