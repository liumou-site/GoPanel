// systemd.go systemd 原生 unit 管理域的读操作响应体（出参）。
//
// 与 Responses.go 的清单式服务管理并列：这里按 systemd 实际加载的 unit 动态返回，
// 不依赖 catalog，供「systemd 服务」二级菜单展示与操作。
package servicemgr

// SystemdInventory systemd 服务总览。
type SystemdInventory struct {
	Systemd bool            `json:"systemd"` // 当前环境是否检测到 systemd
	Hint    string          `json:"hint"`    // 环境提示（无 systemd / 非 root）
	Warning string          `json:"warning"` // 读取失败或部分失败提示
	Units   []*SystemdUnit  `json:"units"`   // 全部 .service 单元
	Timers  []*SystemdTimer `json:"timers"`  // 全部 .timer 定时任务单元
}

// SystemdUnit 单个 systemd service unit 的列表态。
type SystemdUnit struct {
	Name          string `json:"name"`            // unit 名（含 .service 后缀）
	Description   string `json:"description"`     // systemd 描述
	LoadState     string `json:"load_state"`      // loaded / not-found / ...
	ActiveState   string `json:"active_state"`    // active / inactive / failed / activating
	SubState      string `json:"sub_state"`       // running / exited / dead / failed
	UnitFileState string `json:"unit_file_state"` // enabled / disabled / static / masked / ...
	Enabled       bool   `json:"enabled"`         // 是否开机自启
	Running       bool   `json:"running"`         // 是否正在运行
	Failed        bool   `json:"failed"`          // 是否处于 failed
	Actionable    bool   `json:"actionable"`      // 是否允许启停（模板单元 / not-found 不可操作）
}

// SystemdTimer 单个 systemd .timer 定时任务单元的列表态。
type SystemdTimer struct {
	Name          string `json:"name"`            // unit 名（含 .timer 后缀）
	Description   string `json:"description"`     // systemd 描述
	ActiveState   string `json:"active_state"`    // active / inactive / failed
	SubState      string `json:"sub_state"`       // waiting / running / dead
	UnitFileState string `json:"unit_file_state"` // enabled / disabled / static / masked
	Enabled       bool   `json:"enabled"`         // 是否开机自启
	Active        bool   `json:"active"`          // 定时器是否处于激活（挂起等待）状态
	Schedule      string `json:"schedule"`        // 调度表达式（OnCalendar / OnUnitActiveSec 等）
	NextElapse    string `json:"next_elapse"`     // 下次触发时间（人类可读）
	LastTrigger   string `json:"last_trigger"`    // 上次触发时间（人类可读）
	TriggersUnit  string `json:"triggers_unit"`   // 到点触发的 .service 单元
	Actionable    bool   `json:"actionable"`      // 是否允许启停（模板单元 / not-found 不可操作）
}

// SystemdDetail 单个 unit 的详情（systemctl show + status + journalctl）。
type SystemdDetail struct {
	Unit           *SystemdUnit `json:"unit"`             // 列表态
	FragmentPath   string       `json:"fragment_path"`    // unit 文件路径
	DropInPaths    string       `json:"drop_in_paths"`    // drop-in 覆盖目录
	MainPID        int          `json:"main_pid"`         // 主进程 PID（0 表示未运行）
	ServiceType    string       `json:"service_type"`     // simple / forking / oneshot ...
	ExecStart      string       `json:"exec_start"`       // systemd 展开后的启动命令
	ActiveSince    string       `json:"active_since"`     // 进入当前状态的时间
	Result         string       `json:"result"`           // success / exit-code / ...
	ExecMainStatus int          `json:"exec_main_status"` // 主进程退出码
	StatusText     string       `json:"status_text"`      // systemctl status 原始输出
	Logs           string       `json:"logs"`             // journalctl 最近日志
	Schedule       string       `json:"schedule"`         // timer 定时任务的调度表达式（service 为空）
	TriggersUnit   string       `json:"triggers_unit"`    // timer 到点触发的 .service 单元（service 为空）
}

// SystemdActionResult systemd 单元操作结果。
type SystemdActionResult struct {
	Unit   string       `json:"unit"`   // unit 名
	Action string       `json:"action"` // 执行的操作
	Output string       `json:"output"` // systemctl 输出
	Status *SystemdUnit `json:"status"` // 操作后的最新列表态
}
