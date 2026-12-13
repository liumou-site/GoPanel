package lxcapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

func TestStartupConfigRewrite(t *testing.T) {
	dir := setupImageTestEnv(t)
	name := `demo-startup`
	if err := os.MkdirAll(filepath.Join(dir, name), 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name, `config`)
	original := "lxc.include = /usr/share/lxc/config/common.conf\n" +
		"lxc.start.auto = 1\nlxc.start.order = 2\nlxc.start.delay = 9\n" +
		"lxc.net.0.type = veth\n"
	if err := os.WriteFile(path, []byte(original), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := rewriteStartupConfig(name, startupSpec{OnBoot: true, Order: 20, DelaySeconds: 9}); err != nil {
		t.Fatal(err)
	}
	cfg := readContainerConfig(name)
	spec := readStartupSpec(cfg)
	if !spec.OnBoot || spec.Order != 20 || spec.DelaySeconds != 9 {
		t.Fatalf(`启动策略写回不符: %+v`, spec)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), `lxc.start.auto = 1`); n != 1 {
		t.Fatalf(`auto 应只有一行，实际 %d:\n%s`, n, data)
	}
	for _, keep := range []string{`lxc.include`, `lxc.net.0.type = veth`} {
		if !strings.Contains(string(data), keep) {
			t.Fatalf(`应保留 %q:\n%s`, keep, data)
		}
	}

	if err := rewriteStartupConfig(name, startupSpec{OnBoot: false}); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `lxc.start.`) {
		t.Fatalf(`关闭自启应移除全部 lxc.start 配置:\n%s`, data)
	}
}

func TestStartupLabels(t *testing.T) {
	on := startupLabels(containerConfig{values: map[string]string{
		`lxc.start.auto`: `1`, `lxc.start.order`: `35`,
	}})
	if on[containerdata.LabelLXCStartOnBoot] != `1` || on[containerdata.LabelLXCStartOrder] != `35` {
		t.Fatalf(`自启标签不符: %+v`, on)
	}
	off := startupLabels(containerConfig{values: map[string]string{`lxc.start.auto`: `0`}})
	if off[containerdata.LabelLXCStartOnBoot] != `0` {
		t.Fatalf(`关闭自启标签不符: %+v`, off)
	}
	if _, ok := off[containerdata.LabelLXCStartOrder]; ok {
		t.Fatalf(`关闭自启不应写启动顺序标签: %+v`, off)
	}
}

func TestValidateStartupUpdate(t *testing.T) {
	if err := validateStartupUpdate(containerdata.LXCStartupUpdate{OnBoot: false}); err != nil {
		t.Fatalf(`关闭自启不应校验顺序: %v`, err)
	}
	for _, order := range []int{0, 101} {
		if err := validateStartupUpdate(containerdata.LXCStartupUpdate{OnBoot: true, StartOrder: order}); err == nil {
			t.Fatalf(`启动顺序 %d 应被拒绝`, order)
		}
	}
	if err := validateStartupUpdate(containerdata.LXCStartupUpdate{OnBoot: true, StartOrder: 1}); err != nil {
		t.Fatalf(`合法启动顺序被拒绝: %v`, err)
	}
}
