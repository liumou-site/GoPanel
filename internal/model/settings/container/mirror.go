// Package container 镜像相关设置的领域结构体。
//
// 配置持久化于框架 KV（key `system.docker_image_mirror`），只作用于
// **面板发起的镜像拉取**（手动拉取 / 镜像更新 / 编排与容器创建），
// 与 daemon.json 的引擎级 registry-mirrors 相互独立。
package container

// ImageMirrorSettings 自定义镜像站配置（保存于 KV `system.docker_image_mirror`）。
type ImageMirrorSettings struct {
	// Mirror 镜像站地址，只存「主机[:端口]」（如 docker.1ms.run）；
	// 保存时会把用户输入的协议与路径去掉 —— 它要拼进镜像引用，
	// 而镜像引用里没有 http(s):// 的位置。留空表示不启用镜像站。
	Mirror string `json:"mirror"`
	// UpdatedAt 最近一次修改时间（Unix 秒，0=从未保存）
	UpdatedAt int64 `json:"updated_at"`
}

// SaveImageMirrorRequest 保存镜像站的请求体。
type SaveImageMirrorRequest struct {
	// Mirror 镜像站地址（可带协议 / 结尾斜杠，服务端归一化；留空表示清除）
	Mirror string `json:"mirror"`
}
