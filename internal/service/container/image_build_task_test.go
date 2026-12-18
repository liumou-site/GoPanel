// image_build_task_test.go 镜像构建参数校验、上下文打包边界与扫描摘要。
package container

import (
	"archive/tar"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

func TestNormalizeImageBuildOptions(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, `Dockerfile`), []byte("FROM scratch\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	options, err := normalizeImageBuildOptions(containerdata.ImageBuildOptions{
		ContextPath: root,
		Tags:        []string{` demo:latest `, `demo:latest`, `demo:1.0`},
		BuildArgs:   []containerdata.ImageBuildArg{{Key: ` VERSION `, Value: `1.0`}},
	})
	if err != nil {
		t.Fatalf("合法入参不应报错: %v", err)
	}
	if options.ContextPath != root {
		t.Errorf("上下文路径应转为绝对路径: %s", options.ContextPath)
	}
	if options.Dockerfile != `Dockerfile` {
		t.Errorf("Dockerfile 默认值错误: %s", options.Dockerfile)
	}
	if len(options.Tags) != 2 {
		t.Errorf("重复标签应去重: %#v", options.Tags)
	}
	if len(options.BuildArgs) != 1 || options.BuildArgs[0].Key != `VERSION` {
		t.Errorf("构建参数键未去空白: %#v", options.BuildArgs)
	}

	for name, input := range map[string]containerdata.ImageBuildOptions{
		`空上下文`:         {Tags: []string{`demo:latest`}},
		`空标签`:          {ContextPath: root},
		`标签带协议`:        {ContextPath: root, Tags: []string{`https://demo:latest`}},
		`绝对Dockerfile`: {ContextPath: root, Tags: []string{`demo:latest`}, Dockerfile: `/etc/passwd`},
		`越级Dockerfile`: {ContextPath: root, Tags: []string{`demo:latest`}, Dockerfile: `../Dockerfile`},
	} {
		if _, err := normalizeImageBuildOptions(input); err == nil {
			t.Errorf(`%s：应拒绝非法入参`, name)
		}
	}
}

func TestWriteBuildContextTar(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, `Dockerfile`), []byte("FROM scratch\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, `src`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, `src`, `main.go`), []byte("package main\n"), 0o640); err != nil {
		t.Fatal(err)
	}

	path, total, files, err := writeBuildContextTar(root, `Dockerfile`)
	if err != nil {
		t.Fatalf("打包失败: %v", err)
	}
	defer func() { _ = os.Remove(path) }()
	if files < 3 || total <= 0 {
		t.Errorf("打包统计异常: files=%d total=%d", files, total)
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	names := map[string]bool{}
	reader := tar.NewReader(f)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("读取归档失败: %v", err)
		}
		names[header.Name] = true
	}
	for _, want := range []string{`Dockerfile`, `src`, `src/main.go`} {
		if !names[want] {
			t.Errorf("归档缺少 %s：%#v", want, names)
		}
	}
}

func TestWriteBuildContextTarRejectsExternalSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, `Dockerfile`), []byte("FROM scratch\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), `secret.txt`)
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, `escape`)); err != nil {
		t.Skipf("当前平台不支持符号链接: %v", err)
	}
	if _, _, _, err := writeBuildContextTar(root, `Dockerfile`); err == nil ||
		!strings.Contains(err.Error(), `符号链接`) {
		t.Fatalf("应拒绝指向外部的符号链接，实际错误: %v", err)
	}
}

func TestSummarizeTrivyReport(t *testing.T) {
	report := trivyReport{Results: []trivyResult{{
		Target: `app`,
		Vulnerabilities: []trivyVulnerability{
			{VulnerabilityID: `CVE-2026-0001`, Severity: `critical`, PkgName: `openssl`, InstalledVersion: `3.0.0`},
			{VulnerabilityID: `CVE-2026-0002`, Severity: `high`, PkgName: `zlib`, InstalledVersion: `1.2.13`},
		},
	}}}

	summary := summarizeTrivyReport(`demo:latest`, &report)
	if summary.Critical != 1 || summary.High != 1 || summary.Total != 2 {
		t.Errorf("漏洞计数错误: %#v", summary)
	}
	if len(summary.TopFindings) != 2 || summary.TopFindings[0].Severity != `CRITICAL` {
		t.Errorf("重点漏洞应按严重度排序: %#v", summary.TopFindings)
	}
}

func TestParseBuildStepProgress(t *testing.T) {
	if done, total, ok := parseBuildStepProgress(`Step 3/8 : RUN go build ./...`); !ok || done != 3 || total != 8 {
		t.Fatalf("应解析 Step 3/8，实际 (%d,%d,%v)", done, total, ok)
	}
	for _, line := range []string{`#1 [internal] load build definition`, `Step x/8 : RUN`, `Step 9/8 : RUN`, ``} {
		if _, _, ok := parseBuildStepProgress(line); ok {
			t.Fatalf("非步骤行不应解析成功: %q", line)
		}
	}
}
