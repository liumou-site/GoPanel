package firewall

import (
	"sort"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// Detector 防火墙实现探测：按优先级识别主机上实际启用的实现。
//
// 探测顺序参考 1Panel：firewalld → ufw → nftables → iptables，
// 优先选择「处于开启状态」的实现；若均未开启则选择「已安装」的实现，
// 便于面板引导用户开启。
type Detector struct {
	Runner *Runner // 命令执行器（探测各实现是否存在）
}

// NewDetector 创建探测器
func NewDetector(runner *Runner) *Detector {
	if runner == nil {
		runner = NewRunner()
	}
	return &Detector{Runner: runner}
}

// Detect 返回当前防火墙状态
func (d *Detector) Detect() *firewalldata.Status {
	status := &firewalldata.Status{Backend: string(BackendNone), Detected: strings.Join(d.installed(), `,`)}
	// 按优先级依次探测，返回第一个「已启用」的实现
	for _, b := range d.probers() {
		if st := b.detect(); st != nil && st.Enabled {
			status.Backend = string(b.kind)
			status.Available = true
			status.Enabled = true
			status.Running = st.Running
			status.Version = st.Version
			status.Supported = st.Supported
			status.Message = st.Message
			return status
		}
	}
	// 无启用实现时，回退到「已安装但未启用」的实现。
	// 这里 iptables 优先：它是内核实底，firewalld / ufw / nftables 最终都落到它上面。
	// 若不这样排，关闭防火墙（iptables 清空后不再算已启用）会让页面突然改报
	// nftables / ufw，用户点「开启」启用的就是另一套防火墙了。
	for _, b := range d.fallbackProbers() {
		if st := b.detect(); st != nil {
			status.Backend = string(b.kind)
			status.Available = true
			status.Version = st.Version
			status.Supported = st.Supported
			status.Message = st.Message
			return status
		}
	}
	status.Message = `未检测到 firewalld / ufw / nftables / iptables`
	return status
}

// DetectForced 跳过优先级探测，直接探测指定实现
func (d *Detector) DetectForced(kind string) *firewalldata.Status {
	impl, err := NewBackend(d.Runner, kind)
	if err != nil {
		return &firewalldata.Status{Backend: string(BackendNone), Message: `不支持的防火墙实现: ` + kind}
	}
	status := impl.probe()
	if status == nil {
		return &firewalldata.Status{Backend: string(BackendNone), Message: `未检测到实现: ` + kind}
	}
	status.Backend = kind
	status.Available = true
	return status
}

// installed 返回已安装的防火墙实现名称（供 UI 展示环境概况）
func (d *Detector) installed() []string {
	names := make([]string, 0, 4)
	for _, name := range []string{`firewall-cmd`, `ufw`, `nft`, `iptables`} {
		if d.Runner.Exists(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

type prober struct {
	kind   Backend                     // 防火墙实现类型
	detect func() *firewalldata.Status // 该实现的状态探测函数
}

// probers 按优先级返回各实现的探测器
func (d *Detector) probers() []prober {
	return []prober{
		d.proberFor(BackendFirewalld),
		d.proberFor(BackendUfw),
		d.proberFor(BackendNftables),
		d.proberFor(BackendIptables),
	}
}

// fallbackProbers 回退顺序（没有任何实现在拦截时用）：iptables 优先，其余保持原优先级
func (d *Detector) fallbackProbers() []prober {
	return []prober{
		d.proberFor(BackendIptables),
		d.proberFor(BackendFirewalld),
		d.proberFor(BackendUfw),
		d.proberFor(BackendNftables),
	}
}

// proberFor 构造指定实现的探测器
func (d *Detector) proberFor(kind Backend) prober {
	switch kind {
	case BackendFirewalld:
		return prober{kind, func() *firewalldata.Status { return newFirewalld(d.Runner).probe() }}
	case BackendUfw:
		return prober{kind, func() *firewalldata.Status { return newUfw(d.Runner).probe() }}
	case BackendNftables:
		return prober{kind, func() *firewalldata.Status { return newNftables(d.Runner).probe() }}
	default:
		return prober{BackendIptables, func() *firewalldata.Status { return newIptables(d.Runner).probe() }}
	}
}

// supported 支持规则管理的实现集合
var supported = map[string]Backend{
	string(BackendFirewalld): BackendFirewalld,
	string(BackendUfw):       BackendUfw,
	string(BackendNftables):  BackendNftables,
	string(BackendIptables):  BackendIptables,
}

// IsSupported 判断给定实现是否支持规则管理
func IsSupported(kind string) bool {
	_, ok := supported[kind]
	return ok
}

// NewBackend 按类型创建规则管理器
func NewBackend(runner *Runner, kind string) (Manager, error) {
	if runner == nil {
		runner = NewRunner()
	}
	switch Backend(kind) {
	case BackendFirewalld:
		return newFirewalld(runner), nil
	case BackendUfw:
		return newUfw(runner), nil
	case BackendNftables:
		return newNftables(runner), nil
	case BackendIptables:
		return newIptables(runner), nil
	default:
		return nil, ErrNotAvailable
	}
}

// Manager 规则管理器接口（统一各防火墙实现的差异）
type Manager interface {
	// Kind 实现类型
	Kind() Backend
	// Probe 探测状态
	probe() *firewalldata.Status
	// List 查询规则列表
	List(q *RuleQuery) ([]*firewalldata.Rule, error)
	// Add 新增规则
	Add(opt *CreateRuleOption) error
	// Remove 删除规则
	Remove(rule *firewalldata.Rule) error
	// Enable 开启防火墙
	Enable() error
	// Disable 关闭防火墙
	Disable() error
	// Restart 重启（部分实现无此操作时返回 nil）
	Restart() error
}
