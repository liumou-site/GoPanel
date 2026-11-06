// archive_entry.go 归档条目信息辅助（与 archive.go 拆分以控制单文件行数）。
package backup

import (
	"io/fs"
	"os"
	"path/filepath"
)

// entryInfo 实现 fs.DirEntry 的最小包装（tarGzEntries 用）。
type entryInfo struct {
	full string
	info os.FileInfo
}

// Name 条目名（取路径基名）。
func (e *entryInfo) Name() string { return filepath.Base(e.full) }

// IsDir 是否目录。
func (e *entryInfo) IsDir() bool { return e.info.IsDir() }

// Type 条目类型。
func (e *entryInfo) Type() fs.FileMode { return e.info.Mode().Type() }

// Info 文件信息。
func (e *entryInfo) Info() (os.FileInfo, error) { return e.info, nil }
