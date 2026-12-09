// compose_env_edit_test.go .env 路径安全拼接与子路径显示测试。
package container

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

func TestSafeJoinNormal(t *testing.T) {
	root := `/host/data/ipam-go`
	cases := []struct {
		sub  string
		want string
	}{
		{``, root},
		{`.`, root},
		{`config`, root + `/config`},
		{`config/sub`, root + `/config/sub`},
		{`logs/../config`, root + `/config`}, // .. 在内部归一化后仍在 root 下
		{`a\b`, root + `/a/b`},               // 反斜杠兼容
	}
	for _, c := range cases {
		got, err := safeJoin(root, c.sub)
		if err != nil {
			t.Fatalf(`safeJoin(%q) 报错: %v`, c.sub, err)
		}
		if strings.Compare(got, c.want) != 0 {
			t.Errorf(`safeJoin(%q) = %q，期望 %q`, c.sub, got, c.want)
		}
	}
}

func TestSafeJoinEscape(t *testing.T) {
	root := `/host/data/ipam-go`
	for _, sub := range []string{`..`, `../etc`, `a/../../../etc`, `../../etc/passwd`} {
		if _, err := safeJoin(root, sub); err == nil {
			t.Errorf(`safeJoin(%q) 应拒绝越界但未报错`, sub)
		} else if !strings.Contains(err.Error(), `非法路径`) {
			t.Errorf(`safeJoin(%q) 错误信息 %q 应含“非法路径”`, sub, err.Error())
		}
	}
}

func TestCleanRel(t *testing.T) {
	cases := map[string]string{
		``:       ``,
		`.`:      ``,
		`./`:     ``,
		`config`: `config`,
		`a/b`:    `a/b`,
		`a\b`:    `a/b`,
	}
	for in, want := range cases {
		if got := cleanRel(in); strings.Compare(got, want) != 0 {
			t.Errorf(`cleanRel(%q) = %q，期望 %q`, in, got, want)
		}
	}
}

func TestBuildManualEnvHeader(t *testing.T) {
	dir := t.TempDir()
	path := envfile.ManualEnvPath(dir)
	if strings.Compare(path, filepath.Join(dir, `.env`)) != 0 {
		t.Fatalf(`.env 应落在编排文件同目录，实际 %s`, path)
	}
	first := envfile.BuildManual("FOO=bar\n")
	if !strings.Contains(first, envfile.ManualMark) || !strings.Contains(first, "FOO=bar") {
		t.Fatalf(`首次保存应补说明头并保留内容：%s`, first)
	}
	if again := envfile.BuildManual(first); strings.Compare(again, first) != 0 {
		t.Fatalf(`重复保存不应重复写入说明头：%s`, again)
	}
}
