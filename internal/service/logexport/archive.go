// archive.go ZIP 打包：尾部读取 + 逐行脱敏 + 流式写出。
package logexport

import (
	"archive/zip"
	"bufio"
	"io"
	"os"
	"strings"
)

const (
	// maxFiles 单次导出最多收录的日志文件份数（主日志 + 轮转历史 + 专用日志）
	maxFiles = 10
	// maxFileBytes 单个日志文件的读取上限，超出只取尾部
	maxFileBytes = int64(32) << 20
	// maxTotalBytes 单次导出包内日志原始总量上限
	maxTotalBytes = int64(128) << 20
	// tailMarker 被截断文件的包内后缀（.tail 一眼能看出只有尾部）
	tailMarker = `.tail`
	// readChunk 逐行读取时的初始缓冲（日志行可能很长，bufio 会自动扩容）
	readChunk = 64 << 10
)

// skippedEntry 读取阶段才发现的失败项（并发轮转 / 权限变化）：只跳过，不中断整包。
type skippedEntry struct {
	name   string
	reason string
}

// WriteZip 把选中的日志文件打包写入 w；返回实际写出的条目名（含 README.txt）与被跳过的条目。
//
// 单个文件读取失败（正好被轮转掉、权限变化）只跳过，不中断整包：
// 导出日志这件事本身不该比日志内容更脆弱。跳过项由调用方回显，
// 说明文件里已先按扫描结果列出全部计划收录项。
func WriteZip(w io.Writer, st *Status) (written, skipped []string, err error) {
	zw := zip.NewWriter(w)
	written = make([]string, 0, len(st.Files)+1)

	// 先写说明：包内第一个条目就是「这是什么、为什么少了某些文件」
	if err = writeReadme(zw, st); err != nil {
		return written, nil, err
	}
	written = append(written, readmeName)

	for _, f := range st.Files {
		name, skip, werr := writeLogEntry(zw, f)
		if werr != nil {
			skipped = append(skipped, skip.name+`: `+skip.reason)
			continue
		}
		written = append(written, name)
	}
	return written, skipped, zw.Close()
}

// writeReadme 写入包内说明条目。
func writeReadme(zw *zip.Writer, st *Status) error {
	entry, err := zw.Create(readmeName)
	if err != nil {
		return err
	}
	_, err = io.WriteString(entry, readmeContent(st))
	return err
}

// writeLogEntry 写入单个日志文件（必要时只取尾部），返回包内条目名。
func writeLogEntry(zw *zip.Writer, f FileInfo) (string, skippedEntry, error) {
	src, err := os.Open(f.Path) // #nosec G304 -- 路径来自日志目录扫描（logger.Dir() 下的普通文件）
	if err != nil {
		return ``, skippedEntry{name: f.Name, reason: err.Error()}, err
	}
	defer func() { _ = src.Close() }()

	name, offset := f.Name, int64(0)
	if f.Size > maxFileBytes {
		// 只取尾部：现场几乎总在最后，头部多为历史日常请求
		offset = f.Size - maxFileBytes
		name += tailMarker
	}
	if offset > 0 {
		if _, err = src.Seek(offset, io.SeekStart); err != nil {
			return ``, skippedEntry{name: f.Name, reason: err.Error()}, err
		}
	}
	entry, err := zw.Create(name)
	if err != nil {
		return ``, skippedEntry{name: f.Name, reason: err.Error()}, err
	}
	if err = copyRedacted(entry, src, offset > 0); err != nil {
		return ``, skippedEntry{name: f.Name, reason: err.Error()}, err
	}
	return name, skippedEntry{}, nil
}

// copyRedacted 逐行脱敏拷贝；truncated=true 时丢弃首行（大概率被切成半行）。
func copyRedacted(dst io.Writer, src io.Reader, truncated bool) error {
	br := bufio.NewReaderSize(src, readChunk)
	bw := bufio.NewWriterSize(dst, readChunk)
	first := truncated
	for {
		line, err := br.ReadString('\n')
		if strings.Compare(line, ``) != 0 {
			if first {
				first = false // 尾部窗口的首行是半个 JSON，丢掉比留着误导强
			} else if _, werr := bw.WriteString(redactLine(line)); werr != nil {
				return werr
			}
		}
		if err != nil {
			if err == io.EOF {
				return bw.Flush()
			}
			return err
		}
	}
}
