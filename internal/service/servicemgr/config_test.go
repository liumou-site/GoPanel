package servicemgr

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// config_test.go 配置读取白名单与探测测试（容器列表经注入点模拟）。

// withTempEntry 向清单注册临时条目并注册清理恢复（测试串行执行，无并发冲突）。
func withTempEntry(t *testing.T, entry *servicemgrdata.Entry) {
	t.Helper()
	catalog = append(catalog, entry)
	t.Cleanup(func() {
		catalog = catalog[:len(catalog)-1]
	})
}

// tempEntry 生成指向临时目录的条目：主配置 + 站点目录。
func tempEntry(t *testing.T) (*servicemgrdata.Entry, string) {
	t.Helper()
	dir := t.TempDir()
	mainConf := filepath.Join(dir, `main.conf`)
	if err := os.WriteFile(mainConf, []byte("http {\n server {\n listen 80;\n }\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &servicemgrdata.Entry{
		Name:     `tmptestsvc`,
		Units:    []string{`tmptestsvc.service`},
		Binaries: []string{filepath.Join(dir, `missing-bin`)},
		ConfigFiles: []servicemgrdata.ConfigFileSpec{
			{Path: mainConf, Description: `临时主配置`},
		},
		SiteDirs: []string{dir},
	}, dir
}

func TestReadConfigFileNotFound(t *testing.T) {
	s := NewService()
	if _, err := s.ReadConfigFile(`not-in-catalog`, `/x`, ``); !errors.Is(err, ErrNotFound) {
		t.Fatalf("清单外服务应返回 ErrNotFound: %v", err)
	}
}

func TestReadConfigFileWhitelist(t *testing.T) {
	entry, dir := tempEntry(t)
	withTempEntry(t, entry)
	s := NewService()
	s.listFn = func() []container.Summary { return nil } // 无容器 → 原生读取

	// 白名单外路径拒绝
	if _, err := s.ReadConfigFile(entry.Name, `/etc/passwd`, ``); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("白名单外路径应返回 ErrInvalidInput: %v", err)
	}
	// 站点目录之外的兄弟路径拒绝
	if _, err := s.ReadConfigFile(entry.Name, filepath.Join(filepath.Dir(dir), `outside.conf`), ``); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("站点目录外路径应拒绝: %v", err)
	}
}

func TestReadConfigFileNativeRead(t *testing.T) {
	entry, dir := tempEntry(t)
	withTempEntry(t, entry)
	s := NewService()
	s.listFn = func() []container.Summary { return nil }

	out, err := s.ReadConfigFile(entry.Name, filepath.Join(dir, `main.conf`), ``)
	if err != nil {
		t.Fatalf("白名单内文件应可读: %v", err)
	}
	if strings.Compare(out.Path, filepath.Join(dir, `main.conf`)) != 0 || strings.Compare(out.HostPath, out.Path) != 0 {
		t.Fatalf("路径回填不符: %+v", out)
	}
	if strings.Compare(out.ReadVia, servicemgrdata.ModeNative) != 0 {
		t.Fatalf("原生模式 ReadVia 应为 native: %q", out.ReadVia)
	}
	if !strings.Contains(out.Content, `listen 80`) {
		t.Fatalf("文件内容不符: %q", out.Content)
	}
	if out.Truncated {
		t.Fatal("短文件不应截断")
	}
}

