// export_full_test.go 容器配置导出（单容器 / 全量 ZIP）经伪引擎的单测。
package container

import (
	"archive/zip"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// composeFixtureInspect 带编排标签的容器详情（指向工作目录下的 compose.yml）。
// 容器名按 demo-<service> 约定生成，控制参数个数（规范上限 4 个）。
func composeFixtureInspect(t *testing.T, id, service, workDir string) *container.InspectResponse {
	t.Helper()
	inspect := sampleInspect(t)
	inspect.ID = id
	inspect.Name = `/demo-` + service
	inspect.Config.Labels = map[string]string{
		composeLabelProject:     `demo`,
		composeLabelService:     service,
		composeLabelConfigFiles: filepath.Join(workDir, `compose.yml`),
		composeLabelWorkingDir:  workDir,
	}
	return inspect
}

// writeComposeFixture 在临时目录写一份可读的编排文件，返回工作目录。
func writeComposeFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	content := "services:\n  web:\n    image: nginx:1.27\n"
	if err := os.WriteFile(filepath.Join(dir, `compose.yml`), []byte(content), 0o644); err != nil {
		t.Fatalf("写编排夹具失败: %v", err)
	}
	return dir
}

// TestExportComposeDerived 非编排容器逐容器反推 compose（derived）。
func TestExportComposeDerived(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/web-demo/json`, http.StatusOK, sampleInspect(t))
	s := &Service{}

	res, err := s.ExportCompose(`web-demo`)
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ExportCompose 不应报错: %v", err)
	}
	if res == nil {
		t.Fatal("导出成功时不应返回 nil 数据")
	}
	if strings.Compare(string(res.Source), string(SourceDerived)) != 0 {
		t.Errorf("Source = %q，期望 %q", res.Source, SourceDerived)
	}
	if strings.Compare(res.FileName, `web-demo-compose.yml`) != 0 {
		t.Errorf("FileName = %q", res.FileName)
	}
	text := string(res.Content)
	if !strings.Contains(text, `nginx:1.27`) || !strings.Contains(text, `GoPanel`) {
		t.Errorf("导出内容缺少镜像或导出标记:\n%s", text)
	}
}

// TestExportComposeSource 编排容器导出原始编排文件（含全部服务），而非仅本容器。
func TestExportComposeSource(t *testing.T) {
	f := newFakeEngine(t)
	dir := writeComposeFixture(t)
	inspect := composeFixtureInspect(t, `aaaa11111111`, `web`, dir)
	f.handleJSON(`GET`, `/containers/aaaa11111111/json`, http.StatusOK, inspect)
	s := &Service{}

	res, err := s.ExportCompose(`aaaa11111111`)
	if err != nil || res == nil {
		t.Fatalf("ExportCompose 异常: %v", err)
	}
	if strings.Compare(string(res.Source), string(SourceCompose)) != 0 {
		t.Errorf("Source = %q，期望 %q", res.Source, SourceCompose)
	}
	if !strings.HasSuffix(res.FileName, `.yml`) {
		t.Errorf("FileName = %q，应为 .yml", res.FileName)
	}
	text := string(res.Content)
	if !strings.Contains(text, `image: nginx:1.27`) || !strings.Contains(text, `services:`) {
		t.Errorf("应导出原始编排内容:\n%s", text)
	}
	// 工作目录信息以告警形式给出（不在文件内容里）
	if !strings.Contains(strings.Join(res.Warnings, "\n"), `原始工作目录`) {
		t.Errorf("应包含工作目录告警，实际 %v", res.Warnings)
	}
}

// TestExportComposeEngineError 引擎查询失败时错误透传。
func TestExportComposeEngineError(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/gone/json`, http.StatusNotFound,
		map[string]string{`message`: `No such container: gone`})
	s := &Service{}

	res, err := s.ExportCompose(`gone`)
	if err == nil {
		t.Fatal("引擎报错时应返回错误")
	}
	if res != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", res)
	}
}

// TestExportAllCompose 全量导出：同项目合并、独立容器逐个导出、失败容器记 Skipped。
func TestExportAllCompose(t *testing.T) {
	f := newFakeEngine(t)
	dir := writeComposeFixture(t)
	solo := sampleInspect(t) // 无编排标签 → 逐容器反推
	solo.ID = `cccc33333333`
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{
		{ID: `aaaa11111111`, Names: []string{`/demo-web`}},
		{ID: `bbbb22222222`, Names: []string{`/demo-db`}},
		{ID: `cccc33333333`, Names: []string{`/web-demo`}},
		{ID: `dddd44444444`, Names: []string{`/broken`}},
	})
	f.handleJSON(`GET`, `/containers/aaaa11111111/json`, http.StatusOK,
		composeFixtureInspect(t, `aaaa11111111`, `web`, dir))
	f.handleJSON(`GET`, `/containers/bbbb22222222/json`, http.StatusOK,
		composeFixtureInspect(t, `bbbb22222222`, `db`, dir))
	f.handleJSON(`GET`, `/containers/cccc33333333/json`, http.StatusOK, solo)
	f.handleJSON(`GET`, `/containers/dddd44444444/json`, http.StatusInternalServerError,
		map[string]string{`message`: `inspect failed`})
	s := &Service{}

	res, err := s.ExportAllCompose()
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ExportAllCompose 不应报错: %v", err)
	}
	if res == nil {
		t.Fatal("导出成功时不应返回 nil 数据")
	}
	if res.Count != 3 {
		t.Errorf("导出容器数 = %d，期望 3", res.Count)
	}
	if len(res.Projects) != 1 || res.Projects[0].Count != 2 {
		t.Errorf("项目统计 = %+v，期望 1 个项目含 2 个容器", res.Projects)
	}
	// inspect 失败的容器记 Skipped，不中断整体
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0], `读取配置失败`) {
		t.Errorf("Skipped = %v，期望含读取配置失败", res.Skipped)
	}
	if len(res.Content) == 0 {
		t.Fatal("应生成 ZIP 内容")
	}

	// 校验 ZIP 结构：清单 + 编排项目目录 + 独立容器 yml
	zr, zerr := zip.NewReader(bytes.NewReader(res.Content), int64(len(res.Content)))
	if zerr != nil {
		t.Fatalf("ZIP 解析失败: %v", zerr)
	}
	names := map[string]bool{}
	for _, file := range zr.File {
		names[file.Name] = true
	}
	if !names[zipManifestName] {
		t.Errorf("ZIP 缺少清单 %s，实际 %v", zipManifestName, names)
	}
	var sawProject, sawSolo bool
	for name := range names {
		if strings.HasPrefix(name, `compose/demo/`) {
			sawProject = true
		}
		if strings.Compare(name, `web-demo-compose.yml`) == 0 {
			sawSolo = true
		}
	}
	if !sawProject {
		t.Errorf("ZIP 缺少编排项目目录，实际 %v", names)
	}
	if !sawSolo {
		t.Errorf("ZIP 缺少独立容器导出，实际 %v", names)
	}
}

// TestExportAllComposeEmpty 引擎无容器时报「没有可导出的容器」。
func TestExportAllComposeEmpty(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{})
	s := &Service{}

	res, err := s.ExportAllCompose()
	if err == nil {
		t.Fatal("无容器应报错")
	}
	if res != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", res)
	}
	if err != ErrNoContainers {
		t.Errorf("错误 = %v，期望 %v", err, ErrNoContainers)
	}
}
