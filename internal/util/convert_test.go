package util

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestToUint(t *testing.T) {
	cases := []struct {
		in   int64
		want uint
	}{
		{-1, 0}, {0, 0}, {42, 42},
		{int64(1) << 62, uint(1) << 62},
	}
	for _, c := range cases {
		if got := ToUint(c.in); got != c.want {
			t.Fatalf("ToUint(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestToUint32(t *testing.T) {
	if got := ToUint32(-5); got != 0 {
		t.Fatalf("ToUint32(-5) = %d", got)
	}
	if got := ToUint32(1 << 40); got != math.MaxUint32 {
		t.Fatalf("ToUint32 溢出未钳制: %d", got)
	}
	if got := ToUint32(100); got != 100 {
		t.Fatalf("ToUint32(100) = %d", got)
	}
}

func TestToUint64(t *testing.T) {
	if got := ToUint64(-1); got != 0 {
		t.Fatalf("ToUint64(-1) = %d", got)
	}
	if got := ToUint64(123456); got != 123456 {
		t.Fatalf("ToUint64(123456) = %d", got)
	}
}

func TestToUint64FromSigned(t *testing.T) {
	if got := ToUint64FromSigned(int64(-7)); got != 0 {
		t.Fatalf("ToUint64FromSigned(-7) = %d", got)
	}
	if got := ToUint64FromSigned(int64(9)); got != 9 {
		t.Fatalf("ToUint64FromSigned(9) = %d", got)
	}
	type int64Alias int64
	if got := ToUint64FromSigned(int64Alias(5)); got != 5 {
		t.Fatalf("自定义 int64 别名转换失败: %d", got)
	}
}

func TestToInt64(t *testing.T) {
	if got := ToInt64(math.MaxUint); got != math.MaxInt64 {
		t.Fatalf("ToInt64 溢出未钳制: %d", got)
	}
	if got := ToInt64(12345); got != 12345 {
		t.Fatalf("ToInt64(12345) = %d", got)
	}
}

func TestToInt64FromUint64(t *testing.T) {
	if got := ToInt64FromUint64(math.MaxUint64); got != math.MaxInt64 {
		t.Fatalf("ToInt64FromUint64 溢出未钳制: %d", got)
	}
	if got := ToInt64FromUint64(99); got != 99 {
		t.Fatalf("ToInt64FromUint64(99) = %d", got)
	}
}

func TestToInt32FromUint32(t *testing.T) {
	if got := ToInt32FromUint32(math.MaxUint32); got != math.MaxInt32 {
		t.Fatalf("ToInt32FromUint32 溢出未钳制: %d", got)
	}
	if got := ToInt32FromUint32(7); got != 7 {
		t.Fatalf("ToInt32FromUint32(7) = %d", got)
	}
}

func TestToIntFromUint64(t *testing.T) {
	if got := ToIntFromUint64(math.MaxUint64); got != math.MaxInt {
		t.Fatalf("ToIntFromUint64 溢出未钳制: %d", got)
	}
	if got := ToIntFromUint64(88); got != 88 {
		t.Fatalf("ToIntFromUint64(88) = %d", got)
	}
}

func TestToByte(t *testing.T) {
	if got := ToByte(300); got != math.MaxUint8 {
		t.Fatalf("ToByte(300) = %d", got)
	}
	if got := ToByte(255); got != 255 {
		t.Fatalf("ToByte(255) = %d", got)
	}
}

func TestToRune(t *testing.T) {
	if got := ToRune(-1); got != 0 {
		t.Fatalf("ToRune(-1) = %d", got)
	}
	if got := ToRune(math.MaxInt32 + 1); got != math.MaxInt32 {
		t.Fatalf("ToRune 溢出未钳制: %d", got)
	}
	if got := ToRune('A'); got != 'A' {
		t.Fatalf("ToRune('A') = %d", got)
	}
}

func TestDurationSeconds(t *testing.T) {
	if got := DurationSeconds(30); got != 30*time.Second {
		t.Fatalf("DurationSeconds(30) = %v", got)
	}
	// 纳秒可表示范围内不溢出（MaxInt64/1e9 秒 ≈ 292 年）
	max := time.Duration(math.MaxInt64) / time.Second
	if got := DurationSeconds(uint(max)); got != max*time.Second {
		t.Fatalf("DurationSeconds(上限) = %v, want %v", got, max*time.Second)
	}
}

func TestJoinDials(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"", ""}, ""},
		{[]string{"a"}, "a"},
		{[]string{"a", "", "b"}, "a b"},
		{[]string{"tcp:1", "udp:2"}, "tcp:1 udp:2"},
	}
	for _, c := range cases {
		if got := JoinDials(c.in); strings.Compare(got, c.want) != 0 {
			t.Fatalf("JoinDials(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestWithinPanelWorkDir(t *testing.T) {
	root := PanelWorkDir()
	if strings.Compare(root, "") == 0 {
		t.Fatalf("PanelWorkDir 不应为空")
	}
	if !WithinPanelWorkDir(root) {
		t.Fatalf("工作目录本身应判定为内部")
	}
	if !WithinPanelWorkDir(root + "/sub/dir") {
		t.Fatalf("子路径应判定为内部")
	}
	if WithinPanelWorkDir("") {
		t.Fatalf("空路径应返回 false")
	}
	if WithinPanelWorkDir("/") {
		t.Fatalf("根路径不应判定为内部")
	}
	if WithinPanelWorkDir("/etc/passwd") {
		t.Fatalf("外部路径不应判定为内部")
	}
}

// 启动期注入的 install_dir 优先于 cwd；清空后恢复按 cwd 解析
func TestSetPanelWorkDir(t *testing.T) {
	t.Cleanup(func() { SetPanelWorkDir("") })
	dir := t.TempDir()
	SetPanelWorkDir(dir)
	if strings.Compare(PanelWorkDir(), filepath.Clean(dir)) != 0 {
		t.Fatalf("注入后 PanelWorkDir = %q, want %q", PanelWorkDir(), dir)
	}
	if !WithinPanelWorkDir(filepath.Join(dir, `data`)) {
		t.Fatal("注入目录下的数据子目录应判定为面板内部")
	}
	SetPanelWorkDir("")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(PanelWorkDir(), filepath.Clean(wd)) != 0 {
		t.Fatalf("清空后 PanelWorkDir = %q, want cwd %q", PanelWorkDir(), wd)
	}
}
