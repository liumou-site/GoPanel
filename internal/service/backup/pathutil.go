// pathutil.go 路径拼接小工具（与 filepath 解耦的语义命名）。
package backup

import "path/filepath"

// joinPath 拼接路径段。
func joinPath(parts ...string) string {
	return filepath.Join(parts...)
}
