// infra_images_test.go 镜像列表 / 删除经伪引擎的单测。
package container

import (
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/image"
)

// TestListImages 镜像列表：字段映射、关键字与悬空筛选。
func TestListImages(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/images/json`, http.StatusOK, []image.Summary{
		{ID: `sha256:aaaa`, RepoTags: []string{`nginx:1.27`}, Size: 100, Created: 111},
		{ID: `sha256:bbbb`, RepoTags: []string{`redis:7`, `redis:latest`}, Size: 200, Created: 222},
		{ID: `sha256:cccc`, RepoTags: nil, Size: 300, Created: 333},
	})
	s := &Service{}

	rows, err := s.ListImages(``, ``)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ListImages 不应报错: %v", err)
	}
	if rows == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	if len(rows) != 3 {
		t.Fatalf("应返回 3 条镜像，实际 %d", len(rows))
	}
	if strings.Compare(rows[0].ID, `sha256:aaaa`) != 0 || len(rows[0].Tags) != 1 || rows[0].SizeBytes != 100 || rows[0].Created != 111 {
		t.Errorf("字段映射异常: %+v", rows[0])
	}

	// 关键字过滤（大小写不敏感）
	rows, err = s.ListImages(`NGINX`, ``)
	if err != nil || rows == nil {
		t.Fatalf("关键字过滤异常: %v", err)
	}
	if len(rows) != 1 || strings.Compare(rows[0].ID, `sha256:aaaa`) != 0 {
		t.Errorf("关键字过滤 = %+v", rows)
	}

	// 悬空筛选：true 只留无标签，false 只留已打标签
	rows, _ = s.ListImages(``, `true`)
	if len(rows) != 1 || strings.Compare(rows[0].ID, `sha256:cccc`) != 0 {
		t.Errorf("dangling=true = %+v", rows)
	}
	rows, _ = s.ListImages(``, `false`)
	if len(rows) != 2 {
		t.Errorf("dangling=false = %+v", rows)
	}

	// 其它值不过滤
	rows, _ = s.ListImages(``, `whatever`)
	if len(rows) != 3 {
		t.Errorf("非布尔 dangling 不应过滤，实际 %+v", rows)
	}
}

// TestListImagesEngineError 引擎报错时错误透传、数据为 nil。
func TestListImagesEngineError(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/images/json`, http.StatusInternalServerError,
		map[string]string{`message`: `list failed`})
	s := &Service{}

	rows, err := s.ListImages(``, ``)
	if err == nil {
		t.Fatal("引擎报错时应返回错误")
	}
	if rows != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", rows)
	}
}

// TestRemoveImage 删除镜像：成功打 DELETE /images/{id}，失败透传。
func TestRemoveImage(t *testing.T) {
	f := newFakeEngine(t)
	f.handle(`DELETE`, `/images/old1`, func(w http.ResponseWriter, _ *http.Request) {
		// 引擎返回已删除的标签 / 摘要清单（JSON 数组）
		writeJSON(f.t, w, http.StatusOK, []any{})
	})
	f.handleJSON(`DELETE`, `/images/gone`, http.StatusNotFound,
		map[string]string{`message`: `No such image: gone`})
	s := &Service{}
	stubCollect(s)

	if err := s.RemoveImage(`old1`); err != nil {
		t.Fatalf("RemoveImage 不应报错: %v", err)
	}
	if last := f.lastRequest(); strings.Compare(last.Method, http.MethodDelete) != 0 || strings.Compare(last.Path, `/images/old1`) != 0 {
		t.Errorf("请求 = %s %s", last.Method, last.Path)
	}
	if err := s.RemoveImage(`gone`); err == nil {
		t.Error("引擎报错时应返回错误")
	}
}
