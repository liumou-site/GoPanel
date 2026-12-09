// compose_projects_test.go 编排项目聚合（含创建时间）与排序纯函数测试。
package container

import (
	"reflect"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// composeSummarySpec 构造 compose 容器列表项的参数（状态默认 running）。
type composeSummarySpec struct {
	id      string
	project string
	service string
	state   container.ContainerState
	configs string
	created int64
}

// composeSummary 构造一条带 compose project 标签的容器列表项。
func composeSummary(spec composeSummarySpec) container.Summary {
	if strings.Compare(string(spec.state), ``) == 0 {
		spec.state = `running`
	}
	labels := map[string]string{composeLabelProject: spec.project}
	if strings.Compare(spec.service, ``) != 0 {
		labels[composeLabelService] = spec.service
	}
	if strings.Compare(spec.configs, ``) != 0 {
		labels[composeLabelConfigFiles] = spec.configs
	}
	return container.Summary{
		ID:      spec.id,
		Names:   []string{`/` + spec.id},
		Labels:  labels,
		State:   spec.state,
		Created: spec.created,
	}
}

func TestAccumulateComposeProjectsGroupsAndSkipsNonCompose(t *testing.T) {
	items := []container.Summary{
		composeSummary(composeSummarySpec{id: `shop-web-1`, project: `shop`, service: `web`, configs: `/srv/shop/compose.yml`, created: 100}),
		composeSummary(composeSummarySpec{id: `shop-db-1`, project: `shop`, service: `db`, state: `exited`, configs: `/srv/shop/compose.yml,/srv/shop/override.yml`, created: 200}),
		composeSummary(composeSummarySpec{id: `shop-web-2`, project: `shop`, service: `web`, configs: `/srv/shop/compose.yml`, created: 300}), // web 重建过，更新创建时间
		composeSummary(composeSummarySpec{id: `blog-app-1`, project: `blog`, service: `app`, configs: `a.yml,b.yml`, created: 150}),
		{ID: `plain`, Names: []string{`/plain`}, Labels: map[string]string{`app`: `web`}, State: `running`, Created: 999}, // 非编排容器
	}
	out := accumulateComposeProjects(items)
	if len(out) != 2 {
		t.Fatalf(`应聚合出 2 个项目，实际 %d 个: %+v`, len(out), out)
	}
	// blog 最新容器 150 < shop 最新容器 300，倒序后 shop 应在前面
	if strings.Compare(out[0].Name, `shop`) != 0 || strings.Compare(out[1].Name, `blog`) != 0 {
		t.Fatalf(`应按最新容器创建时间倒序：[shop, blog]，实际 %+v`, namesOf(out))
	}
	shop := out[0]
	if shop.ContainerCount != 3 || shop.RunningCount != 2 || strings.Compare(shop.Status, `partial`) != 0 {
		t.Fatalf(`shop 聚合错误: %+v`, shop)
	}
	if shop.CreatedAt != 300 {
		t.Fatalf(`shop.CreatedAt 应取组内最大创建时间 300，实际 %d`, shop.CreatedAt)
	}
	if want := []string{`/srv/shop/compose.yml`, `/srv/shop/override.yml`}; !reflect.DeepEqual(shop.ConfigFiles, want) {
		t.Fatalf(`配置去重+排序不符，期望 %v 实际 %v`, want, shop.ConfigFiles)
	}
	if want := []string{`db`, `web`}; !reflect.DeepEqual(shop.Services, want) {
		t.Fatalf(`服务去重+排序不符，期望 %v 实际 %v`, want, shop.Services)
	}
	if blog := out[1]; blog.CreatedAt != 150 || strings.Compare(blog.Status, `running`) != 0 || blog.RunningCount != 1 || blog.ContainerCount != 1 {
		t.Fatalf(`blog 聚合错误: %+v`, blog)
	}
}

func TestAccumulateComposeProjectsAllStopped(t *testing.T) {
	out := accumulateComposeProjects([]container.Summary{
		composeSummary(composeSummarySpec{id: `a-1`, project: `alpha`, service: `x`, state: `exited`, configs: `compose.yml`, created: 10}),
		composeSummary(composeSummarySpec{id: `a-2`, project: `alpha`, service: `y`, state: `exited`, configs: `compose.yml`, created: 20}),
	})
	if len(out) != 1 {
		t.Fatalf(`应聚合出 1 个项目，实际 %d`, len(out))
	}
	if strings.Compare(out[0].Status, `stopped`) != 0 || out[0].RunningCount != 0 || out[0].CreatedAt != 20 {
		t.Fatalf(`全停止项目状态/统计错误: %+v`, out[0])
	}
}

func TestAccumulateComposeProjectsSortNewestFirst(t *testing.T) {
	out := accumulateComposeProjects([]container.Summary{
		composeSummary(composeSummarySpec{id: `c1`, project: `old`, service: `s`, configs: `compose.yml`, created: 100}),
		composeSummary(composeSummarySpec{id: `c2`, project: `new`, service: `s`, configs: `compose.yml`, created: 900}),
		composeSummary(composeSummarySpec{id: `c3`, project: `mid`, service: `s`, configs: `compose.yml`, created: 500}),
	})
	want := []string{`new`, `mid`, `old`}
	if got := namesOf(out); !reflect.DeepEqual(got, want) {
		t.Fatalf(`应按创建时间倒序排序，期望 %v 实际 %v`, want, got)
	}
}

func TestAccumulateComposeProjectsTieBreaksByName(t *testing.T) {
	// 两项目最新容器创建时间相同：按项目名升序稳定排序
	out := accumulateComposeProjects([]container.Summary{
		composeSummary(composeSummarySpec{id: `z-1`, project: `zeta`, service: `s`, configs: `compose.yml`, created: 100}),
		composeSummary(composeSummarySpec{id: `a-1`, project: `alpha`, service: `s`, configs: `compose.yml`, created: 100}),
	})
	want := []string{`alpha`, `zeta`}
	if got := namesOf(out); !reflect.DeepEqual(got, want) {
		t.Fatalf(`时间相同时应按项目名升序，期望 %v 实际 %v`, want, got)
	}
}

// namesOf 取项目名的切片（断言辅助）。
func namesOf(in []ComposeItem) []string {
	out := make([]string, 0, len(in))
	for _, it := range in {
		out = append(out, it.Name)
	}
	return out
}
