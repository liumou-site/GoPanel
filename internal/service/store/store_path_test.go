package service

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestStoreRepoDirSegment 仓库键 → 安全目录段：
// 冒号与斜杠必须折叠，同一仓库的两种地址形态换算结果一致，本地目录原样保留
func TestStoreRepoDirSegment(t *testing.T) {
	remote := storeRepoDirSegment(`https://cnb.cool/liumou_site/Panel/PanelStore/index.toml`)
	if strings.Compare(remote, `cnb.cool_liumou_site_panel_panelstore`) != 0 {
		t.Errorf("远端仓库键应换算为单段安全目录名，实际 %q", remote)
	}
	// 仓库根地址与直写 index.toml 的地址必须落在同一目录（升级 / 重装不换目录）
	if root := storeRepoDirSegment(`https://cnb.cool/liumou_site/Panel/PanelStore`); strings.Compare(root, remote) != 0 {
		t.Errorf("仓库根地址与索引地址应换算为同一目录段：root=%q index=%q", root, remote)
	}
	// 自注册应用文件（GoPanel.toml 绝对地址）同样可换算
	selfReg := storeRepoDirSegment(`https://cnb.cool/liumou_site/dns-go/-/git/raw/master/GoPanel.toml`)
	if strings.ContainsAny(selfReg, `:/\`) || strings.Compare(selfReg, ``) == 0 {
		t.Errorf("自注册地址应换算为无冒号斜杠的目录段，实际 %q", selfReg)
	}
	// 本地目录源（绝对路径）原样保留
	if dir := storeRepoDirSegment(`/opt/repos/PanelStore`); strings.Compare(dir, `/opt/repos/PanelStore`) != 0 {
		t.Errorf("本地目录键应原样返回，实际 %q", dir)
	}
	// 空值兜底
	if strings.Compare(storeRepoDirSegment(` `), `unknown-repo`) != 0 {
		t.Error("空仓库键应回退 unknown-repo")
	}
	// 超长截断：结果定长、仍无危险字符、且同键换算可复现
	long := storeRepoDirSegment(`https://cnb.cool/` + strings.Repeat(`org_name`, 30) + `/repo/index.toml`)
	if len(long) == 0 || strings.ContainsAny(long, `:/\`) {
		t.Errorf("超长仓库键换算结果不合法: %q", long)
	}
	if again := storeRepoDirSegment(`https://cnb.cool/` + strings.Repeat(`org_name`, 30) + `/repo/index.toml`); strings.Compare(again, long) != 0 {
		t.Errorf("超长仓库键换算应可复现: %q vs %q", again, long)
	}
}

// TestStoreAppWorkDir 安装目录不得再出现冒号 / 双斜杠（DBX 安装报 invalid volume specification 的回归用例）
func TestStoreAppWorkDir(t *testing.T) {
	dir := storeAppWorkDir(`data/store`, `https://cnb.cool/liumou_site/Panel/PanelStore/index.toml`, `dbx`)
	// 期望目录段 = 安全段 + ident（Join 的分隔符随平台变化，这里逐段断言）
	segments := strings.Split(dir, string(filepath.Separator))
	want := []string{`data`, `store`, `cnb.cool_liumou_site_panel_panelstore`, `dbx`}
	if len(segments) != len(want) {
		t.Fatalf("工作目录应为 4 段路径，实际 %q", dir)
	}
	for i, seg := range want {
		if strings.Compare(segments[i], seg) != 0 {
			t.Errorf("工作目录第 %d 段应为 %q，实际 %q（完整 %q）", i+1, seg, segments[i], dir)
		}
	}
	if strings.Contains(dir, `:`) || strings.Contains(dir, `//`) {
		t.Errorf("工作目录不应包含冒号或双斜杠: %q", dir)
	}
}

// TestStoreRepoKeySlug 唯一 KEY 自动生成：远端按主机+路径、本地按绝对路径，
// 同一地址（仓库根 / index.toml 两种写法）生成同一 KEY
func TestStoreRepoKeySlug(t *testing.T) {
	slug := storeRepoKeySlug(`https://cnb.cool/liumou_site/Panel/PanelStore`)
	if strings.Compare(slug, `cnb.cool_liumou_site_panel_panelstore`) != 0 {
		t.Errorf("远端地址 KEY 生成不符合预期: %q", slug)
	}
	if again := storeRepoKeySlug(`https://cnb.cool/liumou_site/Panel/PanelStore/index.toml`); strings.Compare(again, slug) != 0 {
		t.Errorf("索引地址与仓库根地址应生成同一 KEY: %q vs %q", again, slug)
	}
	local := storeRepoKeySlug(`/opt/repos/My Store/01`)
	if strings.ContainsAny(local, `/ \`) || strings.Compare(local, ``) == 0 {
		t.Errorf("本地目录 KEY 应为无路径分隔符的安全段: %q", local)
	}
	if strings.Compare(storeRepoKeySlug(`  `), ``) != 0 {
		t.Error("空地址应生成空 KEY（由调用方兜底）")
	}
}

// TestStoreRepoKeyPattern 唯一 KEY 取值规则：1-120 位，仅字母数字与 . _ -，
// 且同一符号不能连续出现
func TestStoreRepoKeyPattern(t *testing.T) {
	valid := []string{`official`, `gopanel-store`, `cnb.cool_liumou_site_panel_panelstore`, `a1`, `a`, `a-b.c`}
	for _, key := range valid {
		if !storeRepoKeyValid(key) {
			t.Errorf("KEY %q 应合法", key)
		}
	}
	invalid := []string{
		``, `UPPER`, `-lead`, `.lead`, `含中文`, `has space`, `col:on`, `sl/ash`,
		`a--b`, `a..b`, `a__b`, strings.Repeat(`a`, 121),
	}
	for _, key := range invalid {
		if storeRepoKeyValid(key) {
			t.Errorf("KEY %q 应不合法", key)
		}
	}
}

// TestStoreRepoKeySlugCollapse 连续符号在自动生成时收敛为单个 _
func TestStoreRepoKeySlugCollapse(t *testing.T) {
	// 路径中的分隔符与已有 _ 相邻时不得产生连续符号
	slug := storeRepoKeySlug(`https://cnb.cool/org/a__b/c`)
	if strings.Contains(slug, `__`) || strings.Contains(slug, `..`) || strings.Contains(slug, `--`) {
		t.Errorf("生成的 KEY 不应含连续符号: %q", slug)
	}
	// 自注册文件地址：/-/git/raw/ 折叠后收敛
	self := storeRepoKeySlug(`https://cnb.cool/liumou_site/dns-go/-/git/raw/master/GoPanel.toml`)
	if strings.Contains(self, `__`) {
		t.Errorf("自注册地址生成的 KEY 不应含连续符号: %q", self)
	}
}
