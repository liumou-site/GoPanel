// bind_group_test.go 绑定组仓储 CRUD 测试。
package container

import (
	"testing"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

func TestBindGroupRepoCRUD(t *testing.T) {
	newEgressTestEnv(t)
	repo := NewBindGroupRepo()
	group := &containerdata.LXCBindGroup{
		Name:        `cache-binds`,
		Description: `开发缓存`,
		Items: []containerdata.LXCBindGroupItem{
			{Source: `/vdb/.cache`, Target: `/root/.cache`},
			{Source: `/vdb/go`, Target: `/root/go`, ReadOnly: true},
		},
	}
	if err := repo.Create(group); err != nil {
		t.Fatalf(`新建绑定组失败: %v`, err)
	}
	if group.ID == 0 || len(group.Items) != 2 || group.Items[0].ID == 0 {
		t.Fatalf(`新建绑定组未回填 ID: %+v`, group)
	}

	got, err := repo.Get(group.ID)
	if err != nil || got == nil {
		t.Fatalf(`查询绑定组失败: row=%+v err=%v`, got, err)
	}
	if got.Name != `cache-binds` || len(got.Items) != 2 || got.Items[1].Source != `/vdb/go` {
		t.Fatalf(`绑定组字段异常: %+v`, got)
	}
	if exists, err := repo.NameExists(`CACHE-BINDS`, 0); err != nil || !exists {
		t.Fatalf(`名称查重应大小写不敏感: exists=%v err=%v`, exists, err)
	}
	if exists, _ := repo.NameExists(`CACHE-BINDS`, group.ID); exists {
		t.Fatal(`排除自身后不应判定名称重复`)
	}

	group.Name = `cache-binds-v2`
	group.Description = ``
	group.Items = []containerdata.LXCBindGroupItem{{Source: `/root/.npm`, Target: `/root/.npm`}}
	if err := repo.Update(group); err != nil {
		t.Fatalf(`更新绑定组失败: %v`, err)
	}
	got, _ = repo.Get(group.ID)
	if got == nil || got.Name != `cache-binds-v2` || len(got.Items) != 1 || got.Items[0].Source != `/root/.npm` {
		t.Fatalf(`更新后绑定组异常: %+v`, got)
	}

	rows, err := repo.List()
	if err != nil || len(rows) != 1 {
		t.Fatalf(`列出绑定组失败: rows=%d err=%v`, len(rows), err)
	}

	if err := repo.Delete(group.ID); err != nil {
		t.Fatalf(`删除绑定组失败: %v`, err)
	}
	if got, _ := repo.Get(group.ID); got != nil {
		t.Fatalf(`绑定组应已删除: %+v`, got)
	}
}
