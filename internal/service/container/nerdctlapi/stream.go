package nerdctlapi

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// frameWriter 把容器 stdout/stderr 写成 Docker 多路复用流（8 字节帧头）。
type frameWriter struct {
	dst    io.Writer
	stream byte
}

func (f *frameWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	header := make([]byte, 8)
	header[0] = f.stream
	if len(p) > math.MaxUint32 {
		return 0, fmt.Errorf(`单帧长度超过 Docker 流上限`)
	}
	// #nosec G115 -- 已校验长度不超过 MaxUint32。
	binary.BigEndian.PutUint32(header[4:], uint32(len(p)))
	if _, err := f.dst.Write(header); err != nil {
		return 0, err
	}
	if _, err := f.dst.Write(p); err != nil {
		return 0, err
	}
	return len(p), nil
}
