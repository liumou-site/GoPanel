// compose_create_test.go 创建自定义编排的参数校验与磁盘扫描单测（不触 Docker）。
package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

const validYAML = "services:\n  web:\n    image: nginx:stable-alpine\n"

func TestValidateComposeNameAndYAML(t *testing.T) {
	cases := []struct {
		name    string
		given   string
		content string
		want    string // 期望的归一项目名（空串表示期望报错）
	}{
		{name: `常规名称`, given: `web-stack`, content: validYAML, want: `web-stack`},
		{name: `大写转小写`, given: `  WebStack `, content: validYAML, want: `webstack`},
		{name: `允许点号`, given: `app.1`, content: validYAML, want: `app.1`},
		{name: `空名称`, given: `  `, content: validYAML, want: ``},
		{name: `非法字符`, given: `web stack!`, content: validYAML, want: ``},
		{name: `数字开头合法`, given: `2app`, content: validYAML, want: `2app`},
		{name: `符号开头非法`, given: `-app`, content: validYAML, want: ``},
		{name: `超长名称`, given: strings.Repeat(`a`, 51), content: validYAML, want: ``},
		{name: `空内容`, given: `web`, content: `   `, want: ``},
		{name: `YAML 语法错误`, given: `web`, content: "services: [\n", want: ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validateComposeNameAndYAML(tc.given, tc.content)
			if strings.Compare(tc.want, ``) == 0 {
				if err == nil {
					t.Fatalf("期望校验失败，实际通过: %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("期望通过，实际失败: %v", err)
			}
			if strings.Compare(got, tc.want) != 0 {
				t.Fatalf("归一名称不符: got %q want %q", got, tc.want)
			}
		})
	}
}

func TestScanCustomComposeProjects(t *testing.T) {
	// 面板工作目录以进程 cwd 为准，测试内通过临时目录 + 相对路径不可行，
	// 这里直接在真实工作目录下构造 data/compose 结构，测试后清理
	root := composeCustomRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("创建扫描根目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })

	writeFile := func(rel, content string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(`blog`, `docker-compose.yml`), validYAML)
	writeFile(filepath.Join(`monitor`, `compose.yaml`), validYAML)
	writeFile(filepath.Join(`empty`, `readme.txt`), `无编排文件`)
	writeFile(filepath.Join(`taken`, `docker-compose.yml`), validYAML)

	got := scanCustomComposeProjects(map[string]struct{}{`taken`: {}})
	names := map[string]bool{}
	for _, item := range got {
		names[item.Name] = true
		if !item.IsManaged {
			t.Fatalf("扫描出的自定义编排应标记为面板管理: %+v", item)
		}
		if strings.Compare(item.Status, `stopped`) != 0 {
			t.Fatalf("无容器的编排状态应为 stopped: %+v", item)
		}
	}
	if !names[`blog`] || !names[`monitor`] {
		t.Fatalf("应发现 blog / monitor 两个编排，实际: %v", names)
	}
	if names[`taken`] || names[`empty`] {
		t.Fatalf("重名与无编排文件的目录不应出现: %v", names)
	}
}

func TestComposeCustomPathWithinWorkDir(t *testing.T) {
	p := composeCustomPath(`demo`)
	if !util.WithinPanelWorkDir(p) {
		t.Fatalf("自定义编排路径应位于面板工作目录内: %s", p)
	}
	if strings.Compare(filepath.Base(filepath.Dir(p)), `demo`) != 0 || strings.Compare(filepath.Base(p), `docker-compose.yml`) != 0 {
		t.Fatalf("路径形态不符: %s", p)
	}
}
