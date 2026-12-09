// config_file_test.go 配置文件在线编辑的单元测试：
// 路径穿越防护、读取/保存（备份）/列表闭环、高级配置片段渲染。
// 通过 configDirForOverride 把配置目录指到临时目录，不依赖真实环境。
package configsync

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// withTempConfigDir 把某服务类型的配置目录指到临时目录
func withTempConfigDir(t *testing.T, kind, dir string) {
	t.Helper()
	orig := configDirForOverride
	configDirForOverride = func(k string) (string, error) {
		if strings.Compare(k, kind) == 0 {
			return dir, nil
		}
		return effectiveConfigDir(k)
	}
	t.Cleanup(func() { configDirForOverride = orig })
}

func TestSafeConfigPathRejectsEscape(t *testing.T) {
	// 逃逸用例按 POSIX 绝对路径语义构造，Windows 的路径解析规则不同
	if strings.Compare(runtime.GOOS, `windows`) == 0 {
		t.Skip("路径穿越语义依赖 POSIX 绝对路径，Windows 跳过")
	}
	dir := t.TempDir()
	withTempConfigDir(t, `nginx`, dir)

	// 目录内合法路径（相对与绝对）
	abs, err := safeConfigPath(`nginx`, filepath.Join(dir, `a.conf`))
	if err != nil || strings.Compare(abs, filepath.Join(dir, `a.conf`)) != 0 {
		t.Fatalf("目录内绝对路径应合法: %v %v", abs, err)
	}
	if abs, err = safeConfigPath(`nginx`, `sub/b.conf`); err != nil || strings.Compare(abs, filepath.Join(dir, `sub`, `b.conf`)) != 0 {
		t.Fatalf("目录内相对路径应合法: %v %v", abs, err)
	}

	// 逃逸路径全部拒绝
	escapes := []string{
		filepath.Join(dir, `..`, `evil.conf`),
		`../evil.conf`,
		`/etc/nginx/../../etc/passwd`,
		dir + `/..`,
		``,
	}
	for _, target := range escapes {
		if _, err := safeConfigPath(`nginx`, target); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("逃逸路径 %q 应拒绝, got %v", target, err)
		}
	}

	// 符号链接逃逸拒绝：目录内链接指向目录外
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, `target.conf`)
	if err := os.WriteFile(outsideFile, []byte(`x`), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, `link.conf`)
	if err := os.Symlink(outsideFile, link); err != nil {
		t.Fatal(err)
	}
	if _, err := safeConfigPath(`nginx`, link); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("符号链接逃逸应拒绝, got %v", err)
	}
}

func TestConfigFileSaveReadListRoundTrip(t *testing.T) {
	dir := t.TempDir()
	withTempConfigDir(t, `openresty`, dir)
	svc := &ConfigSyncService{}
	target := filepath.Join(dir, `nginx.conf`)
	original := "# main conf v1\nworker_processes auto;\n"

	// 首次保存：新文件无备份；校验命令不可用时自动跳过（ran=false）
	result, err := svc.ConfigFileSave(`openresty`, target, original, false)
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if strings.Compare(result.Backup, ``) != 0 {
		t.Fatalf("新文件不应有备份: %v", result.Backup)
	}
	if result.Validated {
		t.Skip("环境中存在可用校验二进制，跳过 ran 断言")
	}
	if data, _ := os.ReadFile(target); strings.Compare(string(data), original) != 0 {
		t.Fatal("保存内容不一致")
	}

	// 修改保存：生成备份且内容为修改前的原文件
	updated := "# main conf v2\nworker_processes auto;\n"
	result, err = svc.ConfigFileSave(`openresty`, target, updated, false)
	if err != nil {
		t.Fatalf("二次保存失败: %v", err)
	}
	if strings.Compare(result.Backup, ``) == 0 {
		t.Fatal("修改已存在文件应生成备份")
	}
	if data, _ := os.ReadFile(result.Backup); strings.Compare(string(data), original) != 0 {
		t.Fatal("备份内容应为修改前的原文件")
	}

	// 读取
	content, err := svc.ConfigFileRead(`openresty`, target)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if strings.Compare(content.Content, updated) != 0 || !content.IsMain {
		t.Fatalf("读取结果异常: is_main=%v content=%q", content.IsMain, content.Content)
	}

	// 列表：主配置置顶；备份文件与隐藏文件不出现
	if err := os.WriteFile(filepath.Join(dir, `site.conf`), []byte(`server {}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, `nginx.conf`+backupSuffix+`123`), []byte(`bak`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, `.hidden.conf`), []byte(`x`), 0o644)
	listResult, err := svc.ConfigFileList(`openresty`)
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if strings.Compare(listResult.Dir, dir) != 0 || !listResult.Exists {
		t.Fatalf("列表结果目录信息异常: %+v", listResult)
	}
	if len(listResult.List) != 2 {
		t.Fatalf("列表应恰好 2 个文件: %+v", listResult.List)
	}
	if !listResult.List[0].IsMain || strings.Compare(listResult.List[0].Name, `nginx.conf`) != 0 {
		t.Fatalf("主配置应置顶: %+v", listResult.List[0])
	}
}

func TestConfigFileReadSizeLimit(t *testing.T) {
	dir := t.TempDir()
	withTempConfigDir(t, `caddy`, dir)
	svc := &ConfigSyncService{}
	big := filepath.Join(dir, `Caddyfile`)
	if err := os.WriteFile(big, make([]byte, 3<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfigFileRead(`caddy`, big); err == nil || !strings.Contains(err.Error(), `文件超过`) {
		t.Fatalf("超限文件应拒绝读取, got %v", err)
	}
}

func TestRenderExtraConfig(t *testing.T) {
	// 空片段不输出
	if got := renderExtraConfig(``, "\t"); strings.Compare(got, ``) != 0 {
		t.Fatalf("空片段应无输出: %q", got)
	}
	// 逐行追加缩进、CRLF 归一、去行尾空白
	got := renderExtraConfig("limit_req zone=one burst=5;  \r\n\r\nlocation /lua {\n\tcontent_by_lua_block { ngx.say(1) }\n}", "\t")
	want := "\t# ---- 高级配置（面板下发） ----\n" +
		"\tlimit_req zone=one burst=5;\n" +
		"\n" +
		"\tlocation /lua {\n" +
		"\t\tcontent_by_lua_block { ngx.say(1) }\n" +
		"\t}\n"
	if strings.Compare(got, want) != 0 {
		t.Fatalf("渲染结果不一致:\n got=%q\nwant=%q", got, want)
	}
}
