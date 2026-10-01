package firewall

import (
	"testing"
)

// TestRunnerDirect 二进制宿主机安装：执行器直接管理本机，命令在本机执行。
func TestRunnerDirect(t *testing.T) {
	r := NewRunner()
	if r.Timeout <= 0 {
		t.Fatal(`默认超时未设置`)
	}
	if !r.FileExists(`/`) {
		t.Fatal(`本机根目录应可访问`)
	}
	if !r.FileExists(`/etc`) {
		t.Fatal(`本机 /etc 应可访问`)
	}
	if r.Exists(`/definitely-not-a-real-cmd-xyz`) {
		t.Fatal(`不存在的命令不应判定为可用`)
	}
}
