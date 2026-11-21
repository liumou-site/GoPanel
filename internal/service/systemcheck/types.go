// Package systemcheck 宿主机体检：把「该配却没配、该开却没开、该留余量却没留」
// 这类运维常识问题整理成一份可逐条核对的结果。
//
// 覆盖八类体检项（对应运维接手一台机器时最先看的东西）：
//   - 挂载持久化：当前挂载点是否写进了 /etc/fstab（重启后会不会掉）；
//   - 防火墙：是否有防火墙在跑、是否真的处于开启状态；
//   - 磁盘容量：各挂载点使用率与剩余空间是否还有安全余地；
//   - inode：各文件系统 inode 使用率（磁盘有空间却写不进文件，多半卡在这里）；
//   - ESP：EFI 系统分区的容量、挂载权限与引导目录（开不了机的第一现场）；
//   - 日志：journald 持久化日志与关键日志文件的体积（日志打满系统分区是最常见的故障）；
//   - 容器：Docker 数据目录是否落在系统盘（镜像与容器层写满根分区同样是高频事故）；
//   - 系统：swap / 时间同步 / core dump / 临时目录 / RAID 等接手机器时的常见隐患。
//
// 设计约束：
//   - 纯只读。所有采集都是读文件 / 读命令输出，不改动宿主机任何状态；
//   - 单一入口 Collect()，返回结构与阈值判断分离（阈值集中在本包常量区）；
//   - 外部依赖可注入（见 probe.go），便于单测在任意宿主机上跑出确定结论。
package systemcheck

// 体检项级别：error 必须处理（有真实故障风险），warning 建议处理，
// info 属提示（不影响使用，但值得知道），ok 表示这一项没问题。
const (
	LevelError   = `error`
	LevelWarning = `warning`
	LevelInfo    = `info`
	LevelOK      = `ok`
)

// 体检项类别（前端按类别分组展示）
const (
	CategoryFstab    = `fstab`    // 挂载持久化（是否写入 /etc/fstab）
	CategoryFirewall = `firewall` // 防火墙（是否开启）
	CategoryDisk     = `disk`     // 磁盘容量（使用率 / 可用余量）
	CategoryInode    = `inode`    // inode 使用率
	CategoryBoot     = `boot`     // EFI 系统分区（容量 / 挂载选项 / 引导目录）
	CategoryLog      = `log`      // 日志（journald 持久化大小 / 关键日志文件体积）
	CategoryDocker   = `docker`   // 容器（数据目录位置与镜像层用量）
	CategorySystem   = `system`   // 系统（swap / 时间同步 / core dump / 临时目录 / RAID）
)

// 使用率阈值：超过即判 warning / error。
//
// 磁盘比 inode 更早给出 error 档：磁盘满会直接导致写日志失败、数据库报错，
// 而 inode 耗尽在多数机器上是长期积累才会碰到，先用 warning 提醒清理。
const (
	DiskWarnPercent   = 80.0
	DiskErrorPercent  = 90.0
	InodeWarnPercent  = 80.0
	InodeErrorPercent = 95.0
)

// 可用余量阈值（留给系统与临时文件的绝对空间，容量大的机器不该只看百分比）
const (
	DiskMinFreeBytes = 1 << 30 // 1 GiB：低于此值即便百分比不高也要提醒
)

// 特殊分区（/boot、/boot/efi 等）走单独的阈值，见 special.go。
// 它们天生很小，套用 DiskMinFreeBytes 会永远提醒；判定口径是
// 「放不放得下一份内核 / 固件」，因此用百分比更早的提醒线 + 更小的绝对余量。

// 可配置动作 kind：非空的 Config 表示该项「面板内就能直接配置解决」，
// 前端据此渲染「去配置」按钮（弹窗表单，保存即生效），不再跳功能页。
const (
	// ConfigActionJournal journald 日志体积上限（SystemMaxUse / SystemKeepFree），
	// 写 /etc/systemd/journald.conf.d drop-in 并重启 systemd-journald 生效。
	ConfigActionJournal = `journal`
	// ConfigActionDockerLog Docker 容器日志上限（daemon.json 的 log-opts
	// max-size / max-file），经面板 daemon 配置接口保存，重启 Docker 生效。
	ConfigActionDockerLog = `docker_log`
)

// Item 一条体检结果。
type Item struct {
	Category string `json:"category"`         // 类别：fstab / firewall / disk / inode / boot / log / docker / system
	Level    string `json:"level"`            // 级别：error / warning / info / ok
	Title    string `json:"title"`            // 一句话结论（如「/data 未写入 /etc/fstab」）
	Detail   string `json:"detail"`           // 补充说明（含数值、路径、建议）
	Target   string `json:"target"`           // 关联对象（挂载点 / 设备 / 防火墙实现），无则空
	Advice   string `json:"advice"`           // 处理建议（为空表示无需处理）
	ToolCall string `json:"tool_call"`        // 面板内可直达的处理动作（为空表示需手工处理）
	Config   string `json:"config,omitempty"` // 可配置动作 kind（非空表示面板内直接配置解决，优先于 ToolCall）
}

// Report 体检报告。
type Report struct {
	Hostname    string   `json:"hostname"`     // 主机名（多节点场景下用于区分）
	CollectedAt int64    `json:"collected_at"` // 采集时间（Unix 毫秒）
	Items       []*Item  `json:"items"`        // 全部体检项（按级别排序，error 在前）
	Error       int      `json:"error"`        // error 条数
	Warning     int      `json:"warning"`      // warning 条数
	Info        int      `json:"info"`         // info 条数
	Healthy     bool     `json:"healthy"`      // 无 error 且无 warning 即为通过
	Unsupported bool     `json:"unsupported"`  // 非 Linux 宿主：整体降级，采不到任何真实状态
	Notes       []string `json:"notes"`        // 采集受限说明（如缺少某命令）

	// Score 体检总体分值（0~100，扣分制，见 score.go）。
	// 与 Healthy 的关系：Healthy 是「有没有需要处理的」，分值是「健康到什么程度」——
	// 两者不同源也不互相推导，Healthy 恒等于 Error+Warning==0 这条老口径不变。
	Score *Score `json:"score"`
}
