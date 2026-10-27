// Params.go 操作日志域的内部传参与查询参数。
package operationlog

// ListParams 操作日志列表查询参数（空串表示不过滤）。
type ListParams struct {
	Category string // 事件分类：write / login / block
	Action   string // 动作标识：login / create / block_entry ...
	Username string // 操作账号
	IP       string // 来源 IP
	Path     string // 路径关键字（模糊匹配）
	Success  string // 成功：Y / N
	Day      string // 日期（YYYY-MM-DD）
	Page     int    // 页码
	Size     int    // 每页条数
}

// SearchParams 列表接口的查询串（handler 绑定用，含分页默认值）。
type SearchParams struct {
	ListParams
}
