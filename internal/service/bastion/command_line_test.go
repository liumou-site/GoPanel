package bastion

import (
	"strings"
	"testing"
)

func TestLineBufferBasicEnter(t *testing.T) {
	b := newLineBuffer()
	b.Feed([]byte("ls -l\r"))
	lines := b.Flush()
	if len(lines) != 1 || strings.Compare(lines[0], "ls -l") != 0 {
		t.Fatalf("应切出一条命令: %#v", lines)
	}
}

func TestLineBufferBackspace(t *testing.T) {
	b := newLineBuffer()
	// 敲 `rm -rfx` 再退格成 `rm -rf`
	b.Feed([]byte("rm -rfx\x7f\r"))
	lines := b.Flush()
	if len(lines) != 1 || strings.Compare(lines[0], "rm -rf") != 0 {
		t.Fatalf("退格未生效: %#v", lines)
	}
}

func TestLineBufferCtrlUClears(t *testing.T) {
	b := newLineBuffer()
	// ^U 清行后只剩后半段
	b.Feed([]byte("rm -rf /\x15ls\r"))
	lines := b.Flush()
	if len(lines) != 1 || strings.Compare(lines[0], "ls") != 0 {
		t.Fatalf("^U 未清行: %#v", lines)
	}
}

func TestLineBufferCtrlCWipes(t *testing.T) {
	b := newLineBuffer()
	b.Feed([]byte("rm -rf\x17ls\r"))
	lines := b.Flush()
	if len(lines) != 1 {
		t.Fatalf("应切出一条: %#v", lines)
	}
	if strings.Compare(lines[0], "rm -rfls") == 0 {
		t.Fatalf("^W 未生效: %#v", lines)
	}
}

func TestLineBufferDropsAnsiSequence(t *testing.T) {
	b := newLineBuffer()
	// 方向键（ESC [ A）与颜色序列不应进入命令
	b.Feed([]byte("\x1b[A\x1b[32mls\x1b[0m -l\r"))
	lines := b.Flush()
	if len(lines) != 1 || strings.Compare(lines[0], "ls -l") != 0 {
		t.Fatalf("ANSI 序列未过滤: %#v", lines)
	}
}

func TestLineBufferTrimsPrompt(t *testing.T) {
	b := newLineBuffer()
	b.Feed([]byte("root@web-1:~# rm -rf /tmp/x\r"))
	lines := b.Flush()
	if len(lines) != 1 || strings.Compare(lines[0], "rm -rf /tmp/x") != 0 {
		t.Fatalf("提示符未裁掉: %#v", lines)
	}
}

func TestTrimPromptKeepsPlainCommand(t *testing.T) {
	if got := trimPrompt("echo hi"); strings.Compare(got, "echo hi") != 0 {
		t.Fatalf("无提示符的命令不应被裁: %q", got)
	}
}

func TestLineBufferIgnoresEmptyAndShort(t *testing.T) {
	b := newLineBuffer()
	b.Feed([]byte("\r\r\n "))
	if lines := b.Flush(); len(lines) != 0 {
		t.Fatalf("空行不应产出命令: %#v", lines)
	}
}
