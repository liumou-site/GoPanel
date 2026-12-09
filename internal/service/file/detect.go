// detect.go 文件内容的文本/二进制判定。
//
// 判定只看内容，不看扩展名：老实现「头部 4KB 里出现 NUL 就判二进制」把两类
// 文本误伤得很惨 ——
//   - 带 BOM 的 UTF-16 / UTF-32 文本（NUL 是合法编码的一部分）；
//   - GBK/GB18030 编码的中文文本根本不是合法 UTF-8，靠「是不是 UTF-8」判
//     也会成片误杀。
//
// 现规则分层，逐级放宽：
//  1. 认 BOM：UTF-8/16/32 的 BOM 直接判文本（并顺带识别编码）；
//  2. 无 BOM 的 UTF-16LE/BE：ASCII 为主的 UTF-16 文本有大量 0x00 字节，按
//     「奇偶位 NUL 分布」识别，避免把 .reg / .inf 这类 UTF-16 文件判成二进制；
//  3. 编码试探：UTF-8 合法或 GB18030（含 GBK/GB2312）合法即文本；
//  4. 兜底统计：文本控制字符（\t \n \r \f \b \v \x1b）之外的 C0 控制字符、
//     DEL 占比超阈值判二进制。
package file

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// textProbeBytes 内容探测采样长度（8KB）：够覆盖编码试探与统计，又不至于
// 让目录列表（每行一次探测）付出太多 IO。
const textProbeBytes = 8 << 10

// maxTextProbeBytes 超过该大小直接跳过内容探测（大文件读取代价过高），
// 仅凭扩展名结论。低于它的大文件才会真正读一段做判定。
const maxTextProbeBytes = 64 << 20

// binaryControlRatio 兜底统计的二进制判定阈值：非文本 C0 控制字符与 DEL
// 占采样字节的比例超过它即判二进制（二进制文件通常远超 5%）。
const binaryControlRatio = 0.05

// utf16NulRatio 无 BOM 的 UTF-16 识别阈值：奇/偶位中某一侧 NUL 占比超过
// 它，即可认为该侧是 UTF-16 的高字节位。
const utf16NulRatio = 0.3

// utf16MinLen 少于该长度不做 UTF-16 猜测（样本太短，统计不可靠）。
const utf16MinLen = 8

// gbMinSample 少于该样本长度不做 GB18030 结构校验（短样本误判率高）。
const gbMinSample = 64

// LooksLikeText 判断文件内容是否像文本。
//
// 返回 err 表示「读不出内容」——调用方须按二进制处理：把读失败的文件当成
// 可编辑文本，用户保存时会用编辑器内容把原文件覆盖掉（权限不足的系统文件、
// 设备异常、被截断的特殊文件都属于这一类）。空文件（0 字节）判为文本。
func LooksLikeText(path string) (bool, error) {
	// #nosec G304 -- 路径已经过 Resolve 白名单校验
	f, err := os.Open(path)
	if err != nil {
		logger.Warn(`文件可编辑性探测失败：无法打开文件，按二进制处理`,
			zap.String(`path`, path), zap.Error(err))
		return false, err
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, textProbeBytes)
	n, err := f.Read(buf)
	if n <= 0 {
		if err == nil || errors.Is(err, io.EOF) {
			return true, nil // 空文件：无内容，按文本处理
		}
		logger.Warn(`文件可编辑性探测失败：无法读取文件内容，按二进制处理`,
			zap.String(`path`, path), zap.Error(err))
		return false, err
	}
	return textSample(buf[:n]), nil
}

// textSample 对文件头部采样做文本判定（纯函数，便于单测）。
func textSample(sample []byte) bool {
	if len(bytes.TrimSpace(sample)) == 0 {
		return true // 只有空白（含全 NUL 的空洞文件）也算文本
	}
	if enc := bomEncoding(sample); strings.Compare(enc, ``) != 0 {
		return true
	}
	if looksUTF16(sample) {
		return true
	}
	// 去掉尾部被截断的多字节字符：8KB 采样切在字符中间会让编码校验失败
	trimmed := trimPartialRune(sample)
	// 编码试探只有在样本够长时才可信：十几个字节的随机数据很容易凑成合法的
	// GB18030 双字节结构，短样本必须交给控制字符统计。
	if len(trimmed) >= gbMinSample && looksGB18030(trimmed) {
		return true
	}
	if utf8.Valid(trimmed) && !hasRawNul(trimmed) {
		return true
	}
	return controlRatioBelow(trimmed, binaryControlRatio)
}

