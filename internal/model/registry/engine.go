// Package registry 镜像仓库绑定引擎的落库实体。
package registry

// RegistryEngine 镜像仓库与容器引擎的绑定关系。
//
// Engine 存引擎端点（unix:///... 或 tcp://...），不是 kind：同一 kind 可能有
// 多个 rootless Podman / 用户态 Kiri 端点。绑定为空的仓库按「仅默认引擎」
// 处理（见 service/container/registry_auth.go），不需要回填历史数据。
type RegistryEngine struct {
	RegistryId uint   `gorm:"primaryKey;column:registry_id" json:"registry_id"`      // 仓库主键
	Engine     string `gorm:"primaryKey;column:engine;size:300;index" json:"engine"` // 引擎端点
}

// TableName 表名
func (RegistryEngine) TableName() string { return `docker_registry_engine` }
