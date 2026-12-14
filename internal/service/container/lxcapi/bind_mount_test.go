package lxcapi

import (
	"strings"
	"testing"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

func TestParseMountEntryModeBindReadOnly(t *testing.T) {
	src, dst, ro, ok := parseMountEntryMode(`/vdb/data data/sub none bind,create=dir,ro 0 0`)
	if !ok || src != `/vdb/data` || dst != `/data/sub` || !ro {
		t.Fatalf(`解析 bind 只读挂载失败: src=%q dst=%q ro=%v ok=%v`, src, dst, ro, ok)
	}
}

func TestBindMountEntryUsesRelativeTarget(t *testing.T) {
	line := bindMountEntry(`/srv/share`, `/mnt/share`, true)
	if !strings.Contains(line, ` mnt/share none bind,create=dir,ro 0 0`) {
		t.Fatalf(`挂载行格式错误: %s`, line)
	}
}

func TestBindMountEntryUsesExplicitReadWriteMode(t *testing.T) {
	line := bindMountEntry(`/srv/share`, `/mnt/share`, false)
	if !strings.Contains(line, ` mnt/share none bind,create=dir,rw 0 0`) {
		t.Fatalf(`读写挂载行应显式带 rw: %s`, line)
	}
	_, _, ro, ok := parseMountEntryMode(`/srv/share mnt/share none bind,create=dir,rw 0 0`)
	if !ok || ro {
		t.Fatalf(`rw 挂载不应解析为只读: ro=%v ok=%v`, ro, ok)
	}
}

func TestValidateCreateBindsRejectsDuplicateTarget(t *testing.T) {
	src := t.TempDir()
	binds := []containermodel.LXCBindMount{
		{Source: src, Target: `/data`},
		{Source: t.TempDir(), Target: `/data`},
	}
	if err := validateCreateBinds(binds, nil); err == nil {
		t.Fatal(`重复目标路径应被拒绝`)
	}
}

func TestValidateCreateBindsRejectsMissingSource(t *testing.T) {
	binds := []containermodel.LXCBindMount{{Source: `/tmp/gopanel-not-exist-9f8a7b`, Target: `/data`}}
	if err := validateCreateBinds(binds, nil); err == nil {
		t.Fatal(`不存在的宿主机目录应被拒绝`)
	}
}

func TestBindSourceManagedDetectsPanelDiskRoot(t *testing.T) {
	root := containerDiskRoot(100)
	if !bindSourceManaged(100, root+`/data`) {
		t.Fatal(`面板磁盘目录应被识别`)
	}
	if bindSourceManaged(100, `/vdb/data`) {
		t.Fatal(`普通宿主机目录不应被识别为面板磁盘`)
	}
}
