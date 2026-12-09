// engine_test.go 镜像仓库引擎绑定关系的仓储测试。
package registry

import (
	"strings"
	"testing"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
)

func TestRegistryEngineBindings(t *testing.T) {
	newTestEnv(t)
	repo := New()
	binds := NewEngineBind()
	m := &registrydata.Registry{
		Name: `harbor`, URL: `harbor.local`, Protocol: registrydata.ProtocolHTTPS,
	}
	if err := repo.TxCreate(m, []string{`unix:///run/docker.sock`, `unix:///run/kiri/docker.sock`}); err != nil {
		t.Fatalf(`带绑定创建失败: %v`, err)
	}
	got, err := binds.ListByRegistryIDs([]uint{m.Id})
	if err != nil {
		t.Fatalf(`查询绑定失败: %v`, err)
	}
	if len(got[m.Id]) != 2 {
		t.Fatalf(`应写入 2 个引擎绑定，实际 %+v`, got[m.Id])
	}

	// 整体重建绑定，并验证反查。
	podman := `unix:///run/podman/podman.sock`
	if err := repo.TxUpdate(m, []string{podman}); err != nil {
		t.Fatalf(`重建绑定失败: %v`, err)
	}
	got, err = binds.ListByRegistryIDs([]uint{m.Id})
	if err != nil {
		t.Fatalf(`复查绑定失败: %v`, err)
	}
	if len(got[m.Id]) != 1 || strings.Compare(got[m.Id][0], podman) != 0 {
		t.Fatalf(`绑定未整体替换: %+v`, got[m.Id])
	}
	ids, err := binds.ListRegistryIDsByEngine(podman)
	if err != nil || len(ids) != 1 || ids[0] != m.Id {
		t.Fatalf(`按引擎反查失败: ids=%v err=%v`, ids, err)
	}

	if err := repo.TxDelete(m.Id); err != nil {
		t.Fatalf(`删除仓库失败: %v`, err)
	}
	got, err = binds.ListByRegistryIDs([]uint{m.Id})
	if err != nil || len(got[m.Id]) != 0 {
		t.Fatalf(`删除仓库应清理绑定: %+v err=%v`, got, err)
	}
}
