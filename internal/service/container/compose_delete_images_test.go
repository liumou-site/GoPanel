// compose_delete_images_test.go 编排删除时关联镜像清单解析回归。
package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposeYAMLImageRefsWithEnv(t *testing.T) {
	dir := t.TempDir()
	compose := strings.Join([]string{
		`services:`,
		`  web:`,
		`    image: nginx:1.27`,
		`  db:`,
		`    image: ${APP_IMAGE:-redis:7}`,
	}, "\n")
	if err := os.WriteFile(filepath.Join(dir, `docker-compose.yml`), []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, `.env`), []byte("APP_IMAGE=postgres:16\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	refs := composeYAMLImageRefs(filepath.Join(dir, `docker-compose.yml`))
	got := map[string]bool{}
	for _, ref := range refs {
		got[ref] = true
	}
	for _, want := range []string{`nginx:1.27`, `postgres:16`} {
		if !got[want] {
			t.Fatalf("镜像清单缺少 %q: %v", want, refs)
		}
	}
	if len(got) != 2 {
		t.Fatalf("镜像清单数量不符: %v", refs)
	}
}

func TestComposeDeleteImageRefsFallback(t *testing.T) {
	refs := composeDeleteImageRefs(nil, EngineTarget{}, map[string]struct{}{
		`redis:7`:   {},
		`nginx:1.0`: {},
		`  `:        {},
	})
	if len(refs) != 2 || refs[0] != `nginx:1.0` || refs[1] != `redis:7` {
		t.Fatalf("无配置时应回退容器实际镜像并稳定排序: %v", refs)
	}
}
