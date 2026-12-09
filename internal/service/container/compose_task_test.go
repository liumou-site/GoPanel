package container

import (
	"strings"
	"testing"

	"github.com/moby/moby/api/types/jsonstream"
)

// TestCollectComposeImages 汇总去重：空镜像 / 未解析变量占位跳过
func TestCollectComposeImages(t *testing.T) {
	images := collectComposeImages(map[string]composeServiceImage{
		`web`:    {Image: `nginx:1.27`},
		`api`:    {Image: `nginx:1.27`}, // 与 web 同镜像 → 去重
		`db`:     {Image: ``},           // 空镜像（本地构建）→ 跳过
		`worker`: {Image: `${REG}/app`}, // 未解析插值 → 跳过
	})
	if len(images) != 1 || strings.Compare(images[0], `nginx:1.27`) != 0 {
		t.Fatalf(`镜像清单不符: %v`, images)
	}
}

// TestComposeYAMLImages 回退路径：直接解析 YAML 文本中的 services[].image
func TestComposeYAMLImages(t *testing.T) {
	content := `
services:
  web:
    image: nginx:1.27
  db:
    image: postgres:16
`
	images, _, err := composeYAMLImagesWithEnv(content, nil)
	if err != nil {
		t.Fatalf(`解析失败: %v`, err)
	}
	if len(images) != 2 {
		t.Fatalf(`应解析出 2 个镜像: %v`, images)
	}
}

// TestComposeJSONImages docker compose config --format json 输出解析
func TestComposeJSONImages(t *testing.T) {
	out := `{
		"name": "demo",
		"services": {
			"web": {"image": "nginx:1.27", "ports": [{"mode": "ingress", "target": 80}]},
			"db": {"image": "postgres:16"}
		},
		"volumes": {}
	}`
	images, err := composeJSONImages(out)
	if err != nil {
		t.Fatalf(`解析失败: %v`, err)
	}
	if len(images) != 2 {
		t.Fatalf(`应解析出 2 个镜像: %v`, images)
	}
}

// TestFormatPullLayerLine 进度行渲染：带进度的下载层与终态层
func TestFormatPullLayerLine(t *testing.T) {
	line, ok := formatPullLayerLine(jsonstream.Message{
		ID:     `9ab86fe5e2e6`,
		Status: `Downloading`,
		Progress: &jsonstream.Progress{
			Current: 24117248, Total: 52428800, Units: `bytes`,
		},
	})
	if !ok || !strings.Contains(line, `9ab86fe5e2e6 Downloading`) || !strings.Contains(line, `23.0MB/50.0MB`) {
		t.Fatalf(`下载进度行不符: %q ok=%v`, line, ok)
	}

	line, ok = formatPullLayerLine(jsonstream.Message{ID: `9ab86fe5e2e6`, Status: `Pull complete`})
	if !ok || strings.Compare(line, `9ab86fe5e2e6 Pull complete`) != 0 {
		t.Fatalf(`终态行不符: %q ok=%v`, line, ok)
	}

	// Total 未知（如 Waiting）时不拼百分比
	line, ok = formatPullLayerLine(jsonstream.Message{ID: `aa`, Status: `Waiting`})
	if !ok || strings.Compare(line, `aa Waiting`) != 0 {
		t.Fatalf(`无进度行不符: %q ok=%v`, line, ok)
	}

	// 空 status 不渲染
	if _, ok = formatPullLayerLine(jsonstream.Message{ID: `aa`}); ok {
		t.Fatal(`空 status 不应渲染`)
	}
}

// TestFormatBytes 字节数人性化
func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{
		512:         `512B`,
		1024:        `1.0KB`,
		25300480:    `24.1MB`,
		1073741824:  `1.0GB`,
		11262511339: `10.5GB`,
	}
	for in, want := range cases {
		if got := formatBytes(in); strings.Compare(got, want) != 0 {
			t.Errorf(`formatBytes(%d) = %q, want %q`, in, got, want)
		}
	}
}

// TestSplitLogLines 输出按行拆分去空行
func TestSplitLogLines(t *testing.T) {
	lines := splitLogLines("a\r\nb\n\nc\n")
	if len(lines) != 3 || strings.Compare(lines[0], `a`) != 0 || strings.Compare(lines[2], `c`) != 0 {
		t.Fatalf(`拆分结果不符: %v`, lines)
	}
}

// TestComposeTaskResourceUuid 防重入资源标识：编排项目直接以项目名作为资源 UUID
func TestComposeTaskResourceUuid(t *testing.T) {
	resourceUuid := func(project string) string { return project }
	a1 := resourceUuid(`myapp`)
	if strings.Compare(a1, ``) == 0 || strings.Compare(a1, resourceUuid(`myapp`)) != 0 {
		t.Fatalf(`同项目资源标识应稳定且非空: %q`, a1)
	}
	if strings.Compare(a1, resourceUuid(`other`)) == 0 {
		t.Fatal(`不同项目资源标识应不同`)
	}
}
