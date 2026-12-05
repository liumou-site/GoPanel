// collect_test.go 日志文件用途说明：确保前端清单与导出包 README 对已知日志
// 都给出明确作用，未知文件也不会被误标成面板运行日志。
package logexport

import (
	"strings"
	"testing"
)

func TestDescribeLog(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{mainLogName, "主运行日志"},
		{mainLogName + ".old", "主日志轮转备份"},
		{mainLogName + ".20250101-120000.log", "主日志轮转备份"},
		{dbInitLogName, "数据库初始化日志"},
		{upgradeLogName, "升级专用日志"},
		{installLogName, "安装向导日志"},
		{serviceLogName, "系统服务管理日志"},
		{sshGuardianLogName, "SSH 守护日志"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := describeLog(tc.name)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("describeLog(%q) = %q，应包含 %q", tc.name, got, tc.want)
			}
		})
	}

	unknown := describeLog("manual-notes.txt")
	if !strings.Contains(unknown, "未识别") {
		t.Fatalf("未知文件应标记为未识别，实际: %q", unknown)
	}
}
