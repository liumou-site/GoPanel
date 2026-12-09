// store_upgrade_preview_test.go 更新预览的纯函数级单测：目标 tag 解析、
// 发布通道判定、发布信息降级，以及二进制探测版本优先于安装记录。
package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

func TestStoreAppUpgradeTarget(t *testing.T) {
	stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v0.4.2`}, {Name: `v0.4.1`}},
	}, nil)

	tag, ok := storeAppUpgradeTarget(sshfsGoApp(), nil, `v0.4.1`, StoreTypeBinary)
	if !ok || strings.Compare(tag, `v0.4.2`) != 0 {
		t.Fatalf(`应返回平台最新 tag: tag=%q ok=%v`, tag, ok)
	}
	// 当前版本已是最新：没有目标 tag
	if tag, ok := storeAppUpgradeTarget(sshfsGoApp(), nil, `v0.4.2`, StoreTypeBinary); ok || strings.Compare(tag, ``) != 0 {
		t.Fatalf(`已是最新版本时不应给出目标: tag=%q ok=%v`, tag, ok)
	}
	// 滚动标签（dev）不参与版本比较
	if tag, ok := storeAppUpgradeTarget(sshfsGoApp(), nil, `dev`, StoreTypeBinary); ok || strings.Compare(tag, ``) != 0 {
		t.Fatalf(`滚动标签不应提示升级: tag=%q ok=%v`, tag, ok)
	}
}

func TestStoreTargetReleaseChannel(t *testing.T) {
	spec := &StoreAppSpec{DevTag: `dev`, Channels: []StoreChannel{{Name: StoreChannelDev, Tag: `dev`}}}
	cases := []struct {
		name       string
		tag        string
		prerelease bool
		want       string
		wantLabel  string
	}{
		{name: `正式版`, tag: `v0.4.2`, want: StoreReleaseChannelStable, wantLabel: `正式版`},
		{name: `预发布`, tag: `v0.5.0-rc.1`, prerelease: true, want: StoreReleaseChannelPrerelease, wantLabel: `预发布`},
		{name: `开发版滚动标签`, tag: `dev`, want: StoreReleaseChannelDev, wantLabel: `开发版`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			name, label := storeTargetReleaseChannel(spec, c.tag, c.prerelease)
			if strings.Compare(name, c.want) != 0 || strings.Compare(label, c.wantLabel) != 0 {
				t.Fatalf(`通道判定不符: %s/%s`, name, label)
			}
		})
	}
}

func TestFillStoreUpgradeTarget(t *testing.T) {
	app := sshfsGoApp()
	spec := &StoreAppSpec{Version: `0.4.0`}

	t.Run(`取到发布信息`, func(t *testing.T) {
		stubReleaseMeta(t, &storeReleaseMeta{
			Tag: `v0.4.3`, Found: true, Prerelease: true, Notes: `### 变更\n- 修复`,
			URL:         `https://cnb.cool/liuyi178/sshfs-go/-/releases`,
			PublishedAt: time.Unix(1763000000, 0).UTC(),
		}, nil)
		out := &storedata.UpgradePreview{}
		fillStoreUpgradeTarget(out, app, spec, `v0.4.3`)
		if strings.Compare(out.TargetChannel, StoreReleaseChannelPrerelease) != 0 || strings.Compare(out.TargetChannelLabel, `预发布`) != 0 {
			t.Fatalf(`预发布通道未生效: %s/%s`, out.TargetChannel, out.TargetChannelLabel)
		}
		if strings.Compare(out.ReleaseNotes, `### 变更\n- 修复`) != 0 || out.TargetPublishedAt != 1763000000 || strings.Compare(out.Warning, ``) != 0 {
			t.Fatalf(`发布信息填充异常: %+v`, out)
		}
	})

	t.Run(`平台没有该 Release`, func(t *testing.T) {
		stubReleaseMeta(t, &storeReleaseMeta{Tag: `v0.4.4`, URL: `https://example.com/releases`}, nil)
		out := &storedata.UpgradePreview{}
		fillStoreUpgradeTarget(out, app, spec, `v0.4.4`)
		if strings.Compare(out.Warning, `该版本未提供发布说明`) != 0 || strings.Compare(out.ReleaseURL, ``) == 0 {
			t.Fatalf(`无发布说明时应降级提示: %+v`, out)
		}
		if strings.Compare(out.TargetChannel, StoreReleaseChannelStable) != 0 {
			t.Fatalf(`无 Release 记录时应按正式版: %s`, out.TargetChannel)
		}
	})

	t.Run(`平台取数失败`, func(t *testing.T) {
		stubReleaseMeta(t, nil, fmt.Errorf(`HTTP 403`))
		out := &storedata.UpgradePreview{}
		fillStoreUpgradeTarget(out, app, spec, `v0.4.5`)
		if !strings.Contains(out.Warning, `获取该版本的发布信息失败`) {
			t.Fatalf(`失败应给出降级原因: %q`, out.Warning)
		}
	})
}

