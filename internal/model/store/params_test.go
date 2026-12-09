package store

import (
	"strings"
	"testing"
)

func strPtr(s string) *string { return &s }

func TestRepoQueryRequestNormalize(t *testing.T) {
	cases := []struct {
		in       RepoQueryRequest
		wantPage int
		wantSize int
	}{
		{RepoQueryRequest{}, 1, 20},
		{RepoQueryRequest{Page: -2, Size: -5}, 1, 20},
		{RepoQueryRequest{Page: 3, Size: 50}, 3, 50},
	}
	for _, tc := range cases {
		got := tc.in
		got.LikeName = "keep"
		got.Normalize()
		if got.Page != tc.wantPage || got.Size != tc.wantSize {
			t.Errorf("Normalize() = (%d,%d)，期望 (%d,%d)", got.Page, got.Size, tc.wantPage, tc.wantSize)
		}
		if strings.Compare(got.LikeName, "keep") != 0 {
			t.Error("Normalize 误改了筛选字段")
		}
	}
}

func TestAppQueryRequestNormalize(t *testing.T) {
	t.Run("零值取默认分页", func(t *testing.T) {
		q := &AppQueryRequest{}
		q.Normalize()
		if q.Page != 1 || q.Size != DefaultAppPageSize || q.Category != nil {
			t.Fatalf("结果 = %+v，期望 page=1 size=10 category=nil", q)
		}
	})

	t.Run("cate 回填到 Category", func(t *testing.T) {
		q := &AppQueryRequest{Page: 2, Size: 5, Category2: "database"}
		q.Normalize()
		if q.Category == nil || strings.Compare(*q.Category, "database") != 0 {
			t.Fatalf("Category = %v，期望 database", q.Category)
		}
		if q.Page != 2 || q.Size != 5 {
			t.Fatalf("合法分页被改：%d/%d", q.Page, q.Size)
		}
	})

	t.Run("已有 Category 优先", func(t *testing.T) {
		q := &AppQueryRequest{Category: strPtr("tool"), Category2: "database"}
		q.Normalize()
		if strings.Compare(*q.Category, "tool") != 0 {
			t.Fatalf("Category = %q，期望 tool 不被 cate 覆盖", *q.Category)
		}
	})
}

func TestMatchesKeyword(t *testing.T) {
	app := &App{Ident: "nginx", Name: "Nginx Proxy", Summary: "web server", Tags: "proxy,http", Category: "web", Author: "team", Publisher: "Acme"}
	cases := []struct {
		keyword string
		want    bool
	}{
		{"", true},
		{"   ", true},
		{"NGINX", true}, // 大小写不敏感
		{"  proxy ", true},
		{"web server", true},
		{"team", true},
		{"acme", true}, // 发布者也参与关键字搜索
		{"redis", false},
	}
	for _, tc := range cases {
		q := &AppQueryRequest{Keyword: tc.keyword}
		if got := q.MatchesKeyword(app); got != tc.want {
			t.Errorf("MatchesKeyword(%q) = %v，期望 %v", tc.keyword, got, tc.want)
		}
	}
}

func TestMatchesType(t *testing.T) {
	app := &App{Type: "docker"}
	cases := []struct {
		typePtr *string
		want    bool
	}{
		{nil, true},
		{strPtr("  "), true},
		{strPtr("DOCKER"), true},
		{strPtr(" docker "), true},
		{strPtr("binary"), false},
	}
	for _, tc := range cases {
		q := &AppQueryRequest{Type: tc.typePtr}
		if got := q.MatchesType(app); got != tc.want {
			t.Errorf("MatchesType(%v) = %v，期望 %v", tc.typePtr, got, tc.want)
		}
	}
}

func TestTrimOptional(t *testing.T) {
	if got := trimOptional(nil); got != nil {
		t.Fatal("nil 应保持 nil")
	}
	if got := trimOptional(strPtr("   ")); got != nil {
		t.Fatal("空白值应归一为 nil")
	}
	got := trimOptional(strPtr("  docker  "))
	if got == nil || strings.Compare(*got, "docker") != 0 {
		t.Fatalf("应返回去空白后的值，实际 %v", got)
	}
}

func TestInstalledQueryRequestNormalize(t *testing.T) {
	q := &InstalledQueryRequest{
		Page: -1, Size: 0, Keyword: "  nginx  ", Sort: "  NAME  ",
		Category: strPtr("   "), Type: strPtr(" docker "),
	}
	q.Normalize()
	if q.Page != 1 || q.Size != 20 {
		t.Fatalf("分页 = %d/%d，期望 1/20", q.Page, q.Size)
	}
	if strings.Compare(q.Keyword, "nginx") != 0 || strings.Compare(q.Sort, "name") != 0 {
		t.Fatalf("Keyword/Sort = %q/%q，期望 nginx/name", q.Keyword, q.Sort)
	}
	if q.Category != nil {
		t.Fatal("空白 Category 应归一为 nil")
	}
	if q.Type == nil || strings.Compare(*q.Type, "docker") != 0 {
		t.Fatalf("Type = %v，期望 docker", q.Type)
	}
}

func TestRepoApplyDefaultsAndIsRemote(t *testing.T) {
	r := &Repo{URL: "  https://example.com/repo.toml  "}
	r.ApplyDefaults()
	if strings.Compare(r.URL, "https://example.com/repo.toml") != 0 || strings.Compare(r.Name, r.URL) != 0 || strings.Compare(r.Enabled, "1") != 0 || strings.Compare(r.Branch, "main") != 0 {
		t.Fatalf("ApplyDefaults() = %+v", r)
	}
	if !r.IsRemote() {
		t.Fatal("https URL 应判定为远端")
	}

	local := &Repo{URL: "HTTPS://Example.COM/x", Name: "x", Enabled: "0", Branch: "dev"}
	local.ApplyDefaults()
	if !local.IsRemote() {
		t.Fatal("大写 HTTPS 也应判定为远端（大小写不敏感）")
	}
	if strings.Compare(local.Name, "x") != 0 || strings.Compare(local.Enabled, "0") != 0 || strings.Compare(local.Branch, "dev") != 0 {
		t.Fatalf("已有值不应被覆盖：%+v", local)
	}
	local.URL = "/opt/store"
	if local.IsRemote() {
		t.Fatal("本地目录不应判定为远端")
	}
}
