package aiassistant

import (
	"fmt"
	"strings"
	"testing"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

// TestSystemPromptRequirements 静态提示必须交代命令块格式与面板知识，否则模型会退回泛泛而谈。
func TestSystemPromptRequirements(t *testing.T) {
	required := []string{
		`GoPanel`, `gopanel-cmd`, `审批`, `反向代理`, `证书`,
		`不要编造`, `不会自动执行`, `risk`,
	}
	for _, want := range required {
		if !strings.Contains(systemPrompt, want) {
			t.Fatalf(`系统提示缺少关键信息：%q`, want)
		}
	}
	// 命令约束使用真实常量，避免提示与实现漂移
	if !strings.Contains(systemPrompt, `30 秒`) || !strings.Contains(systemPrompt, `60 秒`) {
		t.Fatal(`系统提示未包含真实超时约束`)
	}
}

// TestEnvironmentMessage 运行环境消息需带版本、时间与文件上下文范围；
// 工具开启时附带工具规则，关闭时不附带。
func TestEnvironmentMessage(t *testing.T) {
	text := environmentMessage(false)
	for _, want := range []string{`GoPanel`, `当前时间：`, `命令执行：`, `文件上下文：`, `/var/log`} {
		if !strings.Contains(text, want) {
			t.Fatalf(`运行环境缺少 %q，实际：%s`, want, text)
		}
	}
	if strings.Contains(text, `db_query`) {
		t.Fatal(`工具关闭时不应出现数据工具说明`)
	}
	if enabled := environmentMessage(true); !strings.Contains(enabled, `db_query`) ||
		!strings.Contains(enabled, `api_request`) {
		t.Fatalf(`工具开启时缺少工具规则：%s`, enabled)
	}
}

// TestBuildMessagesManualPanelDedup 用户已手动附加面板概览时不应再自动注入一份。
func TestBuildMessagesManualPanelDedup(t *testing.T) {
	svc := &Service{}
	req := &aidata.ChatRequest{
		Messages: []aidata.ChatMessage{{Role: `user`, Content: `站点为什么 502`}},
		Contexts: []aidata.ContextItem{{Kind: `panel`, Label: `面板概览`, Content: `反向代理站点：1 个`}},
	}
	msgs := svc.buildMessages(req)
	if len(msgs) != 4 {
		t.Fatalf(`期望 2 条系统消息 + 1 条用户上下文 + 1 条历史，实际 %d`, len(msgs))
	}
	if msgs[0].Content != systemPrompt {
		t.Fatal(`首条消息应为静态系统提示`)
	}
	if !strings.Contains(fmt.Sprintf(`%v`, msgs[2].Content), `用户手动附加`) {
		t.Fatalf(`第三条应为用户上下文，实际：%v`, msgs[2].Content)
	}
	if strings.Compare(msgs[3].Role, `user`) != 0 || msgs[3].Content != `站点为什么 502` {
		t.Fatalf(`历史消息异常：%+v`, msgs[3])
	}
}

// TestBuildMessagesHistoryAndRoles 历史超长时只保留最近条数，非法角色回退为 user。
func TestBuildMessagesHistoryAndRoles(t *testing.T) {
	svc := &Service{}
	history := make([]aidata.ChatMessage, 0, 25)
	for i := 0; i < 25; i++ {
		role := `user`
		if i%2 == 1 {
			role = `assistant`
		}
		history = append(history, aidata.ChatMessage{Role: role, Content: string(rune('a' + i%26))})
	}
	history[24].Role = `system`
	msgs := svc.buildMessages(&aidata.ChatRequest{Messages: history})
	// 2 条系统消息 + 20 条历史（自动概览因无数据库而跳过）
	if len(msgs) != 2+maxHistoryMessages {
		t.Fatalf(`历史截断异常：%d`, len(msgs))
	}
	last := msgs[len(msgs)-1]
	if strings.Compare(last.Role, `user`) != 0 {
		t.Fatalf(`非法角色应回退为 user，实际 %q`, last.Role)
	}
}

// TestAutoContextEnabled nil 默认开启，显式 false 关闭。
func TestAutoContextEnabled(t *testing.T) {
	off, on := false, true
	cases := []struct {
		name string
		req  *aidata.ChatRequest
		want bool
	}{
		{`nil 请求`, nil, true},
		{`未传字段`, &aidata.ChatRequest{}, true},
		{`显式关闭`, &aidata.ChatRequest{AutoContext: &off}, false},
		{`显式开启`, &aidata.ChatRequest{AutoContext: &on}, true},
	}
	for _, tc := range cases {
		if got := tc.req.AutoContextEnabled(); got != tc.want {
			t.Fatalf(`%s：期望 %v，实际 %v`, tc.name, tc.want, got)
		}
	}
}

// TestPanelContextText 概览文本带表头并在超预算时截断。
func TestPanelContextText(t *testing.T) {
	view := &aidata.PanelContextView{
		Summary: `GoPanel 面板资源概览`,
		Lines:   []string{`反向代理站点：1 个`, strings.Repeat(`x`, maxPanelContextChars)},
	}
	text := panelContextText(view)
	if !strings.HasPrefix(text, `【GoPanel 面板概览】`) || !strings.Contains(text, `反向代理站点：1 个`) {
		t.Fatalf(`概览文本缺少表头或内容：%s`, text)
	}
	if !strings.Contains(text, `已截断`) || len(text) > maxPanelContextChars+200 {
		t.Fatalf(`概览未按预算截断：len=%d`, len(text))
	}
	if strings.Compare(panelContextText(nil), ``) != 0 {
		t.Fatal(`nil 概览应返回空串`)
	}
}

// TestCertExpiryText / TestAgoText 相对时间文案。
func TestCertExpiryText(t *testing.T) {
	now := time.Now().Unix()
	cases := []struct {
		notAfter uint
		want     string
	}{
		{0, `未设置到期时间`},
		{uint(now - 3*86400), `已过期 3 天`},
		{uint(now - 600), `已过期（不足 1 天）`},
		{uint(now + 5*86400), `5 天后到期`},
	}
	for _, tc := range cases {
		if got := certExpiryText(tc.notAfter); strings.Compare(got, tc.want) != 0 {
			t.Fatalf(`期望 %q，实际 %q`, tc.want, got)
		}
	}
}

func TestHumanDuration(t *testing.T) {
	cases := []struct {
		seconds int64
		want    string
	}{
		{0, `0 分钟`},
		{90, `1 分钟`},
		{3 * 3600, `3 小时 0 分钟`},
		{2*86400 + 5*3600, `2 天 5 小时`},
	}
	for _, tc := range cases {
		if got := humanDuration(tc.seconds); strings.Compare(got, tc.want) != 0 {
			t.Fatalf(`%d 秒：期望 %q，实际 %q`, tc.seconds, tc.want, got)
		}
	}
}
