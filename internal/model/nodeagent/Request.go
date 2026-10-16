// Request.go nodeagent 域的请求体（入参）。
package nodeagent

// JoinInput 本机接入入参：主节点访问地址 + 节点接入令牌。
//
// 两个入口共用同一语义：面板「本机接入」表单，以及子节点上执行的注册命令
// （gopanel -node-join=<地址> -node-token=<令牌>）。
type JoinInput struct {
	Master string `json:"master"` // 主节点访问地址，如 http://10.0.0.1:12395
	Token  string `json:"token"`  // 主节点下发的节点接入令牌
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
