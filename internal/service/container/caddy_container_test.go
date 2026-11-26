// caddy_container_test.go 定位 Caddy 容器的纯逻辑测试。
package container

import (
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// sumContainerParams sumContainer 入参（容器列表项的构造要素）。
type sumContainerParams struct {
	id      string            // 容器 ID
	name    string            // 容器名（不带前导斜杠）
	image   string            // 镜像名
	labels  map[string]string // 容器标签（nil 表示无）
	project string            // compose project（非空时自动打标签）
}

// sumContainer 构造容器列表项；project 非空时自动打 compose project 标签。
func sumContainer(p *sumContainerParams) container.Summary {
	id, name, image, labels, project := p.id, p.name, p.image, p.labels, p.project
	if project != `` {
		if labels == nil {
			labels = map[string]string{}
		}
		labels[composeLabelProject] = project
	}
	return container.Summary{
		ID:     id,
		Names:  []string{`/` + name},
		Image:  image,
		Labels: labels,
		State:  `running`,
		Status: `Up`,
	}
}

func caddyLabel() map[string]string { return map[string]string{roleLabelKey: roleLabelCaddy} }

func TestPickCaddyExplicit(t *testing.T) {
	t.Setenv(envExplicitCaddy, `prod-caddy-1`)
	items := []container.Summary{
		sumContainer(&sumContainerParams{id: `c1`, name: `test-caddy-1`, image: `caddy:2.11.4`, labels: caddyLabel(), project: `test`}),
		sumContainer(&sumContainerParams{id: `c2`, name: `prod-caddy-1`, image: `caddy:2.11.4`, labels: caddyLabel(), project: `prod`}),
		sumContainer(&sumContainerParams{id: `c3`, name: `prod-gopanel-1`, image: `docker.cnb.cool/liumou_site/gopanel/backend:latest`, labels: nil, project: `prod`}),
	}
	got, err := pickCaddy(items, `test`)
	if err != nil {
		t.Fatalf(`pickCaddy 返回错误: %v`, err)
	}
	if got.ID != `c2` || got.Name != `prod-caddy-1` || got.MatchVia != matchExplicit {
		t.Fatalf(`精确指定结果不符: %+v`, got)
	}
	// 精确指定忽略 project 参数
	if got.Project != `test` {
		t.Fatalf(`精确指定不应受 project 影响: %+v`, got)
	}
}

func TestPickCaddyExplicitNotFound(t *testing.T) {
	t.Setenv(envExplicitCaddy, `no-such-container`)
	items := []container.Summary{
		sumContainer(&sumContainerParams{id: `c1`, name: `test-caddy-1`, image: `caddy:2.11.4`, labels: caddyLabel(), project: `test`}),
	}
	if _, err := pickCaddy(items, `test`); err == nil {
		t.Fatal(`精确指定不存在的容器应报错，实际未报错`)
	} else if !strings.Contains(err.Error(), envExplicitCaddy) {
		t.Fatalf(`报错应提及 %s，实际: %v`, envExplicitCaddy, err)
	}
}

func TestPickCaddyByLabel(t *testing.T) {
	t.Setenv(envExplicitCaddy, ``)
	items := []container.Summary{
		sumContainer(&sumContainerParams{id: `c1`, name: `gopanel-caddy-1`, image: `caddy:2.11.4`, labels: caddyLabel(), project: `gopanel`}),
		sumContainer(&sumContainerParams{id: `c2`, name: `gopanel-backend-1`, image: `docker.cnb.cool/liumou_site/gopanel/backend:latest`, labels: nil, project: `gopanel`}),
	}
	got, err := pickCaddy(items, `gopanel`)
	if err != nil {
		t.Fatalf(`pickCaddy 返回错误: %v`, err)
	}
	if got.ID != `c1` || got.MatchVia != matchLabel {
		t.Fatalf(`标签匹配结果不符: %+v`, got)
	}
}

func TestPickCaddyByLabelAmbiguous(t *testing.T) {
	t.Setenv(envExplicitCaddy, ``)
	items := []container.Summary{
		sumContainer(&sumContainerParams{id: `c1`, name: `gopanel-caddy-1`, image: `caddy:2.11.4`, labels: caddyLabel(), project: `gopanel`}),
		sumContainer(&sumContainerParams{id: `c2`, name: `gopanel-caddy-2`, image: `caddy:2.11.4`, labels: caddyLabel(), project: `gopanel`}),
	}
	if _, err := pickCaddy(items, `gopanel`); err == nil {
		t.Fatal(`同 project 多个角色标签容器应报歧义，实际未报错`)
	}
}

func TestPickCaddyByImageFallback(t *testing.T) {
	t.Setenv(envExplicitCaddy, ``)
	// 老编排未打角色标签：project 内唯一 caddy 镜像 → 镜像回退
	items := []container.Summary{
		sumContainer(&sumContainerParams{id: `c1`, name: `gopanel-caddy-1`, image: `caddy:2-alpine`, labels: nil, project: `gopanel`}),
		sumContainer(&sumContainerParams{id: `c2`, name: `gopanel-backend-1`, image: `docker.cnb.cool/liumou_site/gopanel/backend:latest`, labels: nil, project: `gopanel`}),
	}
	got, err := pickCaddy(items, `gopanel`)
	if err != nil {
		t.Fatalf(`pickCaddy 返回错误: %v`, err)
	}
	if got.ID != `c1` || got.MatchVia != matchImage {
		t.Fatalf(`镜像回退结果不符: %+v`, got)
	}
}

func TestPickCaddyByImageAmbiguous(t *testing.T) {
	t.Setenv(envExplicitCaddy, ``)
	items := []container.Summary{
		sumContainer(&sumContainerParams{id: `c1`, name: `gopanel-caddy-1`, image: `caddy:2.11.4`, labels: nil, project: `gopanel`}),
		sumContainer(&sumContainerParams{id: `c2`, name: `other-caddy-1`, image: `caddy:2-alpine`, labels: nil, project: `gopanel`}),
	}
	if _, err := pickCaddy(items, `gopanel`); err == nil {
		t.Fatal(`同 project 多个 caddy 镜像容器应报歧义，实际未报错`)
	}
}

func TestPickCaddyProjectIsolation(t *testing.T) {
	t.Setenv(envExplicitCaddy, ``)
	// 其它 project 的 caddy 容器不得串到本 project
	items := []container.Summary{
		sumContainer(&sumContainerParams{id: `c1`, name: `test-caddy-1`, image: `caddy:2.11.4`, labels: caddyLabel(), project: `test`}),
		sumContainer(&sumContainerParams{id: `c2`, name: `prod-caddy-1`, image: `caddy:2.11.4`, labels: caddyLabel(), project: `prod`}),
	}
	if _, err := pickCaddy(items, `prod`); err != nil {
		t.Fatalf(`project 过滤后应命中 prod 的 caddy: %v`, err)
	}
	// 本 project 无 caddy 时不得借用其它 project 的容器
	if _, err := pickCaddy(items, `nonexistent`); err == nil {
		t.Fatal(`无本 project caddy 时应报未找到，实际未报错`)
	}
}

func TestPickCaddyNotFount(t *testing.T) {
	t.Setenv(envExplicitCaddy, ``)
	items := []container.Summary{
		sumContainer(&sumContainerParams{id: `c1`, name: `gopanel-backend-1`, image: `docker.cnb.cool/liumou_site/gopanel/backend:latest`, labels: nil, project: `gopanel`}),
	}
	if _, err := pickCaddy(items, `gopanel`); err == nil {
		t.Fatal(`project 内无 caddy 应报未找到，实际未报错`)
	}
}
