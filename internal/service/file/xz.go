// xz.go xz 解压支持。
//
// 标准库没有 xz，选用主流纯 Go 实现 github.com/ulikunitz/xz
// （1Panel 等面板在 Go 侧同样依赖纯 Go 实现，避免调用外部 xz 命令）。
package file

import (
	"io"

	"github.com/ulikunitz/xz"
)

// newXZReader 构造 xz 读取器，返回读取流与收尾函数。
// 标准库 tar 读取需要完整流，这里直接返回解压后的 Reader（无需显式关闭）。
func newXZReader(r io.Reader) (io.Reader, func(), error) {
	reader, err := xz.NewReader(r)
	if err != nil {
		return nil, func() {}, err
	}
	return reader, func() {}, nil
}
