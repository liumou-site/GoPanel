// Package container 镜像相关设置的领域结构体。
//
// 配置持久化于框架 KV（key `system.docker_image_mirror`），只作用于
// **面板发起的镜像拉取**（手动拉取 / 镜像更新 / 编排与容器创建），
// 与 daemon.json 的引擎级 registry-mirrors 相互独立。
package container

// ImageMirrorSettings 面板加速镜像池配置（保存于 KV `system.docker_image_mirror`）。
type ImageMirrorSettings struct {
	// Mirrors 镜像池：主机[:端口] 列表，按拉取尝试顺序排列
	// （如 docker.1ms.run、docker.1panel.live）。用户可自由增删。
	Mirrors []string `json:"mirrors"`
	// Custom 镜像池是否由用户手动管理：
	//   false = 未手动配置，运行时使用「在线且免登录」的自动站点池；
	//   true  = 以 Mirrors 为准（允许为空，表示不使用镜像站、拉取直连）。
	Custom bool `json:"custom"`
	// UpdatedAt 最近一次修改时间（Unix 秒，0=从未保存）
	UpdatedAt int64 `json:"updated_at"`
}

// SaveImageMirrorRequest 保存镜像池的请求体。
type SaveImageMirrorRequest struct {
	// Mirrors 镜像池（可带协议 / 结尾斜杠，服务端归一化）；
	// 空数组表示清空镜像池（拉取直连）。用指针区分「未提交」与「提交空数组」。
	Mirrors *[]string `json:"mirrors"`
	// Auto 恢复自动站点池；与 Mirrors 互斥
	Auto bool `json:"auto"`
}
