// Responses.go 文件管理域的读操作响应体（出参）。
package file

import "time"

// Entry 目录项（文件或子目录）。
type Entry struct {
	Name       string    `json:"name"`        // 名称
	Path       string    `json:"path"`        // 相对根目录的完整路径
	Kind       string    `json:"kind"`        // dir / file / symlink / other
	Size       int64     `json:"size"`        // 字节数（目录为 0）
	Mode       string    `json:"mode"`        // 权限串，如 -rw-r--r--
	ModeOctal  string    `json:"mode_octal"`  // 八进制权限，如 644
	ModTime    time.Time `json:"mod_time"`    // 修改时间
	IsSymlink  bool      `json:"is_symlink"`  // 是否符号链接
	IsReadonly bool      `json:"is_readonly"` // 是否只读
	// IsText 是否判定为可在线编辑的文本文件（按扩展名黑名单 + 内容探测）
	IsText bool `json:"is_text"` // 是否文本文件
	// IsArchive 是否识别为受支持的压缩包
	IsArchive bool `json:"is_archive"` // 是否压缩包
}

// DirView 目录浏览视图。
type DirView struct {
	Path       string  `json:"path"`        // 当前相对路径（根为空串）
	AbsPath    string  `json:"abs_path"`    // 当前绝对路径（脱敏前的展示值）
	Parent     string  `json:"parent"`      // 上级相对路径
	Name       string  `json:"name"`        // 当前目录名（根为 /）
	Root       string  `json:"root"`        // 文件管理根目录
	Total      int     `json:"total"`       // 目录项总数
	DirCount   int     `json:"dir_count"`   // 子目录数量
	FileCount  int     `json:"file_count"`  // 文件数量
	Entries    []Entry `json:"entries"`     // 目录项列表
	Truncated  bool    `json:"truncated"`   // 是否因条目过多被截断
	CanWrite   bool    `json:"can_write"`   // 当前目录是否可写
	CanExecute bool    `json:"can_execute"` // 当前目录是否可执行（可进入）
}

// FileContentView 文本文件内容视图。
type FileContentView struct {
	Path      string    `json:"path"`      // 相对路径
	AbsPath   string    `json:"abs_path"`  // 绝对路径
	Name      string    `json:"name"`      // 文件名
	Size      int64     `json:"size"`      // 字节数
	ModTime   time.Time `json:"mod_time"`  // 修改时间
	Content   string    `json:"content"`   // 文本内容
	Truncated bool      `json:"truncated"` // 是否因超限被截断
	Encoding  string    `json:"encoding"`  // 当前按此编码解析
}

// TargetResult 单路径操作的返回结果（新建 / 重命名 / 解压等）。
type TargetResult struct {
	Path string `json:"path"` // 路径
	Name string `json:"name"` // 名称
}

// BatchResult 批量操作的返回结果。
type BatchResult struct {
	Succeeded []string `json:"succeeded"` // 成功的相对路径
	Failed    []string `json:"failed"`    // 失败的项（`路径: 原因`）
}

// DiskUsage 目录/文件容量统计结果。
type DiskUsage struct {
	Path      string `json:"path"`       // 相对路径
	AbsPath   string `json:"abs_path"`   // 绝对路径
	Bytes     int64  `json:"bytes"`      // 总字节数
	FileCount int64  `json:"file_count"` // 文件数量
	DirCount  int64  `json:"dir_count"`  // 目录数量
	Elapsed   int64  `json:"elapsed"`    // 统计耗时（毫秒）
}

// ArchiveEntry 压缩包内的单个条目（预览用）。
type ArchiveEntry struct {
	Name  string `json:"name"`   // 名称
	Size  int64  `json:"size"`   // 大小
	IsDir bool   `json:"is_dir"` // 是否目录
}

// FilePathResponse 相对路径定位响应。
type FilePathResponse struct {
	Path string `json:"path"` // 相对根目录的路径
}

// FileSavedResponse 保存/落盘结果响应。
type FileSavedResponse struct {
	Path string `json:"path"` // 相对根目录的路径
	Name string `json:"name"` // 文件名
}
