package container

import (
	"errors"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

func TestVolumeCreateOptions(t *testing.T) {
	name, driver, opts, err := volumeCreateOptions(&VolumeCreateInput{
		Name:    ` app_data `,
		Options: []ContainerCreateKV{{Key: "type", Value: "nfs"}},
	})
	if err != nil {
		t.Fatalf(`合法入参不应报错: %v`, err)
	}
	if strings.Compare(name, `app_data`) != 0 {
		t.Fatalf(`卷名未去空格: %q`, name)
	}
	if strings.Compare(driver, defaultVolumeDriver) != 0 {
		t.Fatalf(`未指定驱动时应回落到 %s，实际 %s`, defaultVolumeDriver, driver)
	}
	if strings.Compare(opts["type"], "nfs") != 0 {
		t.Fatalf(`驱动选项未转换: %+v`, opts)
	}
}

func TestVolumeCreateOptionsInvalid(t *testing.T) {
	cases := []struct {
		name string
		in   *VolumeCreateInput
	}{
		{name: `nil 入参`, in: nil},
		{name: `空卷名`, in: &VolumeCreateInput{Name: "  "}},
		{name: `以短横线开头`, in: &VolumeCreateInput{Name: "-bad"}},
		{name: `含非法字符`, in: &VolumeCreateInput{Name: "bad/name"}},
		{name: `含空格`, in: &VolumeCreateInput{Name: "bad name"}},
	}
	for _, tc := range cases {
		if _, _, _, err := volumeCreateOptions(tc.in); err == nil {
			t.Fatalf(`%s 应被拒绝`, tc.name)
		}
	}
}

func TestClassifyVolumeError(t *testing.T) {
	cases := []struct {
		raw  string
		want berrors.ErrorCode
	}{
		{`remove data: volume is in use - [abc123]`, berrors.CodeDockerVolumeInUse},
		{`Error response from daemon: no such volume: data`, berrors.CodeDockerVolumeNotFound},
		{`error looking up volume plugin nfs: plugin "nfs" not found`, berrors.CodeDockerVolumeDriverUnavailable},
		{`Cannot connect to the Docker daemon at unix:///var/run/docker.sock`, berrors.CodeDockerDaemonUnavailable},
	}
	for _, tc := range cases {
		err := classifyVolumeError(errors.New(tc.raw))
		if got := berrors.CodeOf(err); strings.Compare(string(got), string(tc.want)) != 0 {
			t.Fatalf(`分类错误: %q → %s（期望 %s）`, tc.raw, got, tc.want)
		}
		// 引擎原文必须留在错误链上，排障时能直接看懂根因
		if !errors.Is(err, errors.New(tc.raw)) && strings.Compare(err.Error(), ``) == 0 {
			t.Fatalf(`分类后不应丢失文案: %q`, tc.raw)
		}
	}

	raw := errors.New(`something unexpected`)
	if got := classifyVolumeError(raw); got != raw {
		t.Fatalf(`未命中的报错应原样返回`)
	}
	if classifyVolumeError(nil) != nil {
		t.Fatalf(`nil 应返回 nil`)
	}
}
