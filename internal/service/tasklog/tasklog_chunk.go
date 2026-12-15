// 任务日志增量读取（自 tasklog.go 拆分，保持单文件行数受控）。
package tasklog

import (
	"io"
	"os"
)

// Chunk 增量读取结果。
type Chunk struct {
	Content string `json:"logs"`   // 本次新增的日志原文（前端按 logs 字段读取）
	Offset  int64  `json:"offset"` // 下次请求应携带的偏移量
	Size    int64  `json:"size"`   // 读取时文件大小
	Reset   bool   `json:"reset"`  // 文件被截断/轮转，offset 已重置
}

// ReadFrom 从 offset 开始读取新增日志，单次最多 readLimitBytes。
// offset < 0 或超过文件大小时从头读；文件大于窗口时从末尾窗口读并标记 Reset，
// 避免前端追不上超大日志时每次都在文件头部做无效读取。
func ReadFrom(id, typ string, offset int64) Chunk {
	chunk := Chunk{}
	path := Path(id, typ)
	// #nosec G304 -- 路径由 FileName 白名单过滤后拼接（见 FileName 注释）
	f, err := os.Open(path)
	if err != nil {
		return chunk
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return chunk
	}
	size := info.Size()
	chunk.Size = size
	start := offset
	if start < 0 || start > size {
		start = 0
		chunk.Reset = true
	}
	if size-start > readLimitBytes {
		start = size - readLimitBytes
		chunk.Reset = true
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return chunk
	}
	buf, err := io.ReadAll(io.LimitReader(f, size-start))
	if err != nil {
		return chunk
	}
	chunk.Content = string(buf)
	chunk.Offset = start + int64(len(buf))
	return chunk
}
