// main_test.go 包级测试初始化：把主密钥固定为环境变量，
// 保证测试既不依赖也不污染本机密钥文件。
package secret

import (
	"os"
	"testing"
)

// testMasterKey 测试用主密钥（TestMain 注入，各用例可覆盖）。
const testMasterKey = `gopanel-secret-test-key`

func TestMain(m *testing.M) {
	_ = os.Setenv(EnvKey, testMasterKey)
	os.Exit(m.Run())
}
