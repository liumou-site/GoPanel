package configsync

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	configpathdata "cnb.cool/liumou178/GoPanel/internal/model/configpath"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configpath"
)

func TestKind(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		query string
		want  string
	}{
		{"", ""},
		{"?kind=nginx", "nginx"},
		{"?type=caddy", "caddy"},
		{"?kind=nginx&type=caddy", "nginx"}, // kind 优先
		{"?kind=all", "all"},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+tc.query, nil)
		if got := kind(c); strings.Compare(got, tc.want) != 0 {
			t.Errorf("kind(%q) = %q，期望 %q", tc.query, got, tc.want)
		}
	}
}

func TestScanDirs(t *testing.T) {
	paths := configpathdata.Paths{
		Nginx:     configpathdata.ServicePaths{ConfigDir: "/etc/nginx"},
		OpenResty: configpathdata.ServicePaths{ConfigDir: "/etc/openresty"},
		Caddy:     configpathdata.ServicePaths{ConfigDir: "/etc/caddy"},
	}
	all := scanDirs("", paths)
	if len(all) != 3 || strings.Compare(all[configpath.ServerKindNginx], "/etc/nginx") != 0 {
		t.Fatalf("未指定 kind 应返回全部三类目录: %v", all)
	}

	cases := []struct {
		kind     string
		wantOnly string
	}{
		{configpath.ServerKindNginx, "/etc/nginx"},
		{configpath.ServerKindOpenResty, "/etc/openresty"},
		{configpath.ServerKindCaddy, "/etc/caddy"},
	}
	for _, tc := range cases {
		got := scanDirs(tc.kind, paths)
		if len(got) != 1 || strings.Compare(got[tc.kind], tc.wantOnly) != 0 {
			t.Errorf("scanDirs(%q) = %v，期望仅 %q=%q", tc.kind, got, tc.kind, tc.wantOnly)
		}
	}
}
