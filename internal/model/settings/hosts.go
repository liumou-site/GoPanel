// Package settings 主机 hosts（/etc/hosts）管理的请求 / 响应结构。
package settings

// HostLine /etc/hosts 的一行。
//
// entry = 可结构化编辑的解析记录（启用 / 禁用 / 行尾备注）；
// raw = 原样保留行（普通注释、空行、无法解析的历史行），保存时原样写回，
// 保证用户的自定义注释不丢。
type HostLine struct {
	Kind      string   `json:"kind"`                // entry | raw
	Enabled   bool     `json:"enabled,omitempty"`   // entry：是否启用（禁用 = 行首注释）
	IP        string   `json:"ip,omitempty"`        // entry：IP（IPv4 / IPv6）
	Hostnames []string `json:"hostnames,omitempty"` // entry：主机名列表
	Comment   string   `json:"comment,omitempty"`   // entry：行尾 # 后的备注
	Raw       string   `json:"raw,omitempty"`       // raw：原文（原样保留）
}

// HostsView /etc/hosts 现状视图。
type HostsView struct {
	Path     string     `json:"path"`               // 文件路径
	Writable bool       `json:"writable"`           // 面板进程是否有写权限
	Lines    []HostLine `json:"lines"`              // 全部行（entry 与 raw 按原顺序）
	Warnings []string   `json:"warnings,omitempty"` // 读取异常提示
}

// HostsSaveRequest 保存 /etc/hosts：整表回传（与查询同构），后端校验后
// 先备份原文件再原子写回。
type HostsSaveRequest struct {
	Lines []HostLine `json:"lines"`
}
