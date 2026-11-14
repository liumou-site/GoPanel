package aiassistant

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

// TestStreamChatEino 验证 Eino 接入后仍保持面板事件契约：
// 文本增量逐段回传、工具调用分片按轮聚合、token 用量取流末统计。
func TestStreamChatEino(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != `/chat/completions` {
			t.Errorf(`请求路径 = %s，期望 /chat/completions`, r.URL.Path)
		}
		w.Header().Set(`Content-Type`, `text/event-stream`)
		frames := []string{
			`{"choices":[{"delta":{"content":"你好"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"db_query","arguments":"{\"sql\":\"SELECT "}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1\"}"}}]}}]}`,
			`{"choices":[{"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":3,"completion_tokens":5,"total_tokens":8}}`,
			`[DONE]`,
		}
		for _, frame := range frames {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", frame)
		}
	}))
	defer srv.Close()

	var deltas []string
	emit := func(event aidata.StreamEvent) error {
		if event.Type == `delta` {
			deltas = append(deltas, event.Text)
		}
		return nil
	}
	answer, calls, usage, err := (&Service{}).streamChat(context.Background(), streamChatParams{
		rc:       &ResolvedConfig{BaseURL: srv.URL, APIKey: `test-key`, Model: `test-model`},
		messages: []aidata.UpstreamMessage{{Role: `user`, Content: `查一下`}},
		emit:     emit,
	})
	if err != nil {
		t.Fatalf(`streamChat 失败：%v`, err)
	}
	if answer != `你好` || strings.Join(deltas, ``) != `你好` {
		t.Fatalf(`回答 = %q，增量 = %v`, answer, deltas)
	}
	if len(calls) != 1 {
		t.Fatalf(`工具调用数 = %d，期望 1`, len(calls))
	}
	if calls[0].ID != `call_1` || calls[0].Function.Name != `db_query` ||
		calls[0].Function.Arguments != `{"sql":"SELECT 1"}` {
		t.Fatalf(`工具调用 = %+v`, calls[0])
	}
	if usage == nil || usage.TotalTokens != 8 {
		t.Fatalf(`用量 = %+v，期望 total=8`, usage)
	}
}
