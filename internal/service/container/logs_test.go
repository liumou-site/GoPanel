// logs_test.go 容器 / 编排日志核心逻辑：参数校验、demux 拆帧、行扫描与前缀。
package container

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

func TestNormalizeLogQuery(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(q *containerdata.LogQuery)
		wantErr bool
	}{
		{`单容器合法`, func(q *containerdata.LogQuery) { q.Type = `container`; q.Container = `web` }, false},
		{`编排合法`, func(q *containerdata.LogQuery) { q.Type = `compose`; q.Compose = `shop` }, false},
		{`类型缺失`, func(q *containerdata.LogQuery) { q.Type = ``; q.Container = `web` }, true},
		{`类型非法`, func(q *containerdata.LogQuery) { q.Type = `pod`; q.Container = `web` }, true},
		{`容器目标缺失`, func(q *containerdata.LogQuery) { q.Type = `container` }, true},
		{`编排目标缺失`, func(q *containerdata.LogQuery) { q.Type = `compose` }, true},
		{`tail 上限`, func(q *containerdata.LogQuery) { q.Type = `container`; q.Container = `web`; q.Tail = logTailMax + 1 }, true},
		{`tail 负数`, func(q *containerdata.LogQuery) { q.Type = `container`; q.Container = `web`; q.Tail = -1 }, true},
		{`tail 零=全部`, func(q *containerdata.LogQuery) { q.Type = `container`; q.Container = `web`; q.Tail = 0 }, false},
		{`since 预设`, func(q *containerdata.LogQuery) { q.Type = `container`; q.Container = `web`; q.Since = `4h` }, false},
		{`since 非法`, func(q *containerdata.LogQuery) { q.Type = `container`; q.Container = `web`; q.Since = `yesterday` }, true},
		{`until RFC3339`, func(q *containerdata.LogQuery) {
			q.Type = `container`
			q.Container = `web`
			q.Until = time.Now().Format(time.RFC3339)
		}, false},
		{`until Unix 秒`, func(q *containerdata.LogQuery) { q.Type = `container`; q.Container = `web`; q.Until = `1730000000` }, false},
		{`until 非法`, func(q *containerdata.LogQuery) { q.Type = `container`; q.Container = `web`; q.Until = `now` }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := &containerdata.LogQuery{}
			tc.mutate(q)
			err := NormalizeLogQuery(q)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NormalizeLogQuery(%+v) err = %v, wantErr = %v", q, err, tc.wantErr)
			}
		})
	}
}

// writeLogFrame 手工写一帧 Docker 多路复用日志
// （8 字节头：1B 流类型 + 3B 填充 + 4B 大端长度，随后为载荷）。
func writeLogFrame(buf *bytes.Buffer, t stdcopy.StdType, payload []byte) {
	header := []byte{byte(t), 0, 0, 0, byte(len(payload) >> 24), byte(len(payload) >> 16), byte(len(payload) >> 8), byte(len(payload))}
	buf.Write(header)
	buf.Write(payload)
}

// demuxReader 构造一段 Docker 多路复用日志流（stdout 帧 + stderr 帧）。
func demuxReader(t *testing.T) io.Reader {
	t.Helper()
	var buf bytes.Buffer
	writeLogFrame(&buf, stdcopy.Stdout, []byte("line-a\nline-b\n"))
	writeLogFrame(&buf, stdcopy.Stderr, []byte("line-err\n"))
	return bytes.NewReader(buf.Bytes())
}

// 多路复用流拆帧后按行输出，无 8 字节帧头残留。
func TestScanLogLinesDemux(t *testing.T) {
	pr, pw := io.Pipe()
	go func() {
		_, err := stdcopy.StdCopy(pw, pw, demuxReader(t))
		pw.CloseWithError(err)
	}()
	lines := []string{}
	err := scanLogLines(context.Background(), pr, scanParams{container: `web`, sink: func(l containerdata.LogLine) {
		lines = append(lines, l.Data)
	}})
	if err != nil {
		t.Fatalf("scanLogLines 返回错误: %v", err)
	}
	want := []string{"line-a", "line-b", "line-err"}
	if len(lines) != len(want) {
		t.Fatalf("行数 = %d (%v), want %d", len(lines), lines, len(want))
	}
	for i := range want {
		if strings.Compare(lines[i], want[i]) != 0 {
			t.Errorf("第 %d 行 = %q, want %q", i, lines[i], want[i])
		}
		if strings.Contains(lines[i], "\x01") || strings.Contains(lines[i], "\x00") {
			t.Errorf("第 %d 行残留帧头字节: %q", i, lines[i])
		}
	}
}

// TTY 容器为原始流：逐行透传；prefix 时带 [容器名] 前缀。
func TestScanLogLinesTTYAndPrefix(t *testing.T) {
	raw := strings.NewReader("tty-line-1\ntty-line-2\n")
	lines := []string{}
	err := scanLogLines(context.Background(), raw, scanParams{container: `db`, prefix: true, sink: func(l containerdata.LogLine) {
		lines = append(lines, l.Data)
		if strings.Compare(l.Container, `db`) != 0 {
			t.Errorf("来源容器 = %q, want db", l.Container)
		}
	}})
	if err != nil {
		t.Fatalf("scanLogLines 返回错误: %v", err)
	}
	want := []string{"[db] tty-line-1", "[db] tty-line-2"}
	for i := range want {
		if strings.Compare(lines[i], want[i]) != 0 {
			t.Errorf("第 %d 行 = %q, want %q", i, lines[i], want[i])
		}
	}
}

// ctx 取消时行扫描及时退出。
func TestScanLogLinesContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := scanLogLines(ctx, strings.NewReader("x\nx\n"), scanParams{container: `web`, sink: func(containerdata.LogLine) {}})
	if err == nil {
		t.Fatal("已取消的 ctx 应返回错误")
	}
}
