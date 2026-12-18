// store_installed_check_test.go 主动全部更新检测：应用已下架时跳过，
// 正常二进制应用会失效并重新探测实际版本。
package service

import (
	"context"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

func TestCheckInstalledUpdatesSkipsMissingStoreApp(t *testing.T) {
	newStoreTestEnv(t)
	err := storeinstalledrepo.New().Upsert(&storedata.Installed{
		Ident: `gone`, Type: StoreTypeBinary, Version: `1.0.0`,
		WorkDir: t.TempDir(), Status: `installed`,
	})
	if err != nil {
		t.Fatalf(`写入安装记录失败: %v`, err)
	}
	rows, err := storeinstalledrepo.New().ListAll()
	if err != nil {
		t.Fatalf(`读取安装记录失败: %v`, err)
	}
	checked, failed := (&StoreService{}).checkInstalledUpdatesWithProgress(context.Background(), rows, nil, nil)
	if failed != 1 {
		t.Fatalf(`商店已下架的应用应计为跳过，实际 %d 个`, failed)
	}
	if checked != 0 {
		t.Fatalf(`商店已下架的应用应跳过，实际检测 %d 个`, checked)
	}
}

func TestCheckInstalledUpdatesReprobesBinary(t *testing.T) {
	newStoreTestEnv(t)
	workDir := t.TempDir()
	writeFakeBinary(t, workDir, `app`)
	calls := 0
	old := storeBinaryVersionRunner
	storeBinaryVersionRunner = func(int, string, ...string) gcsexec.Result {
		calls++
		return gcsexec.Result{Output: `app v1.2.3`}
	}
	t.Cleanup(func() { storeBinaryVersionRunner = old })

	spec := "schema = \"gopanel.store/v1\"\nident = \"app\"\nname = \"App\"\n" +
		"version = \"1.0.0\"\ntype = \"binary\"\n[binary]\nurl = \"https://example.com/app.tar.gz\"\n" +
		"binary_path = \"app\"\nversion_arg = \"-v\"\n" +
		"unit = \"[Service]\\nExecStart=${BINARY}\\n\"\n"
	if err := storeapprepo.New().Upsert(&storedata.App{
		RepoKey: `r`, Ident: `app`, Name: `App`, Version: `1.0.0`, Type: StoreTypeBinary, Spec: spec,
	}); err != nil {
		t.Fatalf(`写入商店应用失败: %v`, err)
	}
	inst := &storedata.Installed{
		Ident: `app`, RepoKey: `r`, Type: StoreTypeBinary, Version: `1.0.0`,
		WorkDir: workDir, Status: `installed`,
	}
	if err := storeinstalledrepo.New().Upsert(inst); err != nil {
		t.Fatalf(`写入安装记录失败: %v`, err)
	}
	if _, err := ParseStoreApp([]byte(spec)); err != nil {
		t.Fatalf(`描述解析失败: %v`, err)
	}
	if _, err := (&StoreService{}).storeUpgradeApp(inst); err != nil {
		t.Fatalf(`关联商店应用失败: %v`, err)
	}
	if typ := storeInstalledType(inst); strings.Compare(typ, StoreTypeBinary) != 0 {
		t.Fatalf(`安装类型应为 binary，实际 %q`, typ)
	}
	// 先探测一次填充缓存，主动检测必须失效缓存后重新执行
	if _, ok := storeBinaryProbeVersion(workDir, `app`, `-v`); !ok {
		t.Fatal(`预热探测失败`)
	}
	rows, err := storeinstalledrepo.New().ListAll()
	if err != nil {
		t.Fatalf(`读取安装记录失败: %v`, err)
	}
	checked, failed := (&StoreService{}).checkInstalledUpdatesWithProgress(context.Background(), rows, nil, nil)
	if checked != 1 || failed != 0 {
		t.Fatalf(`检测结果异常: checked=%d failed=%d`, checked, failed)
	}
	if calls != 2 {
		t.Fatalf(`检测应重新执行一次探测，实际调用 %d 次`, calls)
	}
	// 检测已把新版本写入缓存，再次读取不应执行命令
	if _, ok := storeBinaryProbeVersion(workDir, `app`, `-v`); !ok || calls != 2 {
		t.Fatalf(`检测后应命中新缓存: calls=%d`, calls)
	}
}

// TestCheckInstalledUpdatesReportsProgress 并发检测应按完成应用数上报步骤内进度，
// 供任务进度条实时刷新（不再等全部应用检测完才从 0% 跳到下一步）。
func TestCheckInstalledUpdatesReportsProgress(t *testing.T) {
	newStoreTestEnv(t)
	for _, ident := range []string{`gone-a`, `gone-b`} {
		if err := storeinstalledrepo.New().Upsert(&storedata.Installed{
			Ident: ident, Type: StoreTypeBinary, Version: `1.0.0`,
			WorkDir: t.TempDir(), Status: `installed`,
		}); err != nil {
			t.Fatalf(`写入安装记录失败: %v`, err)
		}
	}
	rows, err := storeinstalledrepo.New().ListAll()
	if err != nil {
		t.Fatalf(`读取安装记录失败: %v`, err)
	}
	var updates []int
	_, _ = (&StoreService{}).checkInstalledUpdatesWithProgress(context.Background(), rows, nil,
		func(done, total int) {
			if total != 2 || done <= 0 || done > total {
				t.Errorf(`进度参数非法: %d/%d`, done, total)
			}
			updates = append(updates, done)
		})
	if len(updates) != 2 {
		t.Fatalf(`应上报 2 次完成进度，实际 %v`, updates)
	}
	seen := map[int]bool{}
	for _, done := range updates {
		seen[done] = true
	}
	if !seen[1] || !seen[2] {
		t.Fatalf(`应覆盖 1/2 与 2/2 两个完成节点，实际 %v`, updates)
	}
}
