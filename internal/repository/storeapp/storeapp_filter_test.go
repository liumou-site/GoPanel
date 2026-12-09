package storeapp

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestStoreAppChannelAndArchFilter 版本类型与架构筛选：
// 渠道/架构建模为「,a,b,」形式，需精确匹配单项，且未声明架构视为不限。
func TestStoreAppChannelAndArchFilter(t *testing.T) {
	newTestEnv(t)
	repo := New()
	apps := []*storedata.App{
		{Ident: `multi`, Name: `Multi`, RepoKey: `local`, Category: `工具`,
			Channel: `stable`, Channels: `,stable,beta,`, Arch: `,amd64,arm64,`},
		{Ident: `devonly`, Name: `DevOnly`, RepoKey: `local`, Category: `工具`,
			Channel: `dev`, Channels: `,dev,`, Arch: ``},
		{Ident: `armonly`, Name: `ArmOnly`, RepoKey: `local`, Category: `数据库`,
			Channel: `stable`, Channels: `,stable,`, Arch: `,arm64,`},
	}
	for _, app := range apps {
		if err := repo.Upsert(app); err != nil {
			t.Fatalf("Upsert 失败: %v", err)
		}
	}
	idents := func(query *storedata.AppQueryRequest) []string {
		t.Helper()
		rows, err := repo.List(query)
		if err != nil {
			t.Fatalf("查询失败: %v", err)
		}
		out := make([]string, 0, len(rows))
		for _, row := range rows {
			out = append(out, row.Ident)
		}
		return out
	}

	cases := []struct {
		name  string
		query *storedata.AppQueryRequest
		want  []string
	}{
		{name: "按稳定版筛选", query: &storedata.AppQueryRequest{Channel: strPtr(`stable`)}, want: []string{`armonly`, `multi`}},
		{name: "按开发版筛选", query: &storedata.AppQueryRequest{Channel: strPtr(`dev`)}, want: []string{`devonly`}},
		{name: "按 amd64 筛选（不限架构的应用同样命中）", query: &storedata.AppQueryRequest{Arch: strPtr(`amd64`)}, want: []string{`devonly`, `multi`}},
		{name: "按 arm 筛选（不应命中 arm64）", query: &storedata.AppQueryRequest{Arch: strPtr(`arm`)}, want: []string{`devonly`}},
		{name: "按 arm64 筛选", query: &storedata.AppQueryRequest{Arch: strPtr(`arm64`)}, want: []string{`armonly`, `devonly`, `multi`}},
		{name: "渠道与架构组合筛选", query: &storedata.AppQueryRequest{Channel: strPtr(`stable`), Arch: strPtr(`amd64`)}, want: []string{`multi`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := idents(c.query)
			if len(got) != len(c.want) {
				t.Fatalf("命中数量不符: got %v want %v", got, c.want)
			}
			for i, ident := range c.want {
				if strings.Compare(got[i], ident) != 0 {
					t.Fatalf("命中应用不符: got %v want %v", got, c.want)
				}
			}
		})
	}
}

// TestAppQueryNormalizeCategory 前端分类参数（cate）映射到 Category
func TestAppQueryNormalizeCategory(t *testing.T) {
	query := &storedata.AppQueryRequest{Category2: `数据库`}
	query.Normalize()
	if query.Category == nil || strings.Compare(*query.Category, `数据库`) != 0 {
		t.Fatalf("分类参数未映射: %+v", query.Category)
	}
	explicit := `缓存`
	kept := &storedata.AppQueryRequest{Category: &explicit, Category2: `数据库`}
	kept.Normalize()
	if kept.Category == nil || strings.Compare(*kept.Category, explicit) != 0 {
		t.Fatalf("显式分类不应被覆盖: %+v", kept.Category)
	}
}

func strPtr(value string) *string { return &value }

// TestStoreAppKeywordCoversAuthorPublisher 关键字 SQL 预筛必须覆盖作者 / 发布者 /
// 分类，否则服务层 MatchesKeyword 永远收不到这些行。
func TestStoreAppKeywordCoversAuthorPublisher(t *testing.T) {
	newTestEnv(t)
	repo := New()
	apps := []*storedata.App{
		{Ident: `authorkw`, Name: `Author Match`, RepoKey: `local`, Category: `工具`, Author: `Alice`},
		{Ident: `pubkw`, Name: `Publisher Match`, RepoKey: `local`, Category: `工具`, Publisher: `Acme`},
		{Ident: `catekw`, Name: `Category Match`, RepoKey: `local`, Category: `observability`},
	}
	for _, app := range apps {
		if err := repo.Upsert(app); err != nil {
			t.Fatalf("Upsert 失败: %v", err)
		}
	}

	cases := []struct {
		name    string
		keyword string
		want    string
	}{
		{name: "作者", keyword: `alice`, want: `authorkw`},
		{name: "发布者", keyword: `acme`, want: `pubkw`},
		{name: "分类", keyword: `observ`, want: `catekw`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rows, err := repo.List(&storedata.AppQueryRequest{Keyword: c.keyword})
			if err != nil {
				t.Fatalf("查询失败: %v", err)
			}
			if len(rows) != 1 || strings.Compare(rows[0].Ident, c.want) != 0 {
				t.Fatalf("命中异常: got %v want %s", rows, c.want)
			}
		})
	}
}
