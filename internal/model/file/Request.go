// Request.go 文件管理域的写操作请求体（入参）。
//
// 约定：路径一律为「相对文件管理根目录」的子路径，服务层统一校验越界。
package file

// WriteRequest 保存文本文件内容。
type WriteRequest struct {
	Path    string `json:"path" binding:"required"` // 路径
	Content string `json:"content"`                 // 配置内容
}

// RenameRequest 重命名文件或目录。
type RenameRequest struct {
	Path string `json:"path" binding:"required"` // 路径
	Name string `json:"name" binding:"required"` // 名称
}

// DeleteRequest 删除文件或目录。
type DeleteRequest struct {
	Paths []string `json:"paths" binding:"required"` // 路径配置
}

// TransferRequest 复制 / 移动文件或目录。
type TransferRequest struct {
	Paths     []string `json:"paths" binding:"required"` // 路径配置
	Target    string   `json:"target"`                   // 目标
	Overwrite bool     `json:"overwrite"`                // 是否覆盖
}

// CompressRequest 压缩文件或目录。
type CompressRequest struct {
	Paths  []string `json:"paths" binding:"required"` // 路径配置
	Target string   `json:"target"`                   // 目标
	Name   string   `json:"name" binding:"required"`  // 名称
	Format string   `json:"format"`                   // 格式
}

// ExtractRequest 解压压缩包。
type ExtractRequest struct {
	Path   string `json:"path" binding:"required"` // 路径
	Target string `json:"target"`                  // 目标
}

// ChmodRequest 修改权限。
type ChmodRequest struct {
	Paths     []string `json:"paths" binding:"required"` // 路径配置
	Mode      string   `json:"mode" binding:"required"`  // 模式
	Recursive bool     `json:"recursive"`                // 是否递归
}

// MkdirRequest 新建目录。
type MkdirRequest struct {
	Path string `json:"path" binding:"required"` // 路径
}

// CreateRequest 新建空文件。
type CreateRequest struct {
	Path string `json:"path" binding:"required"` // 路径
}
