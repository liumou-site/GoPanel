// docker_engine_test.go 引擎版本体检项的单测。
//
// 重点两种边界：版本解析不出时不产出条目（宁缺不编），
// 18.09 与 26 两条线各自给不同的说明文案。
package systemcheck

import (
	"strings"
	"testing"
)

// versionFake 组装一个「docker info 能报出指定版本」的假宿主机。
func versionFake(serverVersion string) *probe {
	p := fakeProbe([]mountEntry{{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`}})
	p.Run = func(name string, args ...string) string {
		if strings.Compare(name, `docker`) == 0 && strings.Compare(strings.Join(args, ` `), `info --format {{.ServerVersion}}`) == 0 {
			return serverVersion
		}
		return ``
	}
	return p
}

func TestDockerVersionItem(t *testing.T) {
	cases := []struct {
		raw       string
		wantLevel string
		needIn    string // 文案中必须出现的片段（detail 或 advice）
	}{
		// UOS 等发行版自带的最老受支持引擎：warning，说明可用但建议升级
		{`18.09.1`, LevelWarning, `低于建议版本 26.0`},
		// 25.x：能接管但低于建议版本
		{`25.0.5`, LevelWarning, `低于建议版本 26.0`},
		// 低于面板最低支持版本：点名接管能力受限
		{`17.12.1`, LevelWarning, `低于面板最低支持版本 18.09`},
		// 达标：OK
		{`26.1.3`, LevelOK, ``},
		{`29.1.5+dfsg1`, LevelOK, ``},
	}
	for _, c := range cases {
		item := dockerVersionItem(versionFake(c.raw))
		if item == nil {
			t.Fatalf("版本 %q 应产出体检项", c.raw)
		}
		if strings.Compare(item.Category, CategoryDocker) != 0 || strings.Compare(item.Level, c.wantLevel) != 0 {
			t.Fatalf("版本 %q 应为 %s/%s，实际 %s/%s", c.raw, CategoryDocker, c.wantLevel, item.Category, item.Level)
		}
		if strings.Compare(c.needIn, ``) != 0 && !strings.Contains(item.Detail, c.needIn) {
			t.Fatalf("版本 %q 的 Detail 应包含 %q，实际: %s", c.raw, c.needIn, item.Detail)
		}
		if strings.Compare(c.wantLevel, LevelWarning) == 0 && !strings.Contains(item.Advice, `26.0`) {
			t.Fatalf("版本 %q 的 Advice 应包含升级建议，实际: %s", c.raw, item.Advice)
		}
	}
}

func TestDockerVersionItemSkipsUnknown(t *testing.T) {
	// daemon 没跑 / 命令失败：无输出 → 不产出条目
	if item := dockerVersionItem(versionFake(``)); item != nil {
		t.Fatalf("版本为空时不应产出体检项: %+v", item)
	}
	// 版本串解析不出来：同样不产出，不编造「版本异常」
	if item := dockerVersionItem(versionFake(`permission denied`)); item != nil {
		t.Fatalf("版本解析失败时不应产出体检项: %+v", item)
	}
}

func TestParseEngineVersion(t *testing.T) {
	cases := []struct {
		raw          string
		major, minor int
		ok           bool
	}{
		{`26.1.3`, 26, 1, true},
		{`18.09.1`, 18, 9, true},
		{`v28.3.2`, 28, 3, true},
		{`26.1.0-rc1`, 26, 1, true},
		{`29.1.5+dfsg1`, 29, 1, true},
		{`28`, 28, 0, true},
		{``, 0, 0, false},
		{`permission denied`, 0, 0, false},
	}
	for _, c := range cases {
		major, minor, ok := parseEngineVersion(c.raw)
		if ok != c.ok || (ok && (major != c.major || minor != c.minor)) {
			t.Fatalf("解析 %q 得到 (%d,%d,%v)，期望 (%d,%d,%v)", c.raw, major, minor, ok, c.major, c.minor, c.ok)
		}
	}
}
