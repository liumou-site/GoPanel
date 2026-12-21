package app

import (
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
)

// 数据共享上报的版本号不能是流水线注入的分支名，否则统计端版本分布会出现 vmaster。
func TestDataShareBuildInfoUsesActualVersion(t *testing.T) {
	t.Setenv(bootstrap.EnvVersion, "master")
	info := datashareBuildInfo()
	if strings.Compare(info.Version, `master`) == 0 || strings.Compare(info.Version, ``) == 0 {
		t.Fatalf("上报版本号不能为分支名或空串: %q", info.Version)
	}
	if want := bootstrap.BaseVersion(); strings.Compare(info.Version, want) != 0 {
		t.Fatalf("上报版本号应为实际版本 %q，实际 %q", want, info.Version)
	}
	if strings.Compare(info.Channel, bootstrap.Channel()) != 0 {
		t.Fatalf("上报通道应保持流水线注入值: %q", info.Channel)
	}
}
