package nodeagent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"
)

// TestApplyConfig 配置推送落盘：正常写入 + 全部拒绝路径。
//
// 拒绝项是安全边界（配置内容与文件名都来自远端），必须逐个守住：
// 类型白名单、目录穿越、空/非法文件名、超长正文。
func TestApplyConfig(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	svc := New()

	t.Run("正常落盘", func(t *testing.T) {
		content := "example.com {\n\trespond \"ok\"\n}\n"
		res, err := svc.ApplyConfig(nodeagentdata.ConfigPush{
			Type: nodeagentdata.ConfigTypeCaddyfile, Name: "site.caddyfile", Content: content,
		})
		if err != nil {
			t.Fatalf("落盘应成功，实际 %v", err)
		}
		if res.Size != len(content) {
			t.Fatalf("size 应为 %d，实际 %d", len(content), res.Size)
		}
		if filepath.Base(res.Path) != "site.caddyfile" {
			t.Fatalf("落盘文件名异常: %s", res.Path)
		}
		if !strings.Contains(filepath.ToSlash(res.Path), "/data/node-config/caddyfile/") {
			t.Fatalf("落盘目录应为 data/node-config/caddyfile，实际 %s", res.Path)
		}
		got, err := os.ReadFile(res.Path)
		if err != nil || string(got) != content {
			t.Fatalf("落盘内容不一致: %q (err=%v)", string(got), err)
		}
	})

	t.Run("拒绝未知类型", func(t *testing.T) {
		_, err := svc.ApplyConfig(nodeagentdata.ConfigPush{Type: "shell", Name: "a.conf", Content: "x"})
		if !errors.Is(err, berrors.ErrInvalidInput) {
			t.Fatalf("未知类型应被拒绝，实际 %v", err)
		}
	})

	t.Run("拒绝目录穿越", func(t *testing.T) {
		for _, name := range []string{"../escape.conf", "a/b.conf", `a\\b.conf`, ".."} {
			if _, err := svc.ApplyConfig(nodeagentdata.ConfigPush{
				Type: nodeagentdata.ConfigTypeNginx, Name: name, Content: "x",
			}); !errors.Is(err, berrors.ErrInvalidInput) {
				t.Fatalf("文件名 %q 应被拒绝，实际 %v", name, err)
			}
		}
	})

	t.Run("拒绝空文件名与超长正文", func(t *testing.T) {
		if _, err := svc.ApplyConfig(nodeagentdata.ConfigPush{Type: nodeagentdata.ConfigTypeNginx, Name: "", Content: "x"}); !errors.Is(err, berrors.ErrInvalidInput) {
			t.Fatalf("空文件名应被拒绝，实际 %v", err)
		}
		_, err := svc.ApplyConfig(nodeagentdata.ConfigPush{
			Type: nodeagentdata.ConfigTypeNginx, Name: "big.conf",
			Content: strings.Repeat("x", nodeagentdata.MaxConfigSize+1),
		})
		if !errors.Is(err, berrors.ErrInvalidInput) {
			t.Fatalf("超长正文应被拒绝，实际 %v", err)
		}
	})

	t.Run("穿越的文件名未落盘", func(t *testing.T) {
		// 确认拒绝路径没有在外面留下任何文件
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatalf("读取工作目录失败: %v", err)
		}
		for _, entry := range entries {
			if entry.Name() == "escape.conf" || entry.Name() == "b.conf" {
				t.Fatalf("目录穿越文件被写入: %s", entry.Name())
			}
		}
	})
}
