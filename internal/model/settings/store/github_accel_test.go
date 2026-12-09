package store

import (
	"reflect"
	"strings"
	"testing"
)

func TestDefaultGithubAccelSettingsCopiesMirrors(t *testing.T) {
	cfg := DefaultGithubAccelSettings()
	if !cfg.Enabled || strings.Compare(cfg.MirrorAPIURL, DefaultMirrorAPIURL) != 0 {
		t.Fatalf(`默认开关或节点接口错误: %+v`, cfg)
	}
	if cfg.ProbeIntervalMinutes != DefaultProbeIntervalMinutes ||
		cfg.DownloadTimeoutSeconds != DefaultDownloadTimeoutSeconds {
		t.Fatalf(`默认间隔或超时错误: %+v`, cfg)
	}
	if cfg.UpdatedAt != 0 || cfg.RaceDownload {
		t.Fatalf(`默认时间戳或竞速开关错误: %+v`, cfg)
	}

	cfg.Mirrors[0] = `https://mutated.example/`
	if strings.Compare(DefaultGithubAccelMirrors[0], `https://mutated.example/`) == 0 {
		t.Fatal(`默认镜像切片被调用方改写，后续请求会串数据`)
	}
}

func TestNormalizeGithubAccelSettings(t *testing.T) {
	NormalizeGithubAccelSettings(nil)

	cfg := &GithubAccelSettings{
		MirrorAPIURL:           `http://insecure.example/api`,
		Mirrors:                []string{`https://a.example/`, `https://a.example`, `http://b.example/`, `https://c.example/path`},
		ProbeIntervalMinutes:   -1,
		DownloadTimeoutSeconds: 5,
	}
	NormalizeGithubAccelSettings(cfg)
	if strings.Compare(cfg.MirrorAPIURL, DefaultMirrorAPIURL) != 0 {
		t.Fatalf(`非法节点接口应回退默认: %q`, cfg.MirrorAPIURL)
	}
	if want := []string{`https://a.example/`}; !reflect.DeepEqual(cfg.Mirrors, want) {
		t.Fatalf(`镜像应去重并剔除非法项，实际 %#v`, cfg.Mirrors)
	}
	if cfg.ProbeIntervalMinutes != DefaultProbeIntervalMinutes {
		t.Fatalf(`分钟间隔应回退默认: %d`, cfg.ProbeIntervalMinutes)
	}
	if cfg.DownloadTimeoutSeconds != DefaultDownloadTimeoutSeconds {
		t.Fatalf(`下载超时应回退默认: %d`, cfg.DownloadTimeoutSeconds)
	}

	valid := &GithubAccelSettings{
		MirrorAPIURL:           ``,
		Mirrors:                []string{`https://valid.example/`},
		ProbeIntervalMinutes:   30,
		DownloadTimeoutSeconds: 600,
	}
	NormalizeGithubAccelSettings(valid)
	if strings.Compare(valid.MirrorAPIURL, ``) != 0 {
		t.Fatalf(`显式清空节点接口应保留为空: %q`, valid.MirrorAPIURL)
	}
	if !reflect.DeepEqual(valid.Mirrors, []string{`https://valid.example/`}) {
		t.Fatalf(`合法镜像不应被改写: %#v`, valid.Mirrors)
	}
}

func TestNormalizeMirrorAPIURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: `空串表示关闭动态节点`, raw: `  `, want: ``},
		{name: `合法 https`, raw: ` https://api.example/list `, want: `https://api.example/list`},
		{name: `拒绝 http`, raw: `http://api.example/list`, want: DefaultMirrorAPIURL},
		{name: `拒绝凭据`, raw: `https://user:pass@api.example/list`, want: DefaultMirrorAPIURL},
		{name: `拒绝查询串`, raw: `https://api.example/list?debug=1`, want: DefaultMirrorAPIURL},
		{name: `拒绝片段`, raw: `https://api.example/list#frag`, want: DefaultMirrorAPIURL},
		{name: `无法解析`, raw: `://bad`, want: DefaultMirrorAPIURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeMirrorAPIURL(tt.raw); strings.Compare(got, tt.want) != 0 {
				t.Fatalf(`NormalizeMirrorAPIURL(%q)=%q，期望 %q`, tt.raw, got, tt.want)
			}
		})
	}
}

func TestNormalizeMirrorPrefixes(t *testing.T) {
	if got := NormalizeMirrorPrefixes(nil); !reflect.DeepEqual(got, DefaultGithubAccelMirrors) {
		t.Fatalf(`空列表应回退内置镜像: %#v`, got)
	}

	items := make([]string, 0, MaxGithubAccelMirrors+2)
	for i := 0; i < MaxGithubAccelMirrors+2; i++ {
		items = append(items, `https://mirror`+string(rune('a'+i))+`.example/`)
	}
	if got := NormalizeMirrorPrefixes(items); len(got) != MaxGithubAccelMirrors {
		t.Fatalf(`镜像数量应截断到 %d，实际 %d`, MaxGithubAccelMirrors, len(got))
	}
}

func TestNormalizeMirrorPrefix(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		want   string
		wantOK bool
	}{
		{name: `空值`, raw: ` `, want: ``, wantOK: false},
		{name: `根路径规范化`, raw: `https://gh.example/`, want: `https://gh.example/`, wantOK: true},
		{name: `无路径规范化`, raw: `https://gh.example`, want: `https://gh.example/`, wantOK: true},
		{name: `带端口保留`, raw: `https://gh.example:8443/`, want: `https://gh.example:8443/`, wantOK: true},
		{name: `拒绝 http`, raw: `http://gh.example/`, want: ``, wantOK: false},
		{name: `拒绝凭据`, raw: `https://user@gh.example/`, want: ``, wantOK: false},
		{name: `拒绝子路径`, raw: `https://gh.example/proxy/`, want: ``, wantOK: false},
		{name: `拒绝查询串`, raw: `https://gh.example/?a=1`, want: ``, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NormalizeMirrorPrefix(tt.raw)
			if strings.Compare(got, tt.want) != 0 || ok != tt.wantOK {
				t.Fatalf(`NormalizeMirrorPrefix(%q)=(%q,%v)，期望 (%q,%v)`, tt.raw, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
