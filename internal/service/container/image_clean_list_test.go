// image_clean_list_test.go 镜像清理候选查询（ListCleanImages）与判定纯函数的单测。
package container

import (
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
)

// TestIsUntaggedImage 无标签（悬空）镜像判定。
func TestIsUntaggedImage(t *testing.T) {
	cases := []struct {
		name string
		tags []string
		want bool
	}{
		{`无标签`, nil, true},
		{`仅 none 标签`, []string{`<none>:<none>`}, true},
		{`多个 none 标签`, []string{`<none>:<none>`, `<none>:<none>`}, true},
		{`有正式标签`, []string{`nginx:1.27`}, false},
		{`混合含正式标签`, []string{`<none>:<none>`, `nginx:1.27`}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isUntaggedImage(tc.tags); got != tc.want {
				t.Errorf("isUntaggedImage(%v) = %v，期望 %v", tc.tags, got, tc.want)
			}
		})
	}
}

// TestNormalizeImageID ID 归一化：去 sha256: 前缀并转小写。
func TestNormalizeImageID(t *testing.T) {
	cases := map[string]string{
		`sha256:ABCDEF`: `abcdef`,
		`ABCDEF`:        `abcdef`,
		`sha256:abcdef`: `abcdef`,
		``:              ``,
	}
	for in, want := range cases {
		if got := normalizeImageID(in); strings.Compare(got, want) != 0 {
			t.Errorf("normalizeImageID(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestListCleanImages untagged / unused 两种模式的候选过滤与引用排除。
func TestListCleanImages(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/images/json`, http.StatusOK, []image.Summary{
		{ID: `sha256:aaaa`, RepoTags: []string{`<none>:<none>`}, Size: 100, Created: 100},
		{ID: `sha256:bbbb`, RepoTags: []string{`nginx:1.27`}, Size: 200, Created: 200},
		{ID: `sha256:cccc`, RepoTags: []string{`redis:7`}, Size: 300, Created: 300},
		{ID: `sha256:dddd`, RepoTags: nil, Size: 400, Created: 400},
		{ID: `sha256:eeee`, RepoTags: []string{`busybox:latest`}, Size: 500, Created: 500},
	})
	// cccc 被容器引用（带前缀），eeee 被容器引用（裸 ID，验证归一化匹配）
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{
		{ID: `x1`, Names: []string{`/db`}, ImageID: `sha256:cccc`},
		{ID: `x2`, Names: []string{`/job`}, ImageID: `eeee`},
	})
	s := &Service{}

	ids := func(items []CleanImageItem) map[string]bool {
		out := map[string]bool{}
		for _, it := range items {
			out[it.ID] = true
		}
		return out
	}

	// untagged：只留无标签且未被引用（aaaa、dddd）
	untagged, err := s.ListCleanImages(ImageCleanUntagged)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ListCleanImages(untagged) 不应报错: %v", err)
	}
	if untagged == nil {
		t.Fatal("成功时不应返回 nil 数据")
	}
	got := ids(untagged)
	if len(got) != 2 || !got[`sha256:aaaa`] || !got[`sha256:dddd`] {
		t.Errorf("untagged 候选 = %v，期望 [sha256:aaaa sha256:dddd]", got)
	}

	// unused：未被引用即可，不限标签（aaaa、bbbb、dddd）
	unused, err := s.ListCleanImages(ImageCleanUnused)
	if err != nil || unused == nil {
		t.Fatalf("ListCleanImages(unused) 异常: %v", err)
	}
	got = ids(unused)
	if len(got) != 3 || !got[`sha256:aaaa`] || !got[`sha256:bbbb`] || !got[`sha256:dddd`] {
		t.Errorf("unused 候选 = %v，期望 [sha256:aaaa sha256:bbbb sha256:dddd]", got)
	}

	// 候选字段映射：ID / 标签 / 创建时间
	for _, it := range untagged {
		if strings.Compare(it.ID, `sha256:aaaa`) == 0 {
			if len(it.Tags) != 1 || strings.Compare(it.Tags[0], `<none>:<none>`) != 0 || it.Created != 100 {
				t.Errorf("候选字段映射异常: %+v", it)
			}
		}
	}
}

// TestListCleanImagesEngineError 引擎报错时错误透传、数据为 nil。
func TestListCleanImagesEngineError(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/images/json`, http.StatusInternalServerError,
		map[string]string{`message`: `image list failed`})
	s := &Service{}

	rows, err := s.ListCleanImages(ImageCleanUntagged)
	if err == nil {
		t.Fatal("引擎报错时应返回错误")
	}
	if rows != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", rows)
	}
}
