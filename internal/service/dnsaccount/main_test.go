// main_test.go 包级测试初始化：固定凭据主密钥来源，
// 避免测试在工作区写入 data/master.key。
package dnsaccount

import (
	"os"
	"testing"

	"cnb.cool/liumou.site/GoPanel/internal/secret"
)

func TestMain(m *testing.M) {
	_ = os.Setenv(secret.EnvKey, "gopanel-dnsaccount-test-key")
	os.Exit(m.Run())
}