// stubReleaseMeta 替换发布信息取数入口（避免请求真实平台与缓存串扰）
func stubReleaseMeta(t *testing.T, meta *storeReleaseMeta, err error) {
	t.Helper()
	old := storeReleaseMetaFetcher
	storeReleaseMetaFetcher = func(*storeRepoTarget, string) (*storeReleaseMeta, error) {
		return meta, err
	}
	t.Cleanup(func() { storeReleaseMetaFetcher = old })
}

// TestFillInstalledVersionInfoProbe 应用内自更新后：探测版本优先于安装记录，
// 判定不再误报「可升级」。
func TestFillInstalledVersionInfoProbe(t *testing.T) {
	setupImageTagSyncEnv(t)
	stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v0.4.2`}},
	}, nil)
	workDir := t.TempDir()
	binary := filepath.Join(workDir, `sshfs-go`)
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf(`写入占位可执行文件失败: %v`, err)
	}
	stubBinaryVersionRunner(t, gcsexec.Result{Output: `sshfs-go v0.4.2`})

	app := sshfsGoApp()
	app.Spec = `
schema = "gopanel.store/v1"
ident = "sshfs-go"
name = "sshfs-go"
version = "0.4.0"
type = "binary"

[binary]
url = "https://example.com/sshfs-go-linux-amd64.tar.gz"
binary_path = "sshfs-go"
version_arg = "-v"
unit = """
[Service]
ExecStart=${BINARY}
"""
`
	// 列表路径只读本地快照，先模拟每日同步已抓到 v0.4.2。
	if snap := storeAppTagSnapshotSave(app, StoreTypeBinary, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit, Tags: []StoreRepoTag{{Name: `v0.4.2`}},
	}, nil); snap == nil {
		t.Fatalf(`测试快照落库失败`)
	}
	view := &storedata.InstalledView{Ident: `sshfs-go`, Version: `v0.4.0`, Type: `binary`, WorkDir: workDir}
	task := (&StoreService{}).fillInstalledVersionInfo(view, app)
	if strings.Compare(view.CurrentVersion, `v0.4.2`) != 0 || strings.Compare(view.CurrentVersionSource, `probe`) != 0 {
		t.Fatalf(`应以探测版本为准: %+v`, view)
	}
	if view.Upgradable {
		t.Fatalf(`探测版本已是最新，不应可升级（实际目标 %s）`, view.TargetTag)
	}
	if task != nil {
		t.Fatalf(`不可升级时不应请求发布信息`)
	}

	// 安装记录仍为旧版本时：探测值 v0.4.1 落后平台 v0.4.2 → 可升级
	// （换一个工作目录，避免命中上一条探测的 60 秒缓存）
	workDir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir2, `sshfs-go`), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf(`写入占位可执行文件失败: %v`, err)
	}
	stubBinaryVersionRunner(t, gcsexec.Result{Output: `sshfs-go v0.4.1`})
	view2 := &storedata.InstalledView{Ident: `sshfs-go`, Version: `v0.3.0`, Type: `binary`, WorkDir: workDir2}
	task2 := (&StoreService{}).fillInstalledVersionInfo(view2, app)
	if !view2.Upgradable || strings.Compare(view2.TargetTag, `v0.4.2`) != 0 {
		t.Fatalf(`探测版本落后应可升级: %+v`, view2)
	}
	if task2 == nil {
		t.Fatalf(`可升级时应返回发布信息待办任务`)
	}
}
