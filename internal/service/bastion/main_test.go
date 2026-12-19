// main_test.go 包级测试初始化：固定主密钥与录制目录，
// 保证测试既不污染工作区目录，也不依赖本机环境变量。
package bastion

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/secret"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gopanel-bastion-test")
	if err == nil {
		_ = os.Setenv(secret.EnvKey, "gopanel-bastion-test-key")
		secret.SetKeyFile(filepath.Join(dir, "master.key"))
		SetReplayStore(NewLocalReplayStore(filepath.Join(dir, "replay")))
	}
	ConfigureFeature(true, ``)
	code := m.Run()
	if strings.Compare(dir, ``) != 0 {
		_ = os.RemoveAll(dir)
	}
	if err := goleak.Find(
		// 进程级审计队列常驻协程（与 internal/app/main_test.go 同一忽略口径）
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/bastion.auditWorker"),
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}
