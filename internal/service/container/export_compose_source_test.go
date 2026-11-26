package container

import (
	"path/filepath"
	"testing"
)

func TestResolveComposeSourceKeepsExistingFilesOnly(t *testing.T) {
	dir := t.TempDir()
	live := writeTempFile(t, dir, "docker-compose.yml", "services:\n  web:\n    image: nginx\n")
	c := composeContainer(t, "shop-web-1", map[string]string{
		composeLabelProject:     `shop`,
		composeLabelService:     `web`,
		composeLabelWorkingDir:  dir,
		composeLabelConfigFiles: `/gone/missing.yml,` + live,
	})
	src := Svc.resolveComposeSource(c)
	if len(src.Files) != 1 || src.Files[0] != normalizeComposePath(live) {
		t.Fatalf(`应只保留存在的编排文件: %v`, src.Files)
	}
}

func TestResolveComposeSourceWorkingDirFallback(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "compose.yaml", "services: {}\n")
	// 标签缺 working_dir 时用编排文件所在目录兜底
	c := composeContainer(t, "shop-web-1", map[string]string{
		composeLabelProject:     `shop`,
		composeLabelService:     `web`,
		composeLabelConfigFiles: filepath.Join(dir, "compose.yaml"),
	})
	src := Svc.resolveComposeSource(c)
	if src.WorkingDir != dir {
		t.Fatalf(`工作目录应回退为文件目录，实际 %s`, src.WorkingDir)
	}
	if len(src.Files) != 1 {
		t.Fatalf(`应命中存在的编排文件: %v`, src.Files)
	}
}

func TestContainerComposeSourceFromLabels(t *testing.T) {
	src := containerComposeSource(map[string]string{
		composeLabelProject:     "shop",
		composeLabelService:     "web",
		composeLabelWorkingDir:  "/srv/shop",
		composeLabelConfigFiles: "/srv/shop/docker-compose.yml",
	})
	if !src.FromCompose {
		t.Fatalf(`应识别为编排来源: %+v`, src)
	}
	if src.Project != "shop" || src.WorkingDir != "/srv/shop" {
		t.Fatalf(`项目信息解析错误: %+v`, src)
	}
}

func TestContainerComposeSourceIgnoresRunOneoff(t *testing.T) {
	// docker compose run 的一次性容器不参与编排导出
	src := containerComposeSource(map[string]string{
		composeLabelProject: `shop`,
		composeLabelService: `task`,
		composeLabelOneoff:  `True`,
	})
	if src.FromCompose {
		t.Fatalf(`oneoff 容器不应视为编排来源: %+v`, src)
	}
}

func TestContainerComposeSourceWithoutLabels(t *testing.T) {
	for _, labels := range []map[string]string{nil, {"app": "web"}, {composeLabelProject: "shop"}} {
		if src := containerComposeSource(labels); src.FromCompose {
			t.Fatalf(`缺少项目/服务标签不应识别为编排来源: %v`, labels)
		}
	}
}

func TestSourceLabelShortPrefixFallback(t *testing.T) {
	// 部分客户端写的是短前缀 compose.project
	got := sourceLabel(map[string]string{`compose.project`: `shop`}, composeLabelProject)
	if got != `shop` {
		t.Fatalf(`短前缀兜底失败: %q`, got)
	}
}

func TestConfigFileCandidates(t *testing.T) {
	got := configFileCandidates(map[string]string{
		composeLabelConfigFiles: `/srv/a.yml, /srv/b.yml`,
	}, `/srv`)
	want := []string{
		`/srv/a.yml`, `/srv/b.yml`,
		`/srv/compose.yaml`, `/srv/compose.yml`,
		`/srv/docker-compose.yaml`, `/srv/docker-compose.yml`,
	}
	if len(got) != len(want) {
		t.Fatalf(`候选文件数量错误: %v`, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf(`候选文件顺序错误: %v 期望 %v`, got, want)
		}
	}
}
