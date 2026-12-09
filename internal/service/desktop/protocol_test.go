// protocol_test.go Guacamole 指令编解码验证：长度前缀按 UTF-8 字节数、
// 跨分块解析、空元素、畸形长度与超限防御。
package desktop

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// TestInstructionEncode 编码格式：元素为 `LEN.VALUE`，`,` 分隔，`;` 结束。
func TestInstructionEncode(t *testing.T) {
	encoded := string(NewInstruction(`select`, `vnc`).Encode())
	if want := `6.select,3.vnc;`; strings.Compare(encoded, want) != 0 {
		t.Fatalf(`编码结果 = %q, want %q`, encoded, want)
	}
}

// TestInstructionEncodeMultiByte 长度必须是 UTF-8 字节数而不是字符数。
func TestInstructionEncodeMultiByte(t *testing.T) {
	encoded := string(NewInstruction(`name`, `桌面`).Encode())
	// "桌面" 为 6 字节
	if want := `4.name,6.桌面;`; strings.Compare(encoded, want) != 0 {
		t.Fatalf(`编码结果 = %q, want %q`, encoded, want)
	}
}

// TestInstructionEncodeEmptyElement 空元素编码为 `0.`。
func TestInstructionEncodeEmptyElement(t *testing.T) {
	encoded := string(NewInstruction(`connect`, ``, `5900`).Encode())
	if want := `7.connect,0.,4.5900;`; strings.Compare(encoded, want) != 0 {
		t.Fatalf(`编码结果 = %q, want %q`, encoded, want)
	}
}

// TestInstructionDecode 解码完整指令（含指令内部出现的 `,` 与 `;`）。
func TestInstructionDecode(t *testing.T) {
	raw := `4.blob,1.3,11.a,b;c=d;e&f,2.xy;`
	reader := newInstructionReader(strings.NewReader(raw))
	instruction, err := reader.Read()
	if err != nil {
		t.Fatalf(`解析失败: %v`, err)
	}
	if strings.Compare(instruction.Opcode, `blob`) != 0 {
		t.Fatalf(`Opcode = %q, want blob`, instruction.Opcode)
	}
	want := []string{`3`, `a,b;c=d;e&f`, `xy`}
	if len(instruction.Args) != len(want) {
		t.Fatalf(`Args = %v, want %v`, instruction.Args, want)
	}
	for i, value := range want {
		if strings.Compare(instruction.Args[i], value) != 0 {
			t.Fatalf(`Args[%d] = %q, want %q`, i, instruction.Args[i], value)
		}
	}
}

// TestInstructionDecodeChunked 跨分块（一次 Read 只有半条指令）必须能拼回完整指令。
func TestInstructionDecodeChunked(t *testing.T) {
	reader := newInstructionReader(&chunkReader{data: []byte(`4.size,4.1280,3.800;`), chunk: 3})
	instruction, err := reader.Read()
	if err != nil {
		t.Fatalf(`跨块解析失败: %v`, err)
	}
	if strings.Compare(instruction.Opcode, `size`) != 0 || len(instruction.Args) != 2 ||
		strings.Compare(instruction.Args[0], `1280`) != 0 || strings.Compare(instruction.Args[1], `800`) != 0 {
		t.Fatalf(`解析结果异常: %+v`, instruction)
	}
}

// TestInstructionDecodeMultiple 一次缓冲区含多条指令时逐条读出。
func TestInstructionDecodeMultiple(t *testing.T) {
	reader := newInstructionReader(strings.NewReader(`3.nop;3.key,2.65,1.1;`))
	if instruction, err := reader.Read(); err != nil || strings.Compare(instruction.Opcode, `nop`) != 0 {
		t.Fatalf(`第一条指令 = %+v, err = %v`, instruction, err)
	}
	instruction, err := reader.Read()
	if err != nil || strings.Compare(instruction.Opcode, `key`) != 0 || len(instruction.Args) != 2 {
		t.Fatalf(`第二条指令 = %+v, err = %v`, instruction, err)
	}
}

// TestInstructionDecodeInvalidLength 非数字 / 缺少 `.` 的长度字段必须报错而不是死循环。
func TestInstructionDecodeInvalidLength(t *testing.T) {
	for _, raw := range []string{`x.select;`, `.abc;`, `999999999.select;`} {
		reader := newInstructionReader(strings.NewReader(raw))
		if _, err := reader.Read(); err == nil {
			t.Fatalf(`畸形长度 %q 应报错`, raw)
		}
	}
}

// TestInstructionDecodeBadSeparator 元素之间必须是 `,` 或 `;`。
func TestInstructionDecodeBadSeparator(t *testing.T) {
	reader := newInstructionReader(strings.NewReader(`4.name:3.abc;`))
	if _, err := reader.Read(); err == nil {
		t.Fatal(`非法分隔符应报错`)
	}
}

// TestInstructionDecodeTruncated 流被截断时必须返回错误（交由上层断开连接）。
func TestInstructionDecodeTruncated(t *testing.T) {
	reader := newInstructionReader(bytes.NewReader([]byte(`4.nam`)))
	if _, err := reader.Read(); err == nil {
		t.Fatal(`截断指令应报错`)
	}
}

// chunkReader 按固定块大小返回数据，模拟 TCP 分块。
type chunkReader struct {
	data  []byte // 待返回数据
	chunk int    // 单次最多返回字节数
}

// Read 实现 io.Reader。
func (r *chunkReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	size := r.chunk
	if size > len(r.data) {
		size = len(r.data)
	}
	if size > len(p) {
		size = len(p)
	}
	copy(p, r.data[:size])
	r.data = r.data[size:]
	return size, nil
}