// bomEncoding 识别 BOM，返回 utf-8 / utf-16le / utf-16be / utf-32le / utf-32be。
func bomEncoding(sample []byte) string {
	switch {
	case bytes.HasPrefix(sample, []byte{0xEF, 0xBB, 0xBF}):
		return `utf-8`
	case bytes.HasPrefix(sample, []byte{0xFF, 0xFE, 0x00, 0x00}):
		return `utf-32le`
	case bytes.HasPrefix(sample, []byte{0x00, 0x00, 0xFE, 0xFF}):
		return `utf-32be`
	case bytes.HasPrefix(sample, []byte{0xFF, 0xFE}):
		return `utf-16le`
	case bytes.HasPrefix(sample, []byte{0xFE, 0xFF}):
		return `utf-16be`
	}
	return ``
}

// looksUTF16 无 BOM 的 UTF-16 猜测：ASCII 为主的 UTF-16 文本，高字节一侧
// 几乎全是 0x00，另一侧则几乎没有。判断「某一侧 NUL 很多、另一侧很少」。
func looksUTF16(sample []byte) bool {
	if len(sample) < utf16MinLen {
		return false
	}
	var oddNul, evenNul, odd, even int
	for i := 0; i+1 < len(sample); i += 2 {
		even++
		odd++
		if sample[i] == 0 {
			evenNul++
		}
		if sample[i+1] == 0 {
			oddNul++
		}
	}
	oddRatio := float64(oddNul) / float64(odd)
	evenRatio := float64(evenNul) / float64(even)
	// LE：低字节在前，高字节位于奇数位；BE 反之
	return (oddRatio >= utf16NulRatio && evenRatio <= 0.05) ||
		(evenRatio >= utf16NulRatio && oddRatio <= 0.05)
}

// trimPartialRune 采样末尾若是被切断的 UTF-8 多字节序列，去掉残片，
// 避免「本来合法的 UTF-8 文本因为切在字符中间被判二进制」。
func trimPartialRune(sample []byte) []byte {
	for i := 1; i <= utf8.UTFMax && i <= len(sample); i++ {
		b := sample[len(sample)-i]
		if b < utf8.RuneSelf {
			return sample // ASCII 结尾，没有残片
		}
		if utf8.RuneStart(b) {
			if !utf8.FullRune(sample[len(sample)-i:]) {
				return sample[:len(sample)-i]
			}
			return sample
		}
	}
	return sample
}

// looksGB18030 粗略校验 GB18030 编码（GBK/GB2312 是其子集）。
//
// 只做结构校验，不做码位表校验 —— 目的是区分「中文文本」与「二进制」，
// 而不是精确转码，结构上能自洽就足以认为它是文本。
func looksGB18030(sample []byte) bool {
	i := 0
	multi := 0 // 多字节字符个数：全是高位字节的随机数据也能凑出自洽结构
	for i < len(sample) {
		b := sample[i]
		switch {
		case b < 0x80:
			i++
		case b == 0x80: // GB18030 中 0x80 非法
			return false
		case b == 0xFF:
			return false
		case i+1 >= len(sample):
			return true // 末尾被截断，前面的结构已全部通过
		case sample[i+1] >= 0x30 && sample[i+1] <= 0x39:
			// GB18030 四字节区：首字节 0x81-0xFE，次字节 0x30-0x39，
			// 第三字节 0x81-0xFE，第四字节 0x30-0x39
			if i+3 >= len(sample) {
				return true
			}
			if sample[i+2] < 0x81 || sample[i+2] > 0xFE ||
				sample[i+3] < 0x30 || sample[i+3] > 0x39 {
				return false
			}
			i += 4
			multi++
		default:
			if sample[i+1] < 0x40 || sample[i+1] == 0x7F || sample[i+1] > 0xFE {
				return false
			}
			i += 2
			multi++
		}
	}
	// 全是多字节字符且没有出现任何 ASCII，随机二进制也能凑出合法结构，要求
	// 至少出现过若干 ASCII 字节（文本里空格、换行、标点总是有的）。
	if multi > 0 && multi*2 >= len(sample) {
		return false
	}
	return true
}

// hasRawNul 样本里是否出现 NUL 字节。
//
// UTF-8 合法但与 NUL 共存 = 二进制（UTF-16 已在前面认掉，UTF-8 文本不会
// 出现 NUL）。随机二进制有时前几 KB 恰好没有坏字节，靠这条兜住。
func hasRawNul(sample []byte) bool {
	return bytes.IndexByte(sample, 0) >= 0
}

// controlRatioBelow 非文本控制字符占比是否低于阈值。
func controlRatioBelow(sample []byte, ratio float64) bool {
	if len(sample) == 0 {
		return true
	}
	bad := 0
	for _, b := range sample {
		if isTextControl(b) {
			continue
		}
		if b < 0x20 || b == 0x7F {
			bad++
		}
	}
	return float64(bad)/float64(len(sample)) <= ratio
}

// isTextControl 文本里允许出现的控制字符：制表、换行、回车、换页、退格、
// 垂直制表、ESC（终端颜色序列在日志里很常见）。
func isTextControl(b byte) bool {
	switch b {
	case '\t', '\n', '\r', '\f', '\b', '\v', 0x1b:
		return true
	}
	return false
}
