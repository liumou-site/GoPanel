package database

import (
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestClassifyTerminalFrame(t *testing.T) {
	cases := []struct {
		name    string
		msgType int
		data    string
		want    terminalFrameKind
		ctlType string
	}{
		{"二进制帧恒为终端输入", websocket.BinaryMessage, `{"type":"resize"}`, terminalFrameInput, ``},
		{"纯文本输入", websocket.TextMessage, `SELECT 1;`, terminalFrameInput, ``},
		{"空白文本", websocket.TextMessage, `   `, terminalFrameInput, ``},
		{"普通 JSON 文本交给 CLI", websocket.TextMessage, `{"a":1}`, terminalFrameInput, ``},
		{"畸形 JSON 按输入兼容", websocket.TextMessage, `{"type":`, terminalFrameInput, ``},
		{"resize 控制帧", websocket.TextMessage, `{"type":"resize","cols":120,"rows":40}`, terminalFrameControl, ctlResize},
		{"session 控制帧", websocket.TextMessage, `{"type":"session","session_id":"abc"}`, terminalFrameControl, ctlSession},
		{"未知控制帧丢弃", websocket.TextMessage, `{"type":"evil","data":"x"}`, terminalFrameUnknownControl, `evil`},
	}
	for _, c := range cases {
		f, got := classifyTerminalFrame(c.msgType, []byte(c.data))
		if got != c.want {
			t.Errorf("%s：kind = %v，期望 %v", c.name, got, c.want)
		}
		if strings.Compare(f.Type, c.ctlType) != 0 {
			t.Errorf("%s：type = %q，期望 %q", c.name, f.Type, c.ctlType)
		}
	}
}

func TestControlFrameResizeValidation(t *testing.T) {
	cases := []struct {
		cols, rows int
		want       bool
	}{
		{80, 24, true},
		{2, 2, true},
		{500, 500, true},
		{1, 24, false},
		{80, 501, false},
		{0, 0, false},
	}
	for _, c := range cases {
		f := terminalControlFrame{Type: ctlResize, Cols: c.cols, Rows: c.rows}
		if got := f.validResize(); got != c.want {
			t.Errorf("resize(%d,%d) = %v，期望 %v", c.cols, c.rows, got, c.want)
		}
	}
	// 非 resize 类型即便带合法尺寸也不算
	if (terminalControlFrame{Type: ctlSession, Cols: 80, Rows: 24}).validResize() {
		t.Fatal("非 resize 控制帧不应通过尺寸校验")
	}
}

func TestCloseReasonCarriesAdminAction(t *testing.T) {
	s := newFakeLive(`s1`, time.Now())
	if got := closeReason(s); strings.Compare(got, `closed`) != 0 {
		t.Fatalf("未结束会话的默认原因应为 closed，实际 %q", got)
	}
	s.Close(`force_closed`)
	if got := closeReason(s); strings.Compare(got, `force_closed`) != 0 {
		t.Fatalf("关闭帧应带出强制关闭原因，实际 %q", got)
	}
}
