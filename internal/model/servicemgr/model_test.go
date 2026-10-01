package servicemgr

import (
	"testing"
)

// model_test.go 领域结构体方法测试：操作白名单、路径白名单、目录归属判定。

func TestValidAction(t *testing.T) {
	e := &Entry{}
	for _, action := range []string{`start`, `stop`, `restart`, `reload`, `enable`, `disable`} {
		if !e.ValidAction(action) {
			t.Errorf("操作 %q 应受支持", action)
		}
	}
	for _, action := range []string{``, `reboot`, `kill`, `START`, `start `} {
		if e.ValidAction(action) {
			t.Errorf("操作 %q 不应受支持（大小写敏感、不自动裁剪）", action)
		}
	}
}

func TestAllowsPathExactConfigFile(t *testing.T) {
	e := &Entry{ConfigFiles: []ConfigFileSpec{
		{Path: `/etc/nginx/nginx.conf`},
	}}
	if !e.AllowsPath(`/etc/nginx/nginx.conf`) {
		t.Fatal("主配置文件本身应在白名单内")
	}
	if e.AllowsPath(`/etc/nginx/nginx.conf.bak`) {
		t.Fatal("主配置的相邻文件不应在白名单内")
	}
	if e.AllowsPath(``) {
		t.Fatal("空路径不应在白名单内")
	}
}

func TestAllowsPathGlob(t *testing.T) {
	e := &Entry{ConfigFiles: []ConfigFileSpec{
		{Path: `/usr/lib/postgresql/*/bin/postgres`},
	}}
	if !e.AllowsPath(`/usr/lib/postgresql/16/bin/postgres`) {
		t.Fatal("通配主配置应命中多版本路径")
	}
	if e.AllowsPath(`/usr/lib/postgresql/16/bin/psql`) {
		t.Fatal("通配不应命中其它文件名")
	}
}

func TestAllowsPathSiteDirs(t *testing.T) {
	e := &Entry{SiteDirs: []string{`/etc/nginx/conf.d`}}
	if !e.AllowsPath(`/etc/nginx/conf.d/site.conf`) {
		t.Fatal("站点目录内文件应在白名单内")
	}
	if e.AllowsPath(`/etc/nginx/conf.d-x/evil.conf`) {
		t.Fatal("目录前缀相同但非同一目录不应放行")
	}
	if e.AllowsPath(`/etc/nginx/conf.d/../secrets`) {
		t.Fatal("路径穿越不应放行")
	}
}

func TestPathWithinMount(t *testing.T) {
	cases := []struct {
		path, base string
		want       bool
	}{
		{`/etc/nginx`, `/etc/nginx`, true},
		{`/etc/nginx/`, `/etc/nginx`, true}, // 尾部斜杠归一
		{`/etc/nginx`, `/etc/nginx/`, true}, // base 尾部斜杠归一
		{`/etc/nginx/x.conf`, `/etc/nginx`, true},
		{`/etc/nginxx`, `/etc/nginx`, false}, // 前缀相同但非目录边界
		{`/etc`, `/etc/nginx`, false},        // 父目录不算
		{`/`, `/`, true},
		{``, `/etc`, false},
	}
	for _, tc := range cases {
		if got := PathWithinMount(tc.path, tc.base); got != tc.want {
			t.Errorf("PathWithinMount(%q,%q) = %v, want %v", tc.path, tc.base, got, tc.want)
		}
	}
}
