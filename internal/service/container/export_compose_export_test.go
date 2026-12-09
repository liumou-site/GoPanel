package container

import (
	"strings"
	"testing"
)

func TestExportFromComposeSourceKeepsOriginalContent(t *testing.T) {
	dir := t.TempDir()
	original := "# 这是注释\nservices:\n  web:\n    image: nginx:${TAG}\n    profiles: [prod]\n"
	file := writeTempFile(t, dir, "docker-compose.yml", original)
	writeTempFile(t, dir, ".env", "TAG=1.27\n")
	c := composeContainer(t, "shop-web-1", map[string]string{
		composeLabelProject:     `shop`,
		composeLabelService:     `web`,
		composeLabelWorkingDir:  dir,
		composeLabelConfigFiles: file,
	})

	got, ok := Svc.exportFromComposeSource(c)
	if !ok {
		t.Fatalf(`编排来源应走原文导出`)
	}
	if !strings.Contains(string(got.Content), original) {
		t.Fatalf(`原文未逐字保留:\n%s`, got.Content)
	}
	if !strings.Contains(string(got.Content), "compose 项目: shop") {
		t.Fatalf(`缺少来源注释:\n%s`, got.Content)
	}
	if strings.Compare(got.FileName, "shop-docker-compose.yml") != 0 {
		t.Fatalf(`文件名错误: %s`, got.FileName)
	}
	// 依赖 .env 时必须提示
	if !hasWarning(got.Warnings, ".env") {
		t.Fatalf(`应提示依赖变量文件: %v`, got.Warnings)
	}
}

func TestExportFromComposeSourceFallsBackWhenFileGone(t *testing.T) {
	c := composeContainer(t, "shop-web-1", map[string]string{
		composeLabelProject:     `shop`,
		composeLabelService:     `web`,
		composeLabelWorkingDir:  `/nope`,
		composeLabelConfigFiles: `/nope/compose.yml`,
	})
	if _, ok := Svc.exportFromComposeSource(c); ok {
		t.Fatalf(`编排文件不存在时应回退逐容器反推`)
	}
}

func TestMergeComposeFilesMarksSources(t *testing.T) {
	dir := t.TempDir()
	a := writeTempFile(t, dir, "a.yml", "services:\n  web:\n    image: nginx\n")
	b := writeTempFile(t, dir, "b.yml", "services:\n  db:\n    image: mysql\n")
	warnings := []string{}
	merged, ok := mergeComposeFiles([]string{a, b}, &warnings)
	if !ok {
		t.Fatalf(`合并失败`)
	}
	text := string(merged)
	for _, want := range []string{"来源文件 1/2: " + a, "来源文件 2/2: " + b, "image: nginx", "image: mysql"} {
		if !strings.Contains(text, want) {
			t.Fatalf(`合并结果缺少 %q:\n%s`, want, text)
		}
	}
}

func TestMergeComposeFilesAllUnreadable(t *testing.T) {
	warnings := []string{}
	if _, ok := mergeComposeFiles([]string{"/nope/a.yml"}, &warnings); ok {
		t.Fatalf(`全部不可读时应返回 false`)
	}
	if len(warnings) == 0 {
		t.Fatalf(`应记录告警`)
	}
}
