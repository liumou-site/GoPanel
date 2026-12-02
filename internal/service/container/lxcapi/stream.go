package lxcapi

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sync"
)

// frameWriter 实现 Docker 的 8 字节多路复用帧：
// [streamType, 0, 0, 0, 4 字节大端长度, payload]。
// 非 TTY exec 必须使用该格式，否则 stdcopy.StdCopy 读不到输出。
type frameWriter struct {
	w  io.Writer
	mu sync.Mutex
}

func newFrameWriter(w io.Writer) *frameWriter { return &frameWriter{w: w} }

func (f *frameWriter) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(p) == 0 {
		return 0, nil
	}
	hdr := make([]byte, 8)
	hdr[0] = 1
	if len(p) > math.MaxUint32 {
		return 0, fmt.Errorf(`单帧长度超过 Docker 流上限`)
	}
	// #nosec G115 -- 已校验长度不超过 MaxUint32。
	binary.BigEndian.PutUint32(hdr[4:], uint32(len(p)))
	if _, err := f.w.Write(hdr); err != nil {
		return 0, err
	}
	if _, err := f.w.Write(p); err != nil {
		return 0, err
	}
	return len(p), nil
}
