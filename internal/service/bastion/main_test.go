// main_test.go 包级测试初始化：固定主密钥与录制目录，
// 保证测试既不污染工作区目录，也不依赖本机环境变量。
package bastion

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/secret"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gopanel-bastion-test")
	if err == nil {
		_ = os.Setenv(secret.EnvKey, "gopanel-bastion-test-key")
		secret.SetKeyFile(filepath.Join(dir, "master.key"))
		SetReplayStore(NewLocalReplayStore(filepath.Join(dir, "replay")))
	}
	code := m.Run()
	if strings.Compare(dir, ``) != 0 {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}
