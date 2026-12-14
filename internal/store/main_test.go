// main_test.go 包级 goleak 断言：存储层测试不得遗留连接池/后台协程。
package store

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：Open 会建立 database/sql 连接池，测试内关闭后
// 清理协程可能仍在退出；忽略连接池内部协程，其余泄漏一律失败。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		goleak.IgnoreAnyFunction("database/sql.(*DB).connectionCleaner"),
		goleak.IgnoreAnyFunction("database/sql.(*DB).connectionOpener"),
	)
}