func TestReadConfigFileTruncation(t *testing.T) {
	entry, dir := tempEntry(t)
	withTempEntry(t, entry)
	// 写入超过 maxConfigBytes 的内容 → 截断标记
	big := filepath.Join(dir, `main.conf`)
	payload := strings.Repeat(`a`, maxConfigBytes+1024)
	if err := os.WriteFile(big, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewService()
	s.listFn = func() []container.Summary { return nil }

	out, err := s.ReadConfigFile(entry.Name, big, ``)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if !out.Truncated || len(out.Content) != maxConfigBytes {
		t.Fatalf("应截断至 %d 字节并标记: truncated=%v len=%d",
			maxConfigBytes, out.Truncated, len(out.Content))
	}
}

func TestListConfNames(t *testing.T) {
	dir := t.TempDir()
	// nginx 的 .conf、caddy 的 .caddyfile/.caddy、以及停用后的 .disabled 都应列出；
	// 无关扩展名与目录排除。
	files := []string{`b.conf`, `a.conf`, `ignore.txt`, `site.caddyfile`, `legacy.caddy`, `off.conf.disabled`}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`x`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, `sub.conf`), 0o755); err != nil {
		t.Fatal(err)
	}
	got := listConfNames(dir)
	want := []string{`a.conf`, `b.conf`, `legacy.caddy`, `off.conf.disabled`, `site.caddyfile`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("站点配置文件列表不符: %#v，期望 %#v", got, want)
	}
	// 不可读目录返回空切片
	if got := listConfNames(filepath.Join(dir, `missing`)); got == nil || len(got) != 0 {
		t.Fatalf("不可读目录应返回空切片: %#v", got)
	}
}

func TestGlobResolve(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, `pg-15.conf`)
	two := filepath.Join(dir, `pg-16.conf`)
	for _, p := range []string{one, two} {
		if err := os.WriteFile(p, []byte(`x`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 命中排序首个
	if got := globResolve(filepath.Join(dir, `pg-*.conf`)); strings.Compare(got, one) != 0 {
		t.Fatalf("通配应命中排序首个: %q", got)
	}
	// 无通配原样返回
	if got := globResolve(one); strings.Compare(got, one) != 0 {
		t.Fatalf("无通配应原样返回: %q", got)
	}
	// 无匹配原样返回
	if got := globResolve(filepath.Join(dir, `no-*.conf`)); strings.Compare(got, ``) == 0 {
		t.Fatalf("无匹配应返回原路径: %q", got)
	}
}

func TestCatalogEntryDefaults(t *testing.T) {
	// 清单内全部条目应具备可读的展示名与候选 unit（防手误注册坏条目）
	if len(catalog) == 0 {
		t.Fatal("清单不应为空")
	}
	names := map[string]bool{}
	for _, e := range catalog {
		if strings.Compare(e.Name, ``) == 0 || strings.Compare(e.DisplayName, ``) == 0 || len(e.Units) == 0 {
			t.Fatalf("清单条目字段不完整: %+v", e)
		}
		if names[e.Name] {
			t.Fatalf("清单服务名重复: %s", e.Name)
		}
		names[e.Name] = true
	}
	if !names[`nginx`] || !names[`caddy`] {
		t.Fatal("清单应至少包含 nginx 与 caddy")
	}
}

// Web 服务条目必须声明站点配置目录：容器形态的站点配置目录探测、主配置读取
// 白名单、以及落盘目标解析都依赖 SiteDirs，缺失会让 caddy 容器目标无法定位
// 配置目录（表现为「容器未挂载站点配置目录」）。
func TestCatalogWebServerSiteDirs(t *testing.T) {
	for _, name := range []string{`nginx`, `openresty`, `caddy`} {
		entry := findEntry(name)
		if entry == nil {
			t.Fatalf("清单缺少 Web 服务 %s", name)
		}
		if len(entry.SiteDirs) == 0 {
			t.Errorf("Web 服务 %s 应声明站点配置目录", name)
		}
		for _, dir := range entry.SiteDirs {
			if !strings.HasPrefix(dir, `/`) {
				t.Errorf("%s 站点目录应为绝对路径: %q", name, dir)
			}
		}
	}
	// caddy 的站点片段与主 Caddyfile 同目录，必须覆盖 /etc/caddy
	if entry := findEntry(`caddy`); entry != nil {
		found := false
		for _, dir := range entry.SiteDirs {
			if strings.Compare(dir, `/etc/caddy`) == 0 {
				found = true
			}
		}
		if !found {
			t.Error("caddy 站点目录应包含 /etc/caddy")
		}
	}
}
