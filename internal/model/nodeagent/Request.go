// Request.go nodeagent 域的请求体（入参）。
package nodeagent

// JoinInput 本机接入入参：只填主节点访问地址。
//
// 不再需要粘贴令牌：保存地址后本机生成申请凭据并主动向主节点发起接入
// 申请，由主节点管理员在「主机节点 - 待审批」里同意或拒绝。
type JoinInput struct {
	Master string `json:"master"` // 主节点访问地址，如 http://10.0.0.1:12395
	// Address 主节点访问本机面板的地址（可选）：多网卡 / NAT / 反代部署下
	// 自动推断可能推不出可达地址，此时由用户显式指定。
	Address string `json:"address"`
}

// ConfigPush 主节点推送配置到节点 /api/agent/config 的请求体。
//
// 主节点（service/hostnode）与子节点（service/nodeagent）共用本类型，
// 协议只有一处定义，改字段两端一起变。
type ConfigPush struct {
	Type    string `json:"type"`    // 配置类型：caddyfile / nginx
	Name    string `json:"name"`    // 配置文件名（不含路径分隔符）
	Content string `json:"content"` // 配置内容
}
