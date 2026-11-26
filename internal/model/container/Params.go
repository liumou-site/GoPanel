// Params.go 容器管理域的领域说明与内部传参。
//
// 容器列表/网络/卷等视图由 internal/service/container 直接从 Docker Engine API
// 映射（见 service/docker 的 ContainerItem 等），本域暂无落库实体与查询参数。
package container

// BoolItemParams 布尔型配置项的生效比对入参。
//
// 收敛为结构体是因为四个布尔项（live-restore / iptables / ipv6 /
// experimental）的入参里有三对同类型字符串，位置参数一多就成了
// 「谁先谁后」的记忆题；结构体让调用处自带字段名，读起来不用回查签名。
type BoolItemParams struct {
	Key        string // 配置项标识（与 daemon.json 字段同名）
	Label      string // 配置项中文名（界面直接呈现）
	Configured bool   // daemon.json 里写的值
	Runtime    bool   // 引擎实际生效的值
	Note       string // 一致时的一句话说明
}
