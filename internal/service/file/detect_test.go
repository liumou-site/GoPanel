package file

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// utf16LE 把 ASCII 文本编码成 UTF-16LE（不写 BOM）。
func utf16LE(s string) []byte {
	out := make([]byte, 0, len(s)*2)
	for _, r := range s {
		out = append(out, byte(r), byte(r>>8))
	}
	return out
}

func TestTextSample(t *testing.T) {
	cases := []struct {
		name  string
		input []byte
		want  bool
	}{
		{"空内容", nil, true},
		{"纯空白", []byte(" \n\t\r\n"), true},
		{"ASCII 脚本", []byte("#!/bin/sh\necho hi\n"), true},
		{"中文 UTF-8", []byte("# 配置文件\nname=中文内容\n"), true},
		{"终端颜色日志", []byte("\x1b[32mOK\x1b[0m 启动完成\n"), true},
		{"UTF-8 BOM", append([]byte{0xEF, 0xBB, 0xBF}, []byte("name=值\n")...), true},
		{"UTF-16LE BOM", append([]byte{0xFF, 0xFE}, utf16LE("Windows Registry\r\n")...), true},
		{"UTF-16BE BOM", append([]byte{0xFE, 0xFF}, []byte{0x00, 'a', 0x00, 'b'}...), true},
		{"无 BOM UTF-16LE", utf16LE("hello world this is utf16 text\r\n"), true},
		{"GBK 中文", []byte{0xC5, 0xE4, 0xD6, 0xC3, 0xCE, 0xC4, 0xBC, 0xFE, '\n'}, true},
		{"PNG 头", []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}, false},
		{"ELF 头", []byte{0x7F, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00, 0x00, 0x00}, false},
		{"随机二进制", []byte{0x01, 0x02, 0x00, 0x03, 0x7F, 0x00, 0x04, 0x05, 0x00, 0x06}, false},
	}
	for _, c := range cases {
		if got := textSample(c.input); got != c.want {
			t.Errorf("%s: textSample()=%v want %v", c.name, got, c.want)
		}
	}
}

// 采样切在多字节字符中间不应误判为二进制。
func TestTextSampleCutMidRune(t *testing.T) {
	// 末尾是被截断的 3 字节汉字
	sample := append(bytes.Repeat([]byte("配置项=值\n"), 10), 0xE4, 0xB8)
	if !textSample(sample) {
		t.Fatal("被截断的多字节字符不应判为二进制")
	}
}

func TestIsTextFileByContent(t *testing.T) {
	root := withRoot(t)
	cases := []struct {
		name string
		file string
		body []byte
		want bool
	}{
		{"无扩展名 nginx 配置", "vhost.conf.bak", []byte("server {\n  listen 80;\n}\n"), true},
		{"无扩展名 hosts", "hosts", []byte("127.0.0.1 localhost\n"), true},
		{"GBK 编码 txt", "gbk.txt", []byte{0xC5, 0xE4, 0xD6, 0xC3, '\n'}, true},
		{"文本扩展名但内容是二进制", "fake.txt", []byte{0x00, 0x01, 0x02, 0x03, 0x00, 0x7F}, false},
		{"二进制扩展名", "img.png", []byte("hello text"), false},
	}
	for _, c := range cases {
		p := filepath.Join(root, c.file)
		if err := os.WriteFile(p, c.body, 0o644); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := isTextFile(p, info.Size()); got != c.want {
			t.Errorf("%s: isTextFile()=%v want %v", c.name, got, c.want)
		}
	}
}

// 读不到内容的文件必须按二进制处理：否则保存会用编辑器内容覆盖原文件。
func TestLooksLikeTextUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root 不受权限位限制")
	}
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	if ok, err := LooksLikeText(path); err == nil || ok {
		t.Fatalf("读失败应按二进制处理：ok=%v err=%v", ok, err)
	}
}

// 目录列表与预览用同一判据：UTF-16 的 .reg 在列表里就是文本。
func TestListUTF16Text(t *testing.T) {
	root := withRoot(t)
	body := append([]byte{0xFF, 0xFE}, utf16LE("Windows Registry Editor\r\n")...)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if entry := entryOf(``, root, "a.txt", info); !entry.IsText {
		t.Fatalf("UTF-16 文本应判为文本：%+v", entry)
	}
}
