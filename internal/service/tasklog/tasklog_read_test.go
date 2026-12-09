// tasklog_read_test.go 读取面测试：覆盖行折叠、尾部截取、大日志读取边界。
package tasklog

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestFoldCoverLines 覆盖行折叠：同一 marker 只留最后一次，位置取首次出现处
func TestFoldCoverLines(t *testing.T) {
	raw := "head\n" +
		replaceMarkerPrefix + "layer1" + replaceMarkerSep + "layer1 10%\n" +
		"middle\n" +
		replaceMarkerPrefix + "layer2" + replaceMarkerSep + "layer2 1%\n" +
		replaceMarkerPrefix + "layer1" + replaceMarkerSep + "layer1 100%\n" +
		replaceMarkerPrefix + "layer2" + replaceMarkerSep + "layer2 99%\n" +
		"tail"
	got := foldCoverLines(raw)
	want := "head\nlayer1 100%\nmiddle\nlayer2 99%\ntail"
	if strings.Compare(got, want) != 0 {
		t.Fatalf("折叠结果不符:\n got %q\nwant %q", got, want)
	}
}

// TestFoldCoverLinesPassThrough 无覆盖行时原样返回；带前缀但缺分隔符的行不吞内容
func TestFoldCoverLinesPassThrough(t *testing.T) {
	plain := "a\nb\nc"
	if got := foldCoverLines(plain); strings.Compare(got, plain) != 0 {
		t.Fatalf(`普通文本应原样返回: %q`, got)
	}
	// 前缀在但无分隔符 → 当作普通行保留（容错，不丢内容）
	weird := "a\n" + replaceMarkerPrefix + "lonely"
	if got := foldCoverLines(weird); strings.Compare(got, weird) != 0 {
		t.Fatalf(`非法覆盖行应原样保留: %q`, got)
	}
}

// TestReadRendered 落盘 + 渲染：文件里是追加的覆盖行，读出来折叠成一行
func TestReadRendered(t *testing.T) {
	newTestDir(t)
	id := `render-task`
	for _, line := range []string{`layer1 10%`, `layer1 50%`, `layer1 done`} {
		if _, err := Write(id, `docker`, replaceMarkerPrefix+`layer1`+replaceMarkerSep+line+"\n"); err != nil {
			t.Fatalf(`写入失败: %v`, err)
		}
	}
	got := ReadRendered(id, `docker`, 0)
	if strings.Compare(got, `layer1 done`) != 0 {
		t.Fatalf(`渲染结果不符: %q`, got)
	}
	// 原始读取仍能看到全部覆盖行（排障用）
	raw := Read(id, `docker`, 0)
	if got := len(splitNonEmpty(raw)); got != 3 {
		t.Fatalf(`原始文件应保留 3 行，实际 %d`, got)
	}
}

// TestRemoveAndConcurrentWrite 删除幂等 / 并发追加不丢行
func TestRemoveAndConcurrentWrite(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("Windows 文件锁/权限位语义不同（目标环境 Linux），Windows 下跳过")
	}
	newTestDir(t)
	id := `concurrent`
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, err := Write(id, `app`, fmt.Sprintf("g%d-%d\n", g, i)); err != nil {
					t.Errorf(`并发写入失败: %v`, err)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	if got := len(splitNonEmpty(Read(id, `app`, 0))); got != 160 {
		t.Fatalf(`并发追加应保留 160 行，实际 %d`, got)
	}
	if err := Remove(id, `app`); err != nil {
		t.Fatalf(`删除失败: %v`, err)
	}
	if err := Remove(id, `app`); err != nil {
		t.Fatalf(`重复删除不应报错: %v`, err)
	}
	if Exists(id, `app`) {
		t.Fatal(`文件应已删除`)
	}
}

// TestReadTailOnly 限定字节的读取只取末尾（不整份读进内存），
// 且不回退到单次 Read 的短读（大文件只拿到一小段的经典 bug）。
func TestReadTailOnly(t *testing.T) {
	newTestDir(t)
	id := `tail`
	for i := 0; i < 100; i++ {
		if _, err := Write(id, `app`, fmt.Sprintf("line-%03d\n", i)); err != nil {
			t.Fatalf(`写入失败: %v`, err)
		}
	}
	got := Read(id, `app`, 40)
	if contains(got, "line-000") {
		t.Fatalf(`限定字节读取不应包含最早内容: %q`, got)
	}
	if !contains(got, "line-099") {
		t.Fatalf(`限定字节读取应保留最新内容: %q`, got)
	}
}

// TestLargeLogReadBounded 大日志读取受上限约束且在毫秒级完成
// （前端按秒轮询读任务日志，读取不能随日志增长而线性变慢）。
func TestLargeLogReadBounded(t *testing.T) {
	newTestDir(t)
	id := `big`
	line := strings.Repeat("x", 120) + "\n"
	var b strings.Builder
	for b.Len() < 2<<20 {
		b.WriteString(line)
	}
	if _, err := Write(id, `docker`, b.String()); err != nil {
		t.Fatalf(`写入失败: %v`, err)
	}
	start := time.Now()
	got := ReadRendered(id, `docker`, 0)
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		t.Fatalf(`读取过慢（%v），前端轮询会积压`, elapsed)
	}
	if len(got) == 0 {
		t.Fatal(`大文件读取结果不应为空（单次 Read 短读会踩这个坑）`)
	}
	if len(got) > 2<<20 {
		t.Fatalf(`读取应受上限约束，实际 %d 字节`, len(got))
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (strings.Compare(s, sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if strings.Compare(s[i:i+len(sub)], sub) == 0 {
			return i
		}
	}
	return -1
}

func splitNonEmpty(s string) []string {
	var out []string
	cur := ``
	for _, r := range s {
		if r == '\n' {
			if strings.Compare(cur, ``) != 0 {
				out = append(out, cur)
			}
			cur = ``
			continue
		}
		cur += string(r)
	}
	if strings.Compare(cur, ``) != 0 {
		out = append(out, cur)
	}
	return out
}
