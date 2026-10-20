// protocol.go Guacamole 协议指令编解码（最小实现）。
//
// 指令格式：元素之间以 `,` 分隔、整条以 `;` 结束，每个元素形如
// `LEN.VALUE`，其中 LEN 为 VALUE 的 **UTF-8 字节数**（不是字符数）——
// 这使得指令内部可以自由出现 `,` / `;` / 中文等字符而不需转义。
//
// 本文件只做「按长度前缀切分」这一件事：guacd 的 TCP 字节流与指令边界
// 无关，一次 Read 可能只有半条指令，也可能包含多条，因此必须流式解析；
// 反过来下行必须按指令成帧再写 WS 文本帧（否则多字节字符被切断会导致
// 非法 UTF-8，浏览器直接关闭连接）。
//
// 上游参考实现（github.com/wwt/guac 等）仅供对照，未引入依赖：
// 协议面很小，自研可以精确控制超限防御与错误文案。
package desktop

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
)

const (
	// maxElementBytes 单个元素上限（guacd 自身对单指令有更严格限制，
	// 这里只防 `999999999.` 之类的异常长度导致内存爆炸）
	maxElementBytes = 8 << 20
	// maxLengthDigits 长度字段最多位数（防御无 `.` 的畸形流）
	maxLengthDigits = 8
)

// Instruction 一条 Guacamole 指令（Opcode + 参数）。
type Instruction struct {
	Opcode string   // 指令名（首个元素）
	Args   []string // 指令参数
}

// NewInstruction 构造一条指令。
func NewInstruction(opcode string, args ...string) *Instruction {
	return &Instruction{Opcode: opcode, Args: args}
}

// Encode 编码为可写入 guacd 或 WS 文本帧的字节串。
func (ins *Instruction) Encode() []byte {
	size := len(ins.Opcode) + 8
	for _, arg := range ins.Args {
		size += len(arg) + 8
	}
	buf := make([]byte, 0, size)
	buf = appendElement(buf, ins.Opcode)
	for _, arg := range ins.Args {
		buf = append(buf, ',')
		buf = appendElement(buf, arg)
	}
	return append(buf, ';')
}

// appendElement 追加 `LEN.VALUE` 形式的单个元素。
func appendElement(buf []byte, value string) []byte {
	buf = strconv.AppendInt(buf, int64(len(value)), 10)
	buf = append(buf, '.')
	return append(buf, value...)
}

// instructionReader 流式指令读取器。
type instructionReader struct {
	br *bufio.Reader // 底层缓冲读（跨 TCP 分块）
}

// newInstructionReader 包装一个指令流。
func newInstructionReader(r io.Reader) *instructionReader {
	return &instructionReader{br: bufio.NewReaderSize(r, 16*1024)}
}

// Read 读取下一条完整指令（阻塞直到收齐）。
func (r *instructionReader) Read() (*Instruction, error) {
	ins := &Instruction{}
	for index := 0; ; index++ {
		value, sep, err := r.readElement()
		if err != nil {
			return nil, err
		}
		if index == 0 {
			ins.Opcode = value
		} else {
			ins.Args = append(ins.Args, value)
		}
		if sep == ';' {
			return ins, nil
		}
	}
}

// readElement 读取一个 `LEN.VALUE` 元素及其后的分隔符（`,` 或 `;`）。
func (r *instructionReader) readElement() (string, byte, error) {
	length, err := r.readLength()
	if err != nil {
		return ``, 0, err
	}
	if length == 0 {
		sep, serr := r.br.ReadByte()
		if serr != nil {
			return ``, 0, serr
		}
		if err := validSeparator(sep); err != nil {
			return ``, 0, err
		}
		return ``, sep, nil
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r.br, buf); err != nil {
		return ``, 0, fmt.Errorf(`远程桌面网关指令被截断: %w`, err)
	}
	sep, err := r.br.ReadByte()
	if err != nil {
		return ``, 0, err
	}
	if err := validSeparator(sep); err != nil {
		return ``, 0, err
	}
	return string(buf), sep, nil
}

// validSeparator 校验元素分隔符（`,` 同指令继续、`;` 指令结束）。
func validSeparator(sep byte) error {
	if sep != ',' && sep != ';' {
		return fmt.Errorf(`远程桌面网关指令格式错误（分隔符 %q）`, string(sep))
	}
	return nil
}

// readLength 读取长度前缀（十进制数字，直到 `.`）。
func (r *instructionReader) readLength() (int, error) {
	length := 0
	digits := 0
	for {
		b, err := r.br.ReadByte()
		if err != nil {
			return 0, err
		}
		if b == '.' {
			break
		}
		if b < '0' || b > '9' {
			return 0, fmt.Errorf(`远程桌面网关指令格式错误（长度字段含非法字符 %q）`, string(b))
		}
		length = length*10 + int(b-'0')
		digits++
		if digits > maxLengthDigits || length > maxElementBytes {
			return 0, fmt.Errorf(`远程桌面网关指令长度超限（%d 字节）`, length)
		}
	}
	if digits == 0 {
		return 0, fmt.Errorf(`远程桌面网关指令格式错误（缺少长度字段）`)
	}
	return length, nil
}
