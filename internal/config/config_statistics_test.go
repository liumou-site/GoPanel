// config_statistics_test.go 安装统计配置：默认值与校验口径。
package config

import (
	"strings"
	"testing"
)

// TestStatisticsDefaults 统计配置默认值：数据共享开、统计端关、官方上报地址、独立端口。
func TestStatisticsDefaults(t *testing.T) {
	cfg := &Config{}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("默认配置校验失败: %v", err)
	}
	// Validate 只补端口的硬性值；share 的默认 true 由 viper SetDefault 提供，
	// 这里确认「未配置时端口回退默认、不与面板端口冲突」这条不变量。
	if cfg.Statistics.Port != DefaultStatisticsPort {
		t.Fatalf("统计端端口默认应为 %d，实际 %d", DefaultStatisticsPort, cfg.Statistics.Port)
	}
}

// TestStatisticsRemoteURLValidation 上报地址必须是 http(s) 且带主机名。
func TestStatisticsRemoteURLValidation(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{`https://statistics.gopanel.liumou.site/`, `https://statistics.gopanel.liumou.site`},
		{`http://127.0.0.1:12396`, `http://127.0.0.1:12396`},
		{``, ``},
	}
	for _, c := range cases {
		cfg := &Config{Statistics: Statistics{RemoteURL: c.url}}
		if err := cfg.Validate(); err != nil {
			t.Fatalf("地址 %q 应通过校验: %v", c.url, err)
		}
		if strings.Compare(cfg.Statistics.RemoteURL, c.want) != 0 {
			t.Fatalf("地址 %q 规范化后应为 %q，实际 %q", c.url, c.want, cfg.Statistics.RemoteURL)
		}
	}
	for _, bad := range []string{`ftp://x.example.com`, `statistics.example.com`, `https://`} {
		cfg := &Config{Statistics: Statistics{RemoteURL: bad}}
		if err := cfg.Validate(); err == nil {
			t.Fatalf("地址 %q 应被判为非法", bad)
		}
	}
}

// TestStatisticsPortConflict 统计端端口不能与面板端口相同。
func TestStatisticsPortConflict(t *testing.T) {
	cfg := &Config{Server: Server{Port: 12395}, Statistics: Statistics{Port: 12395}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("端口冲突应返回错误")
	}
}

// TestStatisticsRepoDefaults 仓库配置缺省回落官方仓库，显式配置去空白后保留。
func TestStatisticsRepoDefaults(t *testing.T) {
	cfg := &Config{}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("默认配置校验失败: %v", err)
	}
	if strings.Compare(cfg.Statistics.CNBRepo, DefaultCNBRepo) != 0 || strings.Compare(cfg.Statistics.GitHubRepo, DefaultGitHubRepo) != 0 {
		t.Fatalf("仓库默认值异常: %+v", cfg.Statistics)
	}
	custom := &Config{Statistics: Statistics{CNBRepo: `  owner/cnb  `, GitHubRepo: ` owner/gh `}}
	if err := custom.Validate(); err != nil {
		t.Fatalf("自定义仓库校验失败: %v", err)
	}
	if strings.Compare(custom.Statistics.CNBRepo, `owner/cnb`) != 0 || strings.Compare(custom.Statistics.GitHubRepo, `owner/gh`) != 0 {
		t.Fatalf("自定义仓库应去空白保留: %+v", custom.Statistics)
	}
}
