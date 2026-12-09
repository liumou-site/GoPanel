package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// view 构造一条已安装记录视图（只看筛选/排序用得到的字段）
func view(p storedata.InstalledViewParams) *storedata.InstalledView {
	return &storedata.InstalledView{
		Id: p.ID, Ident: p.Name, AppName: p.Name, InstalledAt: p.InstalledAt,
		Upgradable: p.Upgradable, RunState: p.RunState,
	}
}

func viewNames(views []*storedata.InstalledView) []string {
	out := make([]string, 0, len(views))
	for _, v := range views {
		out = append(out, v.AppName)
	}
	return out
}

func assertNames(t *testing.T, got []*storedata.InstalledView, want ...string) {
	t.Helper()
	names := viewNames(got)
	if len(names) != len(want) {
		t.Fatalf("数量不符: got=%v want=%v", names, want)
	}
	for i := range want {
		if strings.Compare(names[i], want[i]) != 0 {
			t.Fatalf("顺序不符: got=%v want=%v", names, want)
		}
	}
}

func TestInstalledRunStateFilter(t *testing.T) {
	views := []*storedata.InstalledView{
		view(storedata.InstalledViewParams{
			ID: 1, Name: "a", InstalledAt: 10,
			Upgradable: false, RunState: `running`,
		}),
		view(storedata.InstalledViewParams{
			ID: 2, Name: "b", InstalledAt: 20,
			Upgradable: false, RunState: `starting`,
		}),
		view(storedata.InstalledViewParams{
			ID: 3, Name: "c", InstalledAt: 30,
			Upgradable: false, RunState: `unhealthy`,
		}),
		view(storedata.InstalledViewParams{
			ID: 4, Name: "d", InstalledAt: 40,
			Upgradable: false, RunState: `stopped`,
		}),
		view(storedata.InstalledViewParams{
			ID: 5, Name: "e", InstalledAt: 50,
			Upgradable: false, RunState: `missing`,
		}),
		view(storedata.InstalledViewParams{
			ID: 6, Name: "f", InstalledAt: 60,
			Upgradable: false, RunState: ``,
		}),
	}
	running := `running`
	got := filterInstalledView(views, &storedata.InstalledQueryRequest{RunState: &running})
	// starting / unhealthy 语义上是「有容器在跑但还没好」，归入运行中，否则永远筛不到
	assertNames(t, got, "a", "b", "c")

	stopped := `stopped`
	assertNames(t, filterInstalledView(views, &storedata.InstalledQueryRequest{RunState: &stopped}), "d")

	unknown := `unknown`
	// 空状态（老记录未探测）按 unknown 归类
	assertNames(t, filterInstalledView(views, &storedata.InstalledQueryRequest{RunState: &unknown}), "f")

	// 认不出的状态名不该把列表清空
	bogus := `whatever`
	assertNames(t, filterInstalledView(views, &storedata.InstalledQueryRequest{RunState: &bogus}),
		"a", "b", "c", "d", "e", "f")
}

func TestInstalledUpgradableFilter(t *testing.T) {
	views := []*storedata.InstalledView{
		view(storedata.InstalledViewParams{
			ID: 1, Name: "a", InstalledAt: 10,
			Upgradable: false, RunState: `running`,
		}),
		view(storedata.InstalledViewParams{
			ID: 2, Name: "b", InstalledAt: 20,
			Upgradable: true, RunState: `running`,
		}),
	}
	yes := true
	assertNames(t, filterInstalledView(views, &storedata.InstalledQueryRequest{Upgradable: &yes}), "b")
	// false = 显式不筛（返回全部），不是「仅不可升级」
	no := false
	assertNames(t, filterInstalledView(views, &storedata.InstalledQueryRequest{Upgradable: &no}), "a", "b")
	// nil 同样不过滤
	assertNames(t, filterInstalledView(views, &storedata.InstalledQueryRequest{}), "a", "b")
}

