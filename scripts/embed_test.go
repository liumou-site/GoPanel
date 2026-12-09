// embed_test.go 嵌入脚本的取出口径：文件名映射、内容完整性、行尾纯净。
//
// ⚠️ 行尾必须 LF：go:embed 原样带上文件字节，若脚本被 CRLF 污染
// （Windows 工作区误提交、编辑器转换），bash 在目标机上一行 `\r` 就
// 报「command not found」—— 这类问题在编译期不报错，只能在这里拦。
package scripts

import (
	"errors"
	"strings"
	"testing"
)

func TestSetupScript(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		wantName string
		contains string // 链路核心组件，确认取到的是对应会话的脚本而非串了文件
	}{
		{kind: `x11`, wantName: FileX11, contains: `x11vnc`},
		{kind: `wayland`, wantName: FileWayland, contains: `wayvnc`},
	} {
		name, content, err := SetupScript(tc.kind)
		if err != nil {
			t.Fatalf("SetupScript(%s) 意外失败: %v", tc.kind, err)
		}
		if strings.Compare(name, tc.wantName) != 0 {
			t.Errorf("SetupScript(%s) 文件名 = %q，期望 %q", tc.kind, name, tc.wantName)
		}
		if strings.Compare(content, ``) == 0 {
			t.Errorf("SetupScript(%s) 内容为空（嵌入产物缺失）", tc.kind)
		}
		if !strings.HasPrefix(content, `#!`) {
			t.Errorf("SetupScript(%s) 缺少 shebang，首行: %q", tc.kind, firstLine(content))
		}
		if !strings.Contains(content, tc.contains) {
			t.Errorf("SetupScript(%s) 未包含核心组件 %s，疑似嵌错文件", tc.kind, tc.contains)
		}
		if strings.ContainsRune(content, '\r') {
			t.Errorf("SetupScript(%s) 含 CR（CRLF 污染），bash 在 Linux 上会解析失败", tc.kind)
		}
	}
}

func TestSetupScriptUnknownKind(t *testing.T) {
	for _, kind := range []string{``, `gnome`, `X11`, `../install.sh`} {
		_, _, err := SetupScript(kind)
		if !errors.Is(err, ErrScriptNotFound) {
			t.Errorf("SetupScript(%q) 应返回 ErrScriptNotFound，实际 %v", kind, err)
		}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
