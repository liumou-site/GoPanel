// Params.go 防火墙域的内部传参（函数之间调用使用）。
// 规则结构 Rule 见 model.go；状态/环境/实现选项作为出参见 Responses.go。
package firewall

// 列表分页约定（与 bastion / certificate 等域保持一致）：
//   - Page < 1 视为第 1 页；
//   - Size == 0 使用默认每页条数；
//   - Size < 0 表示不分页（返回全部，跨节点综合视图聚合用）。
const (
	// DefaultPageSize 列表默认每页条数
	DefaultPageSize = 20
	// MaxPageSize 单页条数上限（防止一次拉爆整表）
	MaxPageSize = 500
)

// RulePageQuery 规则列表分页参数。
type RulePageQuery struct {
	Page          int  // 页码（<1 → 1）
	Size          int  // 每页条数（0 → 20，<0 → 不分页，>500 → 500）
	ExcludeDocker bool // 是否在分页前剔除 Docker 自动配置的规则
}

// Normalize 规范化分页参数（非法值回退到约定值，不报错）。
func (q *RulePageQuery) Normalize() {
	if q == nil {
		return
	}
	normalizePaging(&q.Page, &q.Size)
}

// ForwardPageQuery 端口转发列表分页参数。
type ForwardPageQuery struct {
	Page int // 页码（<1 → 1）
	Size int // 每页条数（0 → 20，<0 → 不分页，>500 → 500）
}

// Normalize 规范化分页参数。
func (q *ForwardPageQuery) Normalize() {
	if q == nil {
		return
	}
	normalizePaging(&q.Page, &q.Size)
}

// normalizePaging 页码 / 每页条数规范化（两个分页参数结构共用同一口径）。
func normalizePaging(page, size *int) {
	if *page < 1 {
		*page = 1
	}
	switch {
	case *size == 0:
		*size = DefaultPageSize
	case *size > MaxPageSize:
		*size = MaxPageSize
	}
}

// RuntimeUpdate 端口转发运行态回写参数（启停 / 恢复 / 清理 unit 时使用）。
//
// 只覆盖运行态列，不碰配置五要素——避免并发编辑的配置被运行态更新覆盖。
type RuntimeUpdate struct {
	Uuid        string // 规则 uuid
	Enabled     bool   // 启停状态
	PID         int    // 兜底模式进程 pid（0=未运行）
	LastError   string // 最近一次失败原因（空=正常）
	UnitName    string // systemd unit 名
	PersistMode string // 恢复方式 systemd / panel
}
