// Params.go 文件管理域的内部传参（函数之间调用使用）。
package file

// ListParams 目录浏览参数。
type ListParams struct {
	// Path 相对根目录的子路径（空串表示根目录）
	Path string `json:"path" form:"path"` // 路径
	// Keyword 名称关键字过滤（不区分大小写，空串不筛）
	Keyword string `json:"keyword" form:"keyword"` // 关键字
	// SortBy 排序字段：name / size / mod_time
	SortBy string `json:"sort_by" form:"sort_by"`
	// Desc 是否降序
	Desc bool `json:"desc" form:"desc"` // 描述
	// ShowHidden 是否展示隐藏文件（以 . 开头）
	ShowHidden bool `json:"show_hidden" form:"show_hidden"`
}

// ReadParams 文件读取参数。
type ReadParams struct {
	// Path 相对根目录的文件路径
	Path string `json:"path" form:"path"` // 路径
	// MaxBytes 允许读取的最大字节数（<=0 用服务默认值）
	MaxBytes int64 `json:"max_bytes" form:"max_bytes"`
}

// WriteParams 文件写入参数。
type WriteParams struct {
	// Path 相对根目录的文件路径
	Path string `json:"path" form:"path"` // 路径
	// Content 文本内容
	Content string `json:"content" form:"content"` // 配置内容
	// Encoding 文本编码，目前仅支持 utf-8（预留）
	Encoding string `json:"encoding" form:"encoding"` // 文本编码
}

// TargetParams 单目标路径操作参数（重命名 / 删除 / 解压 / 校验等）。
type TargetParams struct {
	// Path 相对根目录的目标路径
	Path string `json:"path" form:"path"` // 路径
	// Name 重命名后的新名称（仅 Rename 使用）
	Name string `json:"name" form:"name"` // 名称
}

// TransferParams 跨路径复制 / 移动参数。
type TransferParams struct {
	// Paths 源路径列表（相对根目录）
	Paths []string `json:"paths" form:"paths"` // 路径配置
	// Target 目标目录（相对根目录，空串表示根目录）
	Target string `json:"target" form:"target"` // 目标
	// Overwrite 目标已存在时是否覆盖
	Overwrite bool `json:"overwrite" form:"overwrite"` // 是否覆盖
}

// CompressParams 压缩参数。
type CompressParams struct {
	// Paths 待压缩的路径列表（相对根目录）
	Paths []string `json:"paths" form:"paths"` // 路径配置
	// Target 压缩包存放目录（相对根目录）
	Target string `json:"target" form:"target"` // 目标
	// Name 压缩包文件名（含扩展名，可省略时按格式补全）
	Name string `json:"name" form:"name"` // 名称
	// Format 压缩格式：zip / tar / tar.gz / tar.bz2 / tar.xz
	Format string `json:"format" form:"format"` // 格式
}

// ChmodParams 权限修改参数。
type ChmodParams struct {
	// Paths 目标路径列表（相对根目录）
	Paths []string `json:"paths" form:"paths"` // 路径配置
	// Mode 八进制权限串，如 `755` / `644`
	Mode string `json:"mode" form:"mode"` // 模式
	// Recursive 目录是否递归
	Recursive bool `json:"recursive" form:"recursive"` // 是否递归
}
