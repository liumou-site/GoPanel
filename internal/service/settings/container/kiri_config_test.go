// kiri_config_test.go Kiri daemon 配置读写的单测（临时目录，不碰真实 Kiri 服务）。
package container

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestKiriConfigRoundTrip 保存后可读回，且文件中其它字段与备份都保留。
func TestKiriConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), `.kiri`, `daemon.json`)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"log-level":"debug","registry-mirrors":["old.example"]}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	mirrors := []string{`https://mirror.example`, `docker.1ms.run:443`}
	insecure := []string{`registry.local:5000`, `10.0.0.0/8`}
	if _, err := kiriConfigSaveAt(path, mirrors, insecure); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	got, err := kiriConfigGetAt(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if strings.Compare(strings.Join(got.RegistryMirrors, `,`), strings.Join(mirrors, `,`)) != 0 {
		t.Errorf("镜像源回读不一致: %v", got.RegistryMirrors)
	}
	if strings.Compare(strings.Join(got.InsecureRegistries, `,`), strings.Join(insecure, `,`)) != 0 {
		t.Errorf("不安全仓库回读不一致: %v", got.InsecureRegistries)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err = json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("写入不是合法 JSON: %v", err)
	}
	if strings.Compare(string(raw[`log-level`]), `"debug"`) != 0 {
		t.Errorf("未知字段应原样保留，实际 %s", raw[`log-level`])
	}
	if _, err = os.Stat(path + kiriConfigBackupSuffix); err != nil {
		t.Errorf("写前应生成备份: %v", err)
	}
}

// TestValidateKiriList 去空白与去重；凭据和非法地址被拒绝。
func TestValidateKiriList(t *testing.T) {
	got, err := validateKiriList([]string{
		` https://mirror.example `, `https://mirror.example`, `registry.local:5000`, ``,
	}, kiriMaxMirrors, `镜像源`)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("期望去重后 2 条，实际 %v", got)
	}
	for _, bad := range []string{
		`http://user:pass@mirror.example`, `ftp://mirror.example`, `has space`, `/only/path`,
	} {
		if _, err = validateKiriList([]string{bad}, kiriMaxMirrors, `镜像源`); err == nil {
			t.Errorf("%q 应被拒绝", bad)
		}
	}
}
