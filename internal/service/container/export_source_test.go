package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// writeTempFile 在临时目录写文件（测试辅助）。
func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf(`建目录失败: %v`, err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf(`写文件失败: %v`, err)
	}
	return path
}

// composeContainer 构造一个由 compose 创建的容器详情。
func composeContainer(t *testing.T, name string, labels map[string]string) *container.InspectResponse {
	t.Helper()
	return &container.InspectResponse{
		ID:         "abc1234567890def",
		Name:       `/` + name,
		Config:     &container.Config{Image: "nginx:1.27", Labels: labels},
		HostConfig: &container.HostConfig{},
	}
}

// TestProjectEnvFilesDedupe 编排项目 .env 只取一份。
func TestProjectEnvFilesDedupe(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "compose.yaml", "services: {}\n")
	writeTempFile(t, dir, ".env", "A=1\n")
	src := &composeSource{
		Project:    `shop`,
		WorkingDir: dir,
		Files:      []string{filepath.Join(dir, "compose.yaml")},
		Services:   map[string]string{},
	}
	got := projectEnvFiles(src)
	if len(got) != 1 || strings.Compare(filepath.Base(got[0]), ".env") != 0 {
		t.Fatalf(`应只返回一份 .env: %v`, got)
	}
}

func TestSourceArchiveBaseSanitizes(t *testing.T) {
	got := sourceArchiveBase(&composeSource{Project: `my shop/proj`, Services: map[string]string{}})
	if strings.Compare(got, `my-shop-proj`) != 0 {
		t.Fatalf(`项目名安全化错误: %s`, got)
	}
	if empty := sourceArchiveBase(&composeSource{Services: map[string]string{}}); strings.Compare(empty, `gopanel-compose`) != 0 {
		t.Fatalf(`缺省名错误: %s`, empty)
	}
}

func TestProjectGroupKeySeparatesProjects(t *testing.T) {
	mk := func(project string) *container.InspectResponse {
		return composeContainer(t, project+`-web-1`, map[string]string{
			composeLabelProject: project,
			composeLabelService: `web`,
		})
	}
	if strings.Compare(projectGroupKey(mk(`shop`)), projectGroupKey(mk(`blog`))) == 0 {
		t.Fatalf(`不同项目不应同组`)
	}
	if strings.Compare(projectGroupKey(mk(`shop`)), projectGroupKey(mk(`shop`))) != 0 {
		t.Fatalf(`同项目应同组`)
	}
	// 无编排标签的容器各自成组
	plain := &container.InspectResponse{ID: "ffffffffffff", Name: "/plain", Config: &container.Config{}}
	if !strings.HasPrefix(projectGroupKey(plain), `single:`) {
		t.Fatalf(`非编排容器应单独成组: %s`, projectGroupKey(plain))
	}
}

func TestWriteComposeProjectEntryPacksYmlAndEnv(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "docker-compose.yml", "services:\n  web:\n    image: nginx\n")
	writeTempFile(t, dir, ".env", "TAG=1.27\n")
	c := composeContainer(t, "shop-web-1", map[string]string{
		composeLabelProject:     `shop`,
		composeLabelService:     `web`,
		composeLabelWorkingDir:  dir,
		composeLabelConfigFiles: filepath.Join(dir, "docker-compose.yml"),
	})
	result := &FullExportResult{}
	z := newTestZip()
	covered, ok := writeComposeProjectEntry(z.zw, Svc.resolveComposeSource(c), []*container.InspectResponse{c}, result)
	if !ok {
		t.Fatalf(`项目原文导出应成功`)
	}
	files := z.finish(t)
	if len(covered) != 1 || strings.Compare(covered[0], "shop-web-1") != 0 {
		t.Fatalf(`覆盖容器记录错误: %v`, covered)
	}
	if _, ok := files["compose/shop/shop-docker-compose.yml"]; !ok {
		t.Fatalf(`缺少编排文件条目: %v`, keysOf(files))
	}
	env, ok := files["compose/shop/.env"]
	if !ok || !strings.Contains(env, "TAG=1.27") {
		t.Fatalf(`缺少 .env 条目: %v`, keysOf(files))
	}
}

// hasWarning 判断告警列表里是否含某关键字。
func hasWarning(warnings []string, keyword string) bool {
	for _, w := range warnings {
		if strings.Contains(w, keyword) {
			return true
		}
	}
	return false
}

func TestFullExportGroupsSameProjectOnce(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "docker-compose.yml", "services:\n  web:\n    image: nginx\n  db:\n    image: mysql\n")
	writeTempFile(t, dir, ".env", "TAG=1.27\n")
	labels := map[string]string{
		composeLabelProject:     `shop`,
		composeLabelWorkingDir:  dir,
		composeLabelConfigFiles: filepath.Join(dir, "docker-compose.yml"),
	}
	web := composeContainer(t, "shop-web-1", mergeLabels(labels, composeLabelService, `web`))
	db := composeContainer(t, "shop-db-1", mergeLabels(labels, composeLabelService, `db`))
	if strings.Compare(projectGroupKey(web), projectGroupKey(db)) != 0 {
		t.Fatalf(`同项目容器应归为一组`)
	}
	// 同项目两个容器只应产生一份编排文件 + 一份 .env
	result := &FullExportResult{}
	z := newTestZip()
	covered, ok := writeComposeProjectEntry(z.zw, Svc.resolveComposeSource(web),
		[]*container.InspectResponse{web, db}, result)
	if !ok || len(covered) != 2 {
		t.Fatalf(`项目导出应覆盖两个容器: ok=%v covered=%v`, ok, covered)
	}
	files := z.finish(t)
	ymlCount := 0
	for name := range files {
		if strings.HasSuffix(name, ".yml") {
			ymlCount++
		}
	}
	if ymlCount != 1 {
		t.Fatalf(`同项目不应重复导出编排文件: %v`, keysOf(files))
	}
	body := files["compose/shop/shop-docker-compose.yml"]
	for _, want := range []string{"image: nginx", "image: mysql"} {
		if !strings.Contains(body, want) {
			t.Fatalf(`编排原文未完整保留 %q:\n%s`, want, body)
		}
	}
}

// mergeLabels 复制标签并追加一项（测试辅助，避免共享 map 串改）。
func mergeLabels(base map[string]string, key, value string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	out[key] = value
	return out
}
