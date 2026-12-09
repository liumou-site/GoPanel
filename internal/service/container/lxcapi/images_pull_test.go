package lxcapi

import (
	"strings"
	"testing"
)

func TestNormalizePullImageOptions(t *testing.T) {
	opt, err := NormalizePullImageOptions(PullImageOptions{
		Dist: `alpine`, Release: `3.21`, Arch: `amd64`,
	})
	if err != nil {
		t.Fatalf(`合法参数被拒: %v`, err)
	}
	if strings.Compare(opt.Variant, `default`) != 0 {
		t.Fatalf(`variant 未补默认值: %q`, opt.Variant)
	}
	if _, err := NormalizePullImageOptions(PullImageOptions{
		Dist: `alpine/../etc`, Release: `3.21`, Arch: `amd64`,
	}); err == nil {
		t.Fatal(`非法 dist 应报错`)
	}
	if _, err := NormalizePullImageOptions(PullImageOptions{
		Dist: `alpine`, Release: `3.21`, Arch: `amd64`, Variant: `a b`,
	}); err == nil {
		t.Fatal(`非法 variant 应报错`)
	}
}

func TestCopyWithProgressLogs(t *testing.T) {
	var logged []string
	p := pullLogger{logf: func(format string, args ...any) {
		logged = append(logged, format)
	}}
	src := strings.NewReader(strings.Repeat(`x`, 4096))
	n, err := copyWithProgress(p, &strings.Builder{}, src)
	if err != nil || n != 4096 {
		t.Fatalf(`拷贝结果异常: n=%d err=%v`, n, err)
	}
	// 小文件 2 秒内完成，不应输出中间进度（只在超时间隔后输出）
	for _, line := range logged {
		if strings.Contains(line, `已下载`) {
			t.Fatalf(`小文件不应输出中间进度: %q`, line)
		}
	}
}

func TestHumanBytes(t *testing.T) {
	for _, tc := range []struct {
		n    int64
		want string
	}{
		{512, `512 B`},
		{2048, `2 KiB`},
		{3 << 20, `3.0 MiB`},
		{5 << 30, `5.00 GiB`},
	} {
		if got := humanBytes(tc.n); strings.Compare(got, tc.want) != 0 {
			t.Fatalf(`humanBytes(%d)=%q，期望 %q`, tc.n, got, tc.want)
		}
	}
}
