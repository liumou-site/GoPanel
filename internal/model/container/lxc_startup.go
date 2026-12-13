// lxc_startup.go LXC 容器开机自启与启动顺序模型。
//
// 对应 PVE 的 onboot + startup(order) 语义：配置写入 lxc.start.auto /
// lxc.start.order / lxc.start.delay，由 lxc-autostart 在宿主机启动时按
// order 升序执行，数字越小越先启动。
package container

// LXC 启动策略标签：写入 Docker Inspect / Summary 的 Labels，详情与列表
// 无需再读容器 config 即可还原自启状态。
const (
	LabelLXCStartOnBoot = `gopanel.start_on_boot`
	LabelLXCStartOrder  = `gopanel.start_order`
)

// LXC 启动顺序范围；0 表示历史容器尚未写入 order。
const (
	LXCStartOrderMin     = 1
	LXCStartOrderMax     = 100
	LXCStartOrderDefault = 100
)

// LXCStartupInfo LXC 容器开机自启与启动顺序。
type LXCStartupInfo struct {
	Name string `json:"name"`
	// OnBoot 宿主机启动时是否自动拉起容器。
	OnBoot bool `json:"onboot"`
	// StartOrder 启动顺序，数字越小越先启动；0 表示尚未设置。
	StartOrder int `json:"start_order"`
	// DelaySeconds lxc.start.delay 的值；未配置时为 0。
	DelaySeconds int `json:"delay_seconds"`
}

// LXCStartupUpdate 调整 LXC 容器开机自启与启动顺序。
type LXCStartupUpdate struct {
	Name       string `json:"name" binding:"required"`
	OnBoot     bool   `json:"onboot"`
	StartOrder int    `json:"start_order"`
}
