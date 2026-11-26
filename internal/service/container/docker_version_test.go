// docker_version_test.go 引擎版本解析、比较与最低版本校验的单测。
//
// 重点在「解析失败怎么办」：版本串来自引擎上报，形态不受面板控制。
// 解析不出来时必须老老实实返回未知，而不是猜一个能让校验通过的默认值 ——
// 猜错的方向无论偏向哪边都有人受害（放行写坏配置 / 拦死可用引擎）。
package container

import "testing"

// TestParseDockerVersion 覆盖真实上报的几种版本形态。
func TestParseDockerVersion(t *testing.T) {
	cases := []struct {
		raw           string
		major, minor  int
		expectSuccess bool
	}{
		{`26.1.3`, 26, 1, true},
		{`27.0.0`, 27, 0, true},
		{`29.1.5+dfsg1`, 29, 1, true},
		{`v28.3.2`, 28, 3, true},
		{`26.1.0-rc1`, 26, 1, true},
		{`28`, 28, 0, true},
		{`18.09.1`, 18, 9, true}, // UOS 等发行版打包的最老受支持引擎
		{``, 0, 0, false},
		{`abc`, 0, 0, false},
	}
	for _, c := range cases {
		v, err := parseDockerVersion(c.raw)
		if c.expectSuccess {
			if err != nil {
				t.Fatalf("解析 %q 失败: %v", c.raw, err)
			}
			if v.Major != c.major || v.Minor != c.minor {
				t.Fatalf("解析 %q 得到 %d.%d，期望 %d.%d", c.raw, v.Major, v.Minor, c.major, c.minor)
			}
			if !v.Known() {
				t.Fatalf("解析 %q 后 Known 应为真", c.raw)
			}
			continue
		}
		if err == nil {
			t.Fatalf("解析 %q 应失败", c.raw)
		}
		if v.Known() {
			t.Fatalf("解析失败的版本 %q 不应被当作已知", c.raw)
		}
	}
}

// TestDockerVersionAtLeast 版本比较：主版本优先，次版本其次，补丁号不参与。
func TestDockerVersionAtLeast(t *testing.T) {
	v26 := DockerVersion{Major: 26, Minor: 1}
	v29 := DockerVersion{Major: 29, Minor: 0}
	if !v26.AtLeast(26, 0) || !v26.AtLeast(26, 1) {
		t.Fatal("26.1 应达标于 26.0 / 26.1")
	}
	if v26.AtLeast(27, 0) {
		t.Fatal("26.1 不应达标于 27.0")
	}
	if !v29.AtLeast(28, 1) {
		t.Fatal("29.0 应达标于 28.1")
	}
	if v29.AtLeast(30, 0) {
		t.Fatal("29.0 不应达标于 30.0")
	}
	// 补丁号不参与：26.1.99 与 26.1.0 在判断上等价
	patch := DockerVersion{Major: 26, Minor: 1}
	if !patch.AtLeast(26, 1) {
		t.Fatal("补丁号不应影响比较结果")
	}
}

// TestCheckMinVersion 最低版本校验：版本未知不拦，低于 18.09 拦下。
func TestCheckMinVersion(t *testing.T) {
	if err := checkMinVersion(DockerVersion{Major: 26, Minor: 0}, true); err != nil {
		t.Fatalf("26.0 应通过最低版本校验: %v", err)
	}
	// 18.09 是最低支持版本：恰好达标应放行
	if err := checkMinVersion(DockerVersion{Major: 18, Minor: 9}, true); err != nil {
		t.Fatalf("18.09 应通过最低版本校验: %v", err)
	}
	if err := checkMinVersion(DockerVersion{Major: 18, Minor: 8}, true); err == nil {
		t.Fatal("18.08 应被最低版本校验拦下")
	}
	if err := checkMinVersion(DockerVersion{Major: 17, Minor: 12}, true); err == nil {
		t.Fatal("17.12 应被最低版本校验拦下")
	}
	// 版本未知时放行：没有版本信息就没有判断依据
	if err := checkMinVersion(DockerVersion{}, false); err != nil {
		t.Fatalf("版本未知时应放行: %v", err)
	}
}
