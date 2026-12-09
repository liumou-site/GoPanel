package container

import (
	"strings"
	"testing"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// TestEgressRepoListOrderAndDeleteByID 列表按引擎、容器名稳定排序；按主键删除只影响目标行。
func TestEgressRepoListOrderAndDeleteByID(t *testing.T) {
	newEgressTestEnv(t)
	repo := NewEgressRepo()
	rows := []*containerdata.EgressPolicy{
		{Engine: `docker`, ContainerName: `web-b`, ContainerID: `cid-b`, RuleTag: `tag-b`},
		{Engine: `docker`, ContainerName: `web-a`, ContainerID: `cid-a`, RuleTag: `tag-a`},
		{Engine: `kiri`, ContainerName: `web-a`, ContainerID: `cid-k`, RuleTag: `tag-k`},
	}
	for _, row := range rows {
		if err := repo.Upsert(row); err != nil {
			t.Fatalf(`写入策略失败: %v`, err)
		}
	}

	list, err := repo.List()
	if err != nil {
		t.Fatalf(`List 不应报错: %v`, err)
	}
	if len(list) != 3 {
		t.Fatalf(`List 应返回 3 条，实际 %d`, len(list))
	}
	want := []struct{ engine, name string }{
		{`docker`, `web-a`},
		{`docker`, `web-b`},
		{`kiri`, `web-a`},
	}
	for i, exp := range want {
		if strings.Compare(list[i].Engine, exp.engine) != 0 || strings.Compare(list[i].ContainerName, exp.name) != 0 {
			t.Fatalf(`List[%d] = %s/%s，期望 %s/%s`,
				i, list[i].Engine, list[i].ContainerName, exp.engine, exp.name)
		}
	}

	if err := repo.DeleteByID(list[0].ID); err != nil {
		t.Fatalf(`DeleteByID 不应报错: %v`, err)
	}
	if got, err := repo.Find(`docker`, `web-a`); err != nil || got != nil {
		t.Fatalf(`按 ID 删除后目标策略应消失: row=%+v err=%v`, got, err)
	}
	if got, err := repo.Find(`docker`, `web-b`); err != nil || got == nil {
		t.Fatalf(`DeleteByID 不应误删其他策略: row=%+v err=%v`, got, err)
	}
}

// TestEgressRepoMissingRows 查询不存在返回 nil,nil；删除不存在不报错。
func TestEgressRepoMissingRows(t *testing.T) {
	newEgressTestEnv(t)
	repo := NewEgressRepo()
	if got, err := repo.Find(`docker`, `missing`); err != nil || got != nil {
		t.Fatalf(`Find 不存在应返回 nil,nil: row=%+v err=%v`, got, err)
	}
	if got, err := repo.FindByContainerID(`missing-id`); err != nil || got != nil {
		t.Fatalf(`FindByContainerID 不存在应返回 nil,nil: row=%+v err=%v`, got, err)
	}
	if err := repo.Delete(`docker`, `missing`); err != nil {
		t.Fatalf(`删除不存在的策略不应报错: %v`, err)
	}
	if err := repo.DeleteByID(999999); err != nil {
		t.Fatalf(`按不存在的 ID 删除不应报错: %v`, err)
	}
}
