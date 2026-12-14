// lxc_template_task_test.go 模板后台任务的基础校验与容量摘要。
package container

import (
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

func TestFormatLXCSize(t *testing.T) {
	cases := map[int64]string{
		512:                    `512 B`,
		1536:                   `1.5 KiB`,
		5 * 1024 * 1024:        `5.0 MiB`,
		3 * 1024 * 1024 * 1024: `3.00 GiB`,
	}
	for size, want := range cases {
		if got := formatLXCSize(size); got != want {
			t.Fatalf(`formatLXCSize(%d) = %q, want %q`, size, got, want)
		}
	}
}

func TestValidateContainerTemplateRejectsUnsafeNames(t *testing.T) {
	if err := lxcapi.ValidateContainerTemplate(lxcapi.TemplateContainerOptions{
		Name: `../evil`, TemplateName: `debian-clean`,
	}); err == nil || !strings.Contains(err.Error(), `容器名`) {
		t.Fatalf(`非法容器名应被拒绝: %v`, err)
	}
	if err := lxcapi.ValidateContainerTemplate(lxcapi.TemplateContainerOptions{
		Name: `debian13`, TemplateName: `../evil`,
	}); err == nil {
		t.Fatalf(`非法模板名应被拒绝`)
	}
}
