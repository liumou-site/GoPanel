// capabilities.go 容器引擎能力矩阵。
//
// 前端不再按引擎类型散落 if/else，而是统一读取这份矩阵决定按钮是否可见、
// 是否禁用以及禁用原因。矩阵分两层：
//   - 静态能力：由引擎类型和适配桥实现决定；
//   - 动态事实：版本、API、存储驱动、rootless、cgroup 版本与扫描器可用性。
package container

// FeatureDisabledError 引擎能力不支持时返回的明确错误，便于 handler 映射 400。
type FeatureDisabledError struct {
	Feature string // 能力键
	Reason  string // 不可用原因
}

func (e *FeatureDisabledError) Error() string {
	if e.Reason == `` {
		return `当前引擎不支持该操作（` + e.Feature + `）`
	}
	return `当前引擎不支持该操作：` + e.Reason
}

// EngineFeature 单项能力。
type EngineFeature struct {
	// Enabled 是否可用。
	Enabled bool `json:"enabled"`
	// Reason 不可用原因（Enabled=true 时为空）。
	Reason string `json:"reason,omitempty"`
}

// EngineCapabilities 一个引擎的能力矩阵与运行事实。
type EngineCapabilities struct {
	// Kind docker / kiri / podman / nerdctl / lxc。
	Kind string `json:"kind"`
	// Label 引擎展示名。
	Label string `json:"label"`
	// Endpoint 引擎端点（已规范化）。
	Endpoint string `json:"endpoint"`
	// Owner 端点所属宿主用户（远程引擎为空）。
	Owner string `json:"owner,omitempty"`
	// Reachable 本轮探测是否可达。
	Reachable bool `json:"reachable"`
	// Message 不可达原因（可达时为空）。
	Message string `json:"message,omitempty"`
	// Version 引擎版本原始串。
	Version string `json:"version,omitempty"`
	// APIVersion Docker Engine API 版本（LXC 适配桥为空）。
	APIVersion string `json:"api_version,omitempty"`
	// StorageDriver 存储驱动（如 overlay2；未知为空）。
	StorageDriver string `json:"storage_driver,omitempty"`
	// Rootless 是否为 rootless 引擎。
	Rootless bool `json:"rootless"`
	// CgroupVersion cgroup v1 / v2（未知为空）。
	CgroupVersion string `json:"cgroup_version,omitempty"`
	// SecurityOptions 引擎安全选项摘要。
	SecurityOptions []string `json:"security_options,omitempty"`
	// Features 能力键 → 能力项。
	Features map[string]EngineFeature `json:"features"`
	// Warnings 探测阶段的非致命告警。
	Warnings []string `json:"warnings,omitempty"`
}

// 能力键（前后端共享字符串，避免魔法值散落）。
const (
	CapContainerUpdate   = `container.update`
	CapContainerPause    = `container.pause`
	CapContainerKill     = `container.kill`
	CapContainerHealth   = `container.health`
	CapContainerEvents   = `container.events`
	CapContainerFiles    = `container.files`
	CapContainerSnapshot = `container.snapshot`
	CapContainerDisk     = `container.disk`
	CapContainerStartup  = `container.startup`
	CapContainerBind     = `container.bind`
	CapContainerArchive  = `container.archive`
	CapImageBuild        = `image.build`
	CapImageScan         = `image.scan`
	CapImageImportExport = `image.import_export`
	CapImageSync         = `image.sync`
	CapCompose           = `compose`
	CapNetworkCRUD       = `network.crud`
	CapVolumeCRUD        = `volume.crud`
	CapDaemonConfig      = `daemon.config`
	CapDaemonRestart     = `daemon.restart`
	CapMirrorConfig      = `mirror.config`
)
