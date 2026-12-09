package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestSortViewsByUpdated 更新时间倒序；同刻按名称升序（忽略大小写）；名称同按标识升序。
func TestSortViewsByUpdated(t *testing.T) {
	views := []*StoreAppView{
		{App: &storedata.App{Ident: `b-app`, Name: `Beta`, UpdatedAt: 100}},
		{App: &storedata.App{Ident: `a-app`, Name: `Gamma2`, UpdatedAt: 300}},
		{App: &storedata.App{Ident: `c-app`, Name: `Gamma`, UpdatedAt: 200}},
		{App: &storedata.App{Ident: `d-app`, Name: `alpha`, UpdatedAt: 300}},
		{App: &storedata.App{Ident: `e-app`, Name: `Alpha`, UpdatedAt: 300}},
	}
	sortViewsByUpdated(views)
	// 同为 300：`Alpha`(e) 与 `alpha`(d) 大小写忽略后相等，同字母按原串 `Alpha` < `alpha`，
	// 再往后是 `Gamma2`(a)——证明后两级键确实参与比较。
	want := []string{`e-app`, `d-app`, `a-app`, `c-app`, `b-app`}
	for i, ident := range want {
		if strings.Compare(views[i].Ident, ident) != 0 {
			t.Fatalf(`第 %d 位应为 %s，实际 %s（整体顺序 %v）`, i, ident, views[i].Ident, identsOf(views))
		}
	}
}

// TestSortViewsByUpdatedEmpty 空列表与单元素不 panic。
func TestSortViewsByUpdatedEmpty(t *testing.T) {
	sortViewsByUpdated(nil)
	single := []*StoreAppView{{App: &storedata.App{Ident: `only`}}}
	sortViewsByUpdated(single)
	if len(single) != 1 || strings.Compare(single[0].Ident, `only`) != 0 {
		t.Fatalf(`单元素列表被改动: %v`, identsOf(single))
	}
}

// TestSortMode 排序参数规范化：大小写/空白不敏感，非法值回落默认（空串）。
func TestSortMode(t *testing.T) {
	cases := map[string]string{
		`updated`:      storedata.StoreSortUpdated,
		` Updated `:    storedata.StoreSortUpdated,
		`UPDATED`:      storedata.StoreSortUpdated,
		`installs`:     storedata.StoreSortInstalls,
		`INSTALLS`:     storedata.StoreSortInstalls,
		``:             ``,
		`  `:           ``,
		`name`:         `name`,
		`updated_desc`: `updated_desc`,
	}
	for raw, want := range cases {
		if got := sortMode(raw); strings.Compare(got, want) != 0 {
			t.Fatalf(`sortMode(%q) = %q，期望 %q`, raw, got, want)
		}
	}
}

// identsOf 取出视图标识序列，供失败信息展示实际顺序。
func identsOf(views []*StoreAppView) []string {
	out := make([]string, 0, len(views))
	for _, view := range views {
		if view == nil || view.App == nil {
			out = append(out, `<nil>`)
			continue
		}
		out = append(out, view.Ident)
	}
	return out
}
