package aiasset

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 模型清单只能来自官方 /models 接口：这里锁住「解析、去重、错误透出」三条底线，
// 防止有人为了省事把清单重新写回代码里。
func TestFetchModelsFromOfficialAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.URL.Path, `/v1/models`) != 0 {
			t.Fatalf(`应请求官方模型清单地址，实际：%s`, r.URL.Path)
		}
		if got := r.Header.Get(`Authorization`); strings.Compare(got, `Bearer sk-test`) != 0 {
			t.Fatalf(`鉴权头有误：%s`, got)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"deepseek-chat"},{"id":" deepseek-chat "},{"id":"deepseek-reasoner"},{"id":""}]}`))
	}))
	defer server.Close()

	svc := &Service{}
	models, err := svc.fetchModelsRaw(server.URL+`/v1/models`, &Resolved{APIKey: `sk-test`})
	if err != nil {
		t.Fatalf(`拉取模型清单失败：%v`, err)
	}
	if len(models) != 2 || strings.Compare(models[0], `deepseek-chat`) != 0 || strings.Compare(models[1], `deepseek-reasoner`) != 0 {
		t.Fatalf(`模型清单应去重去空：%v`, models)
	}
}

func TestFetchModelsAuthFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
	}))
	defer server.Close()

	svc := &Service{}
	_, err := svc.fetchModelsRaw(server.URL, &Resolved{APIKey: `sk-bad`})
	if err == nil || !strings.Contains(err.Error(), `401`) {
		t.Fatalf(`鉴权失败应透出 HTTP 状态：%v`, err)
	}
}

func TestFetchModelsEmptyList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	svc := &Service{}
	if _, err := svc.fetchModelsRaw(server.URL, &Resolved{APIKey: `sk-test`}); err == nil {
		t.Fatal(`官方接口无模型时应报错，而不是静默返回空清单`)
	}
}
