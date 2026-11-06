// notify_test.go SSHFS 站内通知的单元测试：开机检查结论按口径发布
// （挂载成功 → info；未挂载 → warn），手动操作不产生通知。
package sshfs

import (
	"strings"
	"testing"

	sshfsdata "cnb.cool/liumou178/GoPanel/internal/model/sshfs"
)

// TestNotifyBootEvents 开机检查的通知发布（替换包级发布函数捕获）
func TestNotifyBootEvents(t *testing.T) {
	var captured []struct{ level, title, content string }
	orig := publishSSHFSNotify
	publishSSHFSNotify = func(level, title, content string) {
		captured = append(captured, struct{ level, title, content string }{level, title, content})
	}
	t.Cleanup(func() { publishSSHFSNotify = orig })

	notifyBootMounted(`备份盘`, `/mnt/backup`)
	if len(captured) != 1 || captured[0].level != `info` {
		t.Fatalf(`挂载成功应发 info: %+v`, captured)
	}
	if !strings.Contains(captured[0].content, `/mnt/backup`) {
		t.Fatalf(`内容应含挂载点: %+v`, captured[0])
	}

	notifyBootSkipped(`备份盘`, `远程目录 /data 不存在（主机 10.1.33.245）`)
	if len(captured) != 2 || captured[1].level != `warn` {
		t.Fatalf(`未挂载应发 warn: %+v`, captured)
	}
	if !strings.Contains(captured[1].content, `不存在`) {
		t.Fatalf(`内容应含原因: %+v`, captured[1])
	}
}

// TestNotifyStatusConstants 状态常量与 SSHFS 列表口径一致
func TestNotifyStatusConstants(t *testing.T) {
	if sshfsdata.StatusMounted != `mounted` || sshfsdata.StatusUnmounted != `unmounted` {
		t.Fatal(`状态常量不符预期`)
	}
}
