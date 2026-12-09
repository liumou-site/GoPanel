// daemon_config_mirror_test.go 镜像加速归一化与冲突拦截的单测。
//
// 覆盖两件本次专门修的事：
//   - 结尾斜杠不构成差异（比对与落盘口径一致）；
//   - 重复 / 非法镜像加速地址在写盘前被拦下（而不是只给一句警告）。
package container

import (
	"errors"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// TestNormalizeMirrorURL 结尾斜杠与大小写归一化，path 原样保留。
func TestNormalizeMirrorURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{`https://docker.1ms.run/`, `https://docker.1ms.run`},
		{`https://docker.1ms.run`, `https://docker.1ms.run`},
		{`  https://Docker.1MS.Run/  `, `https://docker.1ms.run`},
		{`https://mirror.example/registry/`, `https://mirror.example/registry`},
		{``, ``},
		{`   `, ``},
	}
	for _, tc := range cases {
		if got := normalizeMirrorURL(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Fatalf("normalizeMirrorURL(%q)=%q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// TestNormalizeMirrorList 去空项、去重且保留首次出现的顺序。
func TestNormalizeMirrorList(t *testing.T) {
	got := normalizeMirrorList([]string{
		`https://a.example/`, ``, ` https://A.example `, `https://b.example`,
	})
	want := []string{`https://a.example`, `https://b.example`}
	if len(got) != len(want) {
		t.Fatalf("normalizeMirrorList=%v，期望 %v", got, want)
	}
	for i := range want {
		if strings.Compare(got[i], want[i]) != 0 {
			t.Fatalf("normalizeMirrorList=%v，期望 %v", got, want)
		}
	}
}

// TestSameMirrorSet 结尾斜杠与顺序都不影响「是否一致」的判定。
func TestSameMirrorSet(t *testing.T) {
	if !sameMirrorSet(
		[]string{`https://a.example/`, `https://b.example`},
		[]string{`https://b.example`, `https://a.example`},
	) {
		t.Fatal("同源异写（结尾斜杠 / 顺序不同）应视为一致")
	}
	if sameMirrorSet([]string{`https://a.example`}, []string{`https://c.example`}) {
		t.Fatal("不同源不应视为一致")
	}
}

// TestRegistryMirrorsItemIgnoresTrailingSlash 状态比对：只差结尾斜杠应判「已生效」。
func TestRegistryMirrorsItemIgnoresTrailingSlash(t *testing.T) {
	facts := daemonRuntimeFacts{
		available:      true,
		registryMirror: []string{`https://mirror.example`},
	}
	it := registryMirrorsItem(&DaemonConfig{RegistryMirrors: []string{`https://mirror.example/`}}, facts)
	if strings.Compare(it.Status, StatusActive) != 0 {
		t.Fatalf("仅结尾斜杠不同应视为已生效: %+v", it)
	}
	if strings.Compare(it.Configured, `https://mirror.example`) != 0 {
		t.Fatalf("配置值应归一化展示: %+v", it)
	}
}

// TestValidateRegistryMirrors 非法地址与重复地址在写盘前被拦下。
func TestValidateRegistryMirrors(t *testing.T) {
	t.Run(`合法并归一化`, func(t *testing.T) {
		got, err := validateRegistryMirrors([]string{`https://a.example/`})
		if err != nil || len(got) != 1 || strings.Compare(got[0], `https://a.example`) != 0 {
			t.Fatalf("got=%v err=%v", got, err)
		}
	})
	t.Run(`缺 scheme 被拦`, func(t *testing.T) {
		if _, err := validateRegistryMirrors([]string{`docker.1ms.run`}); err == nil {
			t.Fatal("缺 scheme 应被拦下")
		}
	})
	t.Run(`非 http(s) 被拦`, func(t *testing.T) {
		if _, err := validateRegistryMirrors([]string{`ftp://a.example`}); err == nil {
			t.Fatal("非 http(s) 应被拦下")
		}
	})
	t.Run(`重复被拦`, func(t *testing.T) {
		_, err := validateRegistryMirrors([]string{`https://a.example`, `https://a.example/`})
		if err == nil {
			t.Fatal("同源异写应被拦下")
		}
		if strings.Compare(string(berrors.CodeOf(err)), string(berrors.CodeDockerDaemonConfigInvalid)) != 0 {
			t.Fatalf("应为 INVALID 错误码，实际 %v", berrors.CodeOf(err))
		}
	})
}

// TestValidateDaemonInputMirrorConflict 镜像加速冲突经由整体校验被拦下。
func TestValidateDaemonInputMirrorConflict(t *testing.T) {
	err := validateDaemonInput(&DaemonConfig{
		RegistryMirrors: []string{`https://a.example/`, `https://a.example`},
	})
	if err == nil {
		t.Fatal("重复镜像加速地址应被 validateDaemonInput 拦下")
	}
}

// TestValidateDaemonInputConflictCoded 互斥项（地址池 vs bip）带专属错误码。
func TestValidateDaemonInputConflictCoded(t *testing.T) {
	err := validateDaemonInput(&DaemonConfig{
		DefaultAddressPool: `10.20.0.0/16`,
		BIP:                `172.17.0.1/16`,
	})
	if err == nil {
		t.Fatal("地址池与 bip 同时配置应被拦下")
	}
	if strings.Compare(string(berrors.CodeOf(err)), string(berrors.CodeDockerDaemonConfigConflict)) != 0 {
		t.Fatalf("应为 CONFLICT 错误码，实际 %v", berrors.CodeOf(err))
	}
}

// TestValidateDaemonInputInvalidCoded 非法取值带 INVALID 错误码（前端据此回 400）。
func TestValidateDaemonInputInvalidCoded(t *testing.T) {
	err := validateDaemonInput(&DaemonConfig{StorageDriver: `ext4`})
	if err == nil {
		t.Fatal("非法存储驱动应被拦下")
	}
	if !errors.Is(err, berrors.New(berrors.CodeDockerDaemonConfigInvalid, ``)) {
		t.Fatalf("应为 INVALID 错误码，实际 %v", berrors.CodeOf(err))
	}
}
