// model_test.go 文件管理领域模型的纯函数测试。
package file

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestSafeJoinRootSlash(t *testing.T) {
	// 根目录为 "/"（二进制宿主机安装的默认值）：必须能访问任意目录，
	// 不得因 TrimRight 把 "/" 置空而报「根目录未配置」，也不得误判越界。
	root := `/`
	if got, err := SafeJoin(root, `etc`); err != nil || filepath.ToSlash(got) != `/etc` {
		t.Fatalf(`SafeJoin("/", "etc") = %q, %v; want "/etc", nil`, got, err)
	}
	if got, err := SafeJoin(root, ``); err != nil || filepath.ToSlash(got) != `/` {
		t.Fatalf(`SafeJoin("/", "") = %q, %v; want "/", nil`, got, err)
	}
	if got, err := SafeJoin(root, `var/log/nginx/`); err != nil || filepath.ToSlash(got) != `/var/log/nginx` {
		t.Fatalf(`SafeJoin("/", "var/log/nginx/") = %q, %v; want "/var/log/nginx", nil`, got, err)
	}
	// 根目录即整个文件系统：../ 逃逸后仍在根之内，应放行
	if got, err := SafeJoin(root, `../usr/bin`); err != nil || filepath.ToSlash(got) != `/usr/bin` {
		t.Fatalf(`SafeJoin("/", "../usr/bin") = %q, %v; want "/usr/bin", nil`, got, err)
	}
}

func TestSafeJoinTrailingSlashRoot(t *testing.T) {
	// 带尾斜杠的收窄根目录：归一化后行为一致
	if got, err := SafeJoin(`/srv/www/`, `site`); err != nil || filepath.ToSlash(got) != `/srv/www/site` {
		t.Fatalf(`SafeJoin("/srv/www/", "site") = %q, %v; want "/srv/www/site", nil`, got, err)
	}
	// 根目录本身
	if got, err := SafeJoin(`/srv/www/`, ``); err != nil || filepath.ToSlash(got) != `/srv/www` {
		t.Fatalf(`SafeJoin("/srv/www/", "") = %q, %v; want "/srv/www", nil`, got, err)
	}
}

func TestSafeJoinEscapeRejected(t *testing.T) {
	cases := []struct {
		root string
		sub  string
	}{
		{`/srv/www`, `../etc`},
		{`/srv/www`, `site/../../etc/passwd`},
		{`/srv/www`, `..`},
		{`/srv/www`, `../`},
	}
	for _, c := range cases {
		if got, err := SafeJoin(c.root, c.sub); err == nil {
			t.Fatalf(`SafeJoin(%q, %q) 应拒绝越界，实际 %q`, c.root, c.sub, got)
		}
	}
}

func TestSafeJoinWindowsDriveRoot(t *testing.T) {
	// Windows 盘符根（开发机场景）：C:/ 归一化后仍能正确拼接
	if runtime.GOOS != `windows` {
		t.Skip(`Windows 盘符根仅在 Windows 上有意义`)
	}
	if got, err := SafeJoin(`C:\`, `Users`); err != nil || filepath.ToSlash(got) != `C:/Users` {
		t.Fatalf(`SafeJoin("C:\\", "Users") = %q, %v; want "C:/Users", nil`, got, err)
	}
}
