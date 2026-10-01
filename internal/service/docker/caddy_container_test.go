// caddy_container_test.go 定位 Caddy 容器的纯逻辑测试。
package docker

import (
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// sumContainer 构造容器列表项；project 非空时自动打 compose project 标签。
func sumContainer(id, name, image string, labels map[string]string, project string) container.Summary {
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
		sumContainer(`c1`, `test-caddy-1`, `caddy:2.11.4`, caddyLabel(), `test`),
		sumContainer(`c2`, `prod-caddy-1`, `caddy:2.11.4`, caddyLabel(), `prod`),
		sumContainer(`c3`, `prod-gopanel-1`, `docker.cnb.cool/liumou_site/gopanel/backend:latest`, nil, `prod`),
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
		sumContainer(`c1`, `test-caddy-1`, `caddy:2.11.4`, caddyLabel(), `test`),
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
		sumContainer(`c1`, `gopanel-caddy-1`, `caddy:2.11.4`, caddyLabel(), `gopanel`),
		sumContainer(`c2`, `gopanel-backend-1`, `docker.cnb.cool/liumou_site/gopanel/backend:latest`, nil, `gopanel`),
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
		sumContainer(`c1`, `gopanel-caddy-1`, `caddy:2.11.4`, caddyLabel(), `gopanel`),
		sumContainer(`c2`, `gopanel-caddy-2`, `caddy:2.11.4`, caddyLabel(), `gopanel`),
	}
	if _, err := pickCaddy(items, `gopanel`); err == nil {
		t.Fatal(`同 project 多个角色标签容器应报歧义，实际未报错`)
	}
}

func TestPickCaddyByImageFallback(t *testing.T) {
	t.Setenv(envExplicitCaddy, ``)
	// 老编排未打角色标签：project 内唯一 caddy 镜像 → 镜像回退
	items := []container.Summary{
		sumContainer(`c1`, `gopanel-caddy-1`, `caddy:2-alpine`, nil, `gopanel`),
		sumContainer(`c2`, `gopanel-backend-1`, `docker.cnb.cool/liumou_site/gopanel/backend:latest`, nil, `gopanel`),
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
		sumContainer(`c1`, `gopanel-caddy-1`, `caddy:2.11.4`, nil, `gopanel`),
		sumContainer(`c2`, `other-caddy-1`, `caddy:2-alpine`, nil, `gopanel`),
	}
	if _, err := pickCaddy(items, `gopanel`); err == nil {
		t.Fatal(`同 project 多个 caddy 镜像容器应报歧义，实际未报错`)
	}
}

func TestPickCaddyProjectIsolation(t *testing.T) {
	t.Setenv(envExplicitCaddy, ``)
	// 其它 project 的 caddy 容器不得串到本 project
	items := []container.Summary{
		sumContainer(`c1`, `test-caddy-1`, `caddy:2.11.4`, caddyLabel(), `test`),
		sumContainer(`c2`, `prod-caddy-1`, `caddy:2.11.4`, caddyLabel(), `prod`),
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
		sumContainer(`c1`, `gopanel-backend-1`, `docker.cnb.cool/liumou_site/gopanel/backend:latest`, nil, `gopanel`),
	}
	if _, err := pickCaddy(items, `gopanel`); err == nil {
		t.Fatal(`project 内无 caddy 应报未找到，实际未报错`)
	}
}
