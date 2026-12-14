// Params.go 容器管理域的领域说明与内部传参。
//
// 容器列表/网络/卷等视图由 internal/service/container 直接从 Docker Engine API
// 映射（见 service/docker 的 ContainerItem 等），本域暂无落库实体与查询参数。
package container

import "io"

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

// EgressRuleParams 单次出站隔离规则下发参数。
//
// 参数过多会影响调用处可读性，统一收敛为结构体：PID 为 0 表示宿主机链，
// 大于 0 表示进入该容器 netns；Suffix 区分 IPv4 /32 与 IPv6 /128 的掩码。
type EgressRuleParams struct {
	PID    int    // 0=宿主机链；>0=容器 netns 进程号
	Bin    string // iptables / ip6tables
	Chain  string // 目标链，如 DOCKER-USER / OUTPUT
	Tag    string // 规则备注，用于后续清理
	IPs    []string
	Suffix string // /32 或 /128
}

// ContainerFileUploadParams 容器内文件上传入参。
//
// 六个参数收成一个结构体，避免调用处出现同类型字符串连续排列；Content 由
// handler 直接给出 multipart 文件流，Size 用于 tar 头与大小上限校验。
type ContainerFileUploadParams struct {
	ContainerID string
	TargetDir   string
	Filename    string
	Content     io.Reader
	Size        int64
	Endpoint    string
}
