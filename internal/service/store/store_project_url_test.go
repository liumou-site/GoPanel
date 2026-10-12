package service

import (
	"testing"

	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"
)

// TestProjectURL 覆盖项目地址的优先级回退：
// repository → homepage → 描述文件所在仓库主页 → 描述文件地址 → 仓库源地址
func TestProjectURL(t *testing.T) {
	repo := &storedata.Repo{URL: `https://cnb.cool/example/store`}
	cases := []struct {
		name string
		app  *storedata.App
		repo *storedata.Repo
		want string
	}{
		{
			name: `优先取 repository`,
			app: &storedata.App{
				Repository: ` https://github.com/owner/repo `,
				Homepage:   `https://example.com`,
			},
			repo: repo,
			want: `https://github.com/owner/repo`,
		},
		{
			name: `无 repository 时取 homepage`,
			app:  &storedata.App{Homepage: `https://www.mysql.com`},
			repo: repo,
			want: `https://www.mysql.com`,
		},
		{
			name: `两者皆空时取自注册地址换算的仓库主页`,
			app:  &storedata.App{LastAppURL: `https://cnb.cool/example/app/-/git/raw/master/GoPanel.toml`},
			repo: repo,
			want: `https://cnb.cool/example/app`,
		},
		{
			name: `自注册地址形如非标准 raw 时原样返回`,
			app:  &storedata.App{LastAppURL: `https://example.com/downloads/app.toml`},
			repo: repo,
			want: `https://example.com/downloads/app.toml`,
		},
		{
			name: `描述文件为相对路径时拼出仓库内绝对地址`,
			app:  &storedata.App{File: `apps/mysql/app.toml`},
			repo: repo,
			want: `https://cnb.cool/example/store/-/git/raw/main/apps/mysql/app.toml`,
		},
		{
			name: `相对路径但仓库源为本地目录时回退仓库源`,
			app:  &storedata.App{File: `apps/mysql/app.toml`},
			repo: &storedata.Repo{URL: `/data/mystore`},
			want: `/data/mystore`,
		},
		{
			name: `自注册地址为相对路径时回退仓库源`,
			app:  &storedata.App{LastAppURL: `apps/mysql/app.toml`},
			repo: repo,
			want: `https://cnb.cool/example/store`,
		},
		{
			name: `仓库源填写了 index.toml 时拼装不重复`,
			app:  &storedata.App{File: `apps/redis.toml`},
			repo: &storedata.Repo{URL: `https://cnb.cool/example/store/index.toml`, Branch: `master`},
			want: `https://cnb.cool/example/store/-/git/raw/master/apps/redis.toml`,
		},
		{
			name: `应用为空时取仓库源地址`,
			app:  nil,
			repo: repo,
			want: `https://cnb.cool/example/store`,
		},
		{
			name: `应用与仓库源都为空时返回空串`,
			app:  &storedata.App{},
			repo: nil,
			want: ``,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ProjectURL(c.app, c.repo); got != c.want {
				t.Fatalf(`ProjectURL() = %q, want %q`, got, c.want)
			}
		})
	}
}

// TestStoreRepoHomeFromURL 覆盖仓库主页换算的边界（认不出形态时不得乱猜）
func TestStoreRepoHomeFromURL(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{`https://cnb.cool/owner/repo/-/git/raw/main/GoPanel.toml`, `https://cnb.cool/owner/repo`},
		{`https://cnb.cool/owner/sub/repo/-/git/raw/master/apps/app.toml`, `https://cnb.cool/owner/sub/repo`},
		{`https://cnb.cool/owner/repo/-/git/raw/main`, ``},
		{`https://example.com/app.toml`, ``},
		{`/data/mystore/app.toml`, ``},
		{``, ``},
	}
	for _, c := range cases {
		if got := storeRepoHomeFromURL(c.raw); got != c.want {
			t.Fatalf(`storeRepoHomeFromURL(%q) = %q, want %q`, c.raw, got, c.want)
		}
	}
}

// TestProjectAuthor 覆盖作者 / 团队名称的取值与空白裁剪
func TestProjectAuthor(t *testing.T) {
	if got := ProjectAuthor(&storedata.App{Author: `  CNB Team  `}); got != `CNB Team` {
		t.Fatalf(`ProjectAuthor() = %q, want %q`, got, `CNB Team`)
	}
	if got := ProjectAuthor(&storedata.App{}); got != `` {
		t.Fatalf(`ProjectAuthor() = %q, want 空串`, got)
	}
	if got := ProjectAuthor(nil); got != `` {
		t.Fatalf(`ProjectAuthor(nil) = %q, want 空串`, got)
	}
}

// TestProjectAuthorURL 覆盖作者主页的取值与「不与项目地址重复」规则
func TestProjectAuthorURL(t *testing.T) {
	repo := &storedata.Repo{URL: `https://cnb.cool/example/store`}
	cases := []struct {
		name string
		app  *storedata.App
		repo *storedata.Repo
		want string
	}{
		{
			name: `优先取 app.toml 的 author_url`,
			app: &storedata.App{
				AuthorURL:  ` https://github.com/owner `,
				Repository: `https://github.com/owner/repo`,
			},
			repo: repo,
			want: `https://github.com/owner`,
		},
		{
			name: `缺省且与项目地址同源时去重（不重复给同一链接）`,
			app: &storedata.App{
				LastAppURL: `https://cnb.cool/example/app/-/git/raw/master/GoPanel.toml`,
			},
			repo: repo,
			want: ``,
		},
		{
			name: `自注册仓库主页与项目地址不同时（项目地址取 homepage）给出仓库主页`,
			app: &storedata.App{
				Homepage:   `https://app.example.com`,
				LastAppURL: `https://cnb.cool/example/app/-/git/raw/master/GoPanel.toml`,
			},
			repo: repo,
			want: `https://cnb.cool/example/app`,
		},
		{
			name: `与项目地址相同时不重复给出`,
			app: &storedata.App{
				Repository: `https://cnb.cool/example/app`,
				LastAppURL: `https://cnb.cool/example/app/-/git/raw/master/GoPanel.toml`,
			},
			repo: repo,
			want: ``,
		},
		{
			name: `author_url 与项目地址相同也去重`,
			app: &storedata.App{
				AuthorURL:  `https://cnb.cool/example/app`,
				Repository: `https://cnb.cool/example/app`,
			},
			repo: repo,
			want: ``,
		},
		{
			name: `认不出作者主页时返回空串`,
			app:  &storedata.App{Author: `无名氏`},
			repo: repo,
			want: ``,
		},
		{
			name: `应用为空时返回空串`,
			app:  nil,
			repo: repo,
			want: ``,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ProjectAuthorURL(c.app, c.repo); got != c.want {
				t.Fatalf(`ProjectAuthorURL() = %q, want %q`, got, c.want)
			}
		})
	}
}
