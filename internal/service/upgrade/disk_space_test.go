// disk_space_test.go 落盘前磁盘空间检查的判定与放行口径。
package upgrade

import (
	"errors"
	"strings"
	"testing"
)

// stubFreeSpace 注入剩余空间取数（返回 fixed 字节或 err）
func stubFreeSpace(t *testing.T, fixed int64, err error) {
	t.Helper()
	old := freeDiskSpaceFn
	freeDiskSpaceFn = func(string) (int64, error) { return fixed, err }
	t.Cleanup(func() { freeDiskSpaceFn = old })
}

// TestEnsureDiskSpaceEnough 空间充足时放行（含预留量刚好够的边界）
func TestEnsureDiskSpaceEnough(t *testing.T) {
	stubFreeSpace(t, 100<<20, nil)
	if err := ensureDiskSpace(`/usr/local/bin`, 20<<20); err != nil {
		t.Fatalf("剩余空间充足时不应拦截: %v", err)
	}
	// 刚好等于 need + reserve 也算够
	if err := ensureDiskSpace(`/usr/local/bin`, 36<<20); err != nil {
		t.Fatalf("刚好达到需求时不应拦截: %v", err)
	}
}

// TestEnsureDiskSpaceShort 空间不足时报错，且错误里要能看出「要多少、还剩多少」
func TestEnsureDiskSpaceShort(t *testing.T) {
	stubFreeSpace(t, 10<<20, nil)
	err := ensureDiskSpace(`/opt/gopanel`, 100<<20)
	if err == nil {
		t.Fatal("剩余空间不足时应返回错误")
	}
	msg := err.Error()
	// 需求 = 包体积 + 预留量（64MB）：错误里三个数字都要能对上，运维才知道该清多少
	for _, want := range []string{`磁盘剩余空间不足`, `/opt/gopanel`, `10.0 MB`, `164.0 MB`, `64.0 MB`} {
		if !strings.Contains(msg, want) {
			t.Fatalf("错误信息缺少 %q：%s", want, msg)
		}
	}
}

// TestEnsureDiskSpaceSkip 体积未知 / 目录未知 / 取数失败都不拦截：
// 升级不该被平台差异挡住，写入阶段的错误仍会如实返回
func TestEnsureDiskSpaceSkip(t *testing.T) {
	cases := []struct {
		name string
		dir  string
		need int64
	}{
		{name: "体积未知", dir: `/opt/gopanel`, need: 0},
		{name: "目录未知", dir: ``, need: 100 << 20},
	}
	for _, c := range cases {
		stubFreeSpace(t, 1, nil)
		if err := ensureDiskSpace(c.dir, c.need); err != nil {
			t.Fatalf("%s 应放行: %v", c.name, err)
		}
	}
	stubFreeSpace(t, 0, errors.New(`statfs 不可用`))
	if err := ensureDiskSpace(`/opt/gopanel`, 100<<20); err != nil {
		t.Fatalf("取数失败应放行: %v", err)
	}
}