func TestSortInstalledViews(t *testing.T) {
	views := []*storedata.InstalledView{
		view(storedata.InstalledViewParams{
			ID: 3, Name: "Zeta", InstalledAt: 100,
			Upgradable: false, RunState: `running`,
		}),
		view(storedata.InstalledViewParams{
			ID: 1, Name: "alpha", InstalledAt: 300,
			Upgradable: true, RunState: `running`,
		}),
		view(storedata.InstalledViewParams{
			ID: 2, Name: "Beta", InstalledAt: 200,
			Upgradable: false, RunState: `stopped`,
		}),
	}

	// 名称升序（忽略大小写）
	sortInstalledViews(views, storedata.StoreInstalledSortName)
	assertNames(t, views, "alpha", "Beta", "Zeta")

	// 安装时间倒序（空串 = 默认 = installed）
	sortInstalledViews(views, ``)
	assertNames(t, views, "alpha", "Beta", "Zeta")
	sortInstalledViews(views, storedata.StoreInstalledSortInstalled)
	assertNames(t, views, "alpha", "Beta", "Zeta")

	// 可升级优先，组内仍按安装时间倒序
	sortInstalledViews(views, storedata.StoreInstalledSortUpgraded)
	first := views[0].AppName
	if strings.Compare(first, "alpha") != 0 {
		t.Fatalf("可升级应用应排最前，实际 %s", first)
	}
}

// 同刻 / 同名时排序必须确定：否则翻页会漏显或重复
func TestSortInstalledViewsStableKeys(t *testing.T) {
	views := []*storedata.InstalledView{
		{Id: 1, Ident: "b", AppName: "Same", InstalledAt: 100},
		{Id: 2, Ident: "a", AppName: "Same", InstalledAt: 100},
		{Id: 3, Ident: "c", AppName: "", InstalledAt: 100},
	}
	sortInstalledViews(views, storedata.StoreInstalledSortName)
	// 空名回退标识 c；同名 Same 之间按标识 a → b
	assertNames(t, views, "", "Same", "Same")
	if strings.Compare(views[1].Ident, "a") != 0 || strings.Compare(views[2].Ident, "b") != 0 {
		t.Fatalf("同名排序不确定: %s %s", views[1].Ident, views[2].Ident)
	}

	views = []*storedata.InstalledView{
		{Id: 1, Ident: "x", InstalledAt: 100},
		{Id: 2, Ident: "y", InstalledAt: 100},
	}
	sortInstalledViews(views, ``)
	// 同刻按名称升序 → x 在 y 前
	if strings.Compare(views[0].Ident, "x") != 0 || strings.Compare(views[1].Ident, "y") != 0 {
		t.Fatalf("同刻排序不确定: %s %s", views[0].Ident, views[1].Ident)
	}
}

func TestPageInstalledViews(t *testing.T) {
	views := []*storedata.InstalledView{
		view(storedata.InstalledViewParams{
			ID: 1, Name: "a", InstalledAt: 10,
			Upgradable: false, RunState: `running`,
		}),
		view(storedata.InstalledViewParams{
			ID: 2, Name: "b", InstalledAt: 20,
			Upgradable: false, RunState: `running`,
		}),
		view(storedata.InstalledViewParams{
			ID: 3, Name: "c", InstalledAt: 30,
			Upgradable: false, RunState: `running`,
		}),
	}
	assertNames(t, pageInstalledViews(views, 1, 2), "a", "b")
	assertNames(t, pageInstalledViews(views, 2, 2), "c")
	// 越界返回空切片而不是 panic，也不能返回 nil（前端拿 null 会当成异常）
	if got := pageInstalledViews(views, 9, 2); got == nil || len(got) != 0 {
		t.Fatalf("越界应返回空切片: %v", got)
	}
	// page / size 非法值按默认处理
	assertNames(t, pageInstalledViews(views, 0, 0), "a", "b", "c")
}

func TestInstalledQueryNormalize(t *testing.T) {
	blank := `   `
	cat := ` 数据库 `
	q := &storedata.InstalledQueryRequest{
		Page: 0, Size: 0,
		Keyword:  `  mysql `,
		Sort:     `  NAME `,
		Category: &cat,
		Type:     &blank,
	}
	q.Normalize()
	if q.Page != 1 || q.Size != 20 {
		t.Fatalf("分页规范化异常: %d/%d", q.Page, q.Size)
	}
	if strings.Compare(q.Keyword, "mysql") != 0 || strings.Compare(q.Sort, storedata.StoreInstalledSortName) != 0 {
		t.Fatalf("关键字/排序规范化异常: %q %q", q.Keyword, q.Sort)
	}
	if q.Category == nil || strings.Compare(*q.Category, "数据库") != 0 {
		t.Fatalf("分类应去空白: %v", q.Category)
	}
	// 空白的筛选项归一为 nil，避免退化成 `col = ''` 的空筛选
	if q.Type != nil {
		t.Fatalf("空白类型应为 nil: %v", *q.Type)
	}
}
