// bind_group_test.go 绑定组条目校验与合并计划测试。
package lxcapi

import (
	"strings"
	"testing"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

func TestNormalizeBindGroupBinds(t *testing.T) {
	src1, src2 := t.TempDir(), t.TempDir()
	binds := []containermodel.LXCBindMount{
		{Source: ` ` + src1 + ` `, Target: ` /data1 `},
		{Source: src2, Target: `/data2`, ReadOnly: true},
	}
	out, err := NormalizeBindGroupBinds(binds)
	if err != nil {
		t.Fatalf(`合法绑定组被拒绝: %v`, err)
	}
	if len(out) != 2 || out[0].Source != src1 || out[0].Target != `/data1` || !out[1].ReadOnly {
		t.Fatalf(`规范化结果异常: %+v`, out)
	}
}

func TestNormalizeBindGroupBindsRejectsConflicts(t *testing.T) {
	src := t.TempDir()
	cases := []struct {
		name  string
		binds []containermodel.LXCBindMount
	}{
		{`重复源`, []containermodel.LXCBindMount{{Source: src, Target: `/a`}, {Source: src, Target: `/b`}}},
		{`重复目标`, []containermodel.LXCBindMount{{Source: t.TempDir(), Target: `/a`}, {Source: t.TempDir(), Target: `/a`}}},
		{`目录不存在`, []containermodel.LXCBindMount{{Source: `/tmp/gopanel-no-such-group-dir`, Target: `/a`}}},
		{`相对目标`, []containermodel.LXCBindMount{{Source: src, Target: `data`}}},
	}
	for _, tc := range cases {
		if _, err := NormalizeBindGroupBinds(tc.binds); err == nil {
			t.Fatalf(`%s 应被拒绝`, tc.name)
		}
	}
}

func TestPlanBindGroupApply(t *testing.T) {
	existing := []containermodel.LXCBindMount{
		{Source: `/s1`, Target: `/d1`, ReadOnly: true},
		{Source: `/s2`, Target: `/d2`},
	}
	desired := []containermodel.LXCBindMount{
		{Source: `/s1`, Target: `/d1`}, // 模式变化 → 更新
		{Source: `/s2`, Target: `/d2`}, // 完全一致 → 跳过
		{Source: `/s3`, Target: `/d3`}, // 新增
	}
	plan, err := planBindGroupApply(existing, desired)
	if err != nil {
		t.Fatalf(`合并计划失败: %v`, err)
	}
	if len(plan.Updated) != 1 || plan.Updated[0].Source != `/s1` {
		t.Fatalf(`更新条目异常: %+v`, plan.Updated)
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].Source != `/s2` {
		t.Fatalf(`跳过条目异常: %+v`, plan.Skipped)
	}
	if len(plan.Added) != 1 || plan.Added[0].Source != `/s3` {
		t.Fatalf(`新增条目异常: %+v`, plan.Added)
	}
	if len(plan.RemoveSources) != 1 || plan.RemoveSources[0] != `/s1` {
		t.Fatalf(`待移除源异常: %+v`, plan.RemoveSources)
	}
}

func TestPlanBindGroupApplyConflicts(t *testing.T) {
	existing := []containermodel.LXCBindMount{{Source: `/s1`, Target: `/d1`}}
	cases := map[string][]containermodel.LXCBindMount{
		`同源不同目标`: {{Source: `/s1`, Target: `/d2`}},
		`目标被占用`:  {{Source: `/s2`, Target: `/d1`}},
	}
	for name, desired := range cases {
		if _, err := planBindGroupApply(existing, desired); err == nil || !strings.Contains(err.Error(), `已`) {
			t.Fatalf(`%s 应返回冲突错误: %v`, name, err)
		}
	}
}
