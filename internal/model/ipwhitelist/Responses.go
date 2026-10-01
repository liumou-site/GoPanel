// Responses.go IP 白名单域的读操作响应体（出参）。
package ipwhitelist

// Row IP 白名单条目对外视图。
type Row struct {
	ID      int    `json:"id"`      // ID
	IP      string `json:"ip"`      // IP地址
	Remark  string `json:"remark"`  // 备注
	Created int64  `json:"created"` // 创建时间（Unix 秒）
}

// ListResult IP 白名单列表响应。
type ListResult struct {
	List  []Row `json:"list"`  // 列表
	Total int   `json:"total"` // 总计
}

// Result 单个 IP 操作响应。
type Result struct {
	IP string `json:"ip"` // IP地址
}
