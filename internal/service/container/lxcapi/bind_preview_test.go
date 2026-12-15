// bind_preview_test.go 目录绑定只读预览测试。
package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// setupPreviewEnv 复用 fake LXC 脚手架，并把 alpha 配置为运行中且带一条真实源目录绑定。
func setupPreviewEnv(t *testing.T) (root, lxcDir, source string) {
	t.Helper()
	root = setupFakeLXC(t)
	lxcDir = filepath.Join(root, `lxc`)
	source = t.TempDir()
	config := `lxc.uts.name = alpha
lxc.rootfs.path = dir:` + filepath.Join(lxcDir, `alpha`, `rootfs`) + `
lxc.mount.entry = ` + source + ` /data none bind,create=dir 0 0
`
	writePreviewConfig(t, lxcDir, `alpha`, config)

	source2 := t.TempDir()
	betaConfig := `lxc.uts.name = beta
lxc.rootfs.path = dir:` + filepath.Join(lxcDir, `beta`, `rootfs`) + `
lxc.mount.entry = ` + source2 + ` /new none bind,create=dir 0 0
lxc.mount.entry = ` + t.TempDir() + ` /old none bind,create=dir,ro 0 0
`
	writePreviewConfig(t, lxcDir, `beta`, betaConfig)
	return root, lxcDir, source
}

func writePreviewConfig(t *testing.T, lxcDir, name, config string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(lxcDir, name, `config`), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
}

type previewReadOnlyAssert struct {
	root   string
	lxcDir string
	name   string
	before string
}

func assertPreviewReadOnly(t *testing.T, p previewReadOnlyAssert) {
	t.Helper()
	after, err := os.ReadFile(filepath.Join(p.lxcDir, p.name, `config`))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != p.before {
		t.Fatalf(`预览不应改写容器配置: before=%q after=%q`, p.before, string(after))
	}
	calls, err := os.ReadFile(filepath.Join(p.root, `calls.log`))
	if err == nil && (strings.Contains(string(calls), `lxc-stop`) || strings.Contains(string(calls), `lxc-start`)) {
		t.Fatalf(`预览不应启停容器: %s`, string(calls))
	}
}

func TestPreviewContainerBindAddUpdateRemove(t *testing.T) {
	root, lxcDir, source := setupPreviewEnv(t)
	cfg, err := os.ReadFile(filepath.Join(lxcDir, `alpha`, `config`))
	if err != nil {
		t.Fatal(err)
	}
	before := string(cfg)

	cases := []struct {
		name     string
		opt      containermodel.LXCBindPreviewOptions
		action   string
		change   bool
		restart  bool
		wantPath string
	}{
		{
			name: `新增`, opt: containermodel.LXCBindPreviewOptions{
				Name: `alpha`, Action: `add`, Source: t.TempDir(), Target: `/extra`, ReadOnly: true,
			}, action: `add`, change: true, restart: true, wantPath: `/extra`,
		},
		{
			name: `无变化`, opt: containermodel.LXCBindPreviewOptions{
				Name: `alpha`, Action: `add`, Source: source, Target: `/data`,
			}, action: `nochange`, change: false, restart: false, wantPath: `/data`,
		},
		{
			name: `切换读写`, opt: containermodel.LXCBindPreviewOptions{
				Name: `alpha`, Action: `add`, Source: source, Target: `/data`, ReadOnly: true,
			}, action: `update`, change: true, restart: true, wantPath: `/data`,
		},
		{
			name: `移除`, opt: containermodel.LXCBindPreviewOptions{
				Name: `alpha`, Action: `remove`, Source: source,
			}, action: `remove`, change: true, restart: true, wantPath: `/data`,
		},
	}
	for _, tc := range cases {
		res, err := PreviewContainerBind(tc.opt)
		if err != nil {
			t.Fatalf(`%s 预览失败: %v`, tc.name, err)
		}
		if res.Action != tc.action || res.WouldChange != tc.change || res.WouldRestart != tc.restart {
			t.Fatalf(`%s 预览结果异常: %+v`, tc.name, res)
		}
		if tc.action == `remove` {
			if res.Desired != nil || res.Current == nil || res.Current.Target != tc.wantPath {
				t.Fatalf(`%s 移除预览结果异常: %+v`, tc.name, res)
			}
		} else if res.Desired == nil || res.Desired.Target != tc.wantPath {
			t.Fatalf(`%s 目标路径异常: %+v`, tc.name, res.Desired)
		}
		assertPreviewReadOnly(t, previewReadOnlyAssert{
			root: root, lxcDir: lxcDir, name: `alpha`, before: before,
		})
	}
}

func TestPreviewContainerBindRejectsConflicts(t *testing.T) {
	_, _, source := setupPreviewEnv(t)
	cases := map[string]containermodel.LXCBindPreviewOptions{
		`源目录不存在`: {Name: `alpha`, Action: `add`, Source: `/tmp/gopanel-no-such-preview-dir`, Target: `/new`},
		`同源不同目标`: {Name: `alpha`, Action: `add`, Source: source, Target: `/other`},
		`目标被占用`:  {Name: `alpha`, Action: `add`, Source: t.TempDir(), Target: `/data`},
		`容器不存在`:  {Name: `not-there`, Action: `add`, Source: source, Target: `/new`},
		`未知操作`:   {Name: `alpha`, Action: `delete`, Source: source},
	}
	for name, opt := range cases {
		if _, err := PreviewContainerBind(opt); err == nil {
			t.Fatalf(`%s 应被拒绝`, name)
		}
	}
}

func TestPreviewBindGroupApply(t *testing.T) {
	root, lxcDir, _ := setupPreviewEnv(t)
	cfg, err := os.ReadFile(filepath.Join(lxcDir, `beta`, `config`))
	if err != nil {
		t.Fatal(err)
	}
	before := string(cfg)
	lines := strings.Split(strings.TrimSpace(before), "\n")
	var source1, source2 string
	fmt.Sscanf(lines[2], `lxc.mount.entry = %s`, &source1)
	fmt.Sscanf(lines[3], `lxc.mount.entry = %s`, &source2)

	binds := []containermodel.LXCBindMount{
		{Source: source1, Target: `/new`, ReadOnly: true}, // 更新模式
		{Source: source2, Target: `/old`, ReadOnly: true}, // 完全一致（跳过）
		{Source: t.TempDir(), Target: `/added`},           // 新增
	}
	res, err := PreviewBindGroupApply(`beta`, binds)
	if err != nil {
		t.Fatalf(`绑定组预览失败: %v`, err)
	}
	if len(res.Added) != 1 || res.Added[0].Target != `/added` {
		t.Fatalf(`新增预览异常: %+v`, res.Added)
	}
	if len(res.Updated) != 1 || res.Updated[0].Source != source1 {
		t.Fatalf(`更新预览异常: %+v`, res.Updated)
	}
	if len(res.Skipped) != 1 || res.Skipped[0].Source != source2 {
		t.Fatalf(`跳过预览异常: %+v`, res.Skipped)
	}
	if !res.WouldChange || res.WouldRestart {
		t.Fatalf(`停止容器的预览不应标记重启: %+v`, res)
	}
	if len(res.RemoveSources) != 1 || res.RemoveSources[0] != source1 {
		t.Fatalf(`待移除源异常: %+v`, res.RemoveSources)
	}
	assertPreviewReadOnly(t, previewReadOnlyAssert{
		root: root, lxcDir: lxcDir, name: `beta`, before: before,
	})
}
