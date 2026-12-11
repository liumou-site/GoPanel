// Package virus 病毒扫描域：ClamAV 引擎接入、文件扫描、隔离区与扫描记录。
//
// 与 WAF 的分工：WAF 管 HTTP 请求（规则匹配、拦截），本域只管**磁盘文件**
// （上传落盘前后、站点目录、手动指定路径）。两者互不替代：ClamAV 检出的是
// 已知病毒 / 木马 / 挖矿样本，对免杀 WebShell 的检出率有限，面板在页面上
// 明确提示这一点，避免使用者把「扫描通过」误当成「站点安全」。
package virus

// 扫描记录状态
const (
	// ScanPending 已创建、尚未开始（任务排队）
	ScanPending = `pending`
	// ScanRunning 正在扫描
	ScanRunning = `running`
	// ScanDone 扫描完成（可能带命中，命中不算失败）
	ScanDone = `done`
	// ScanFailed 扫描失败（引擎不可用 / 路径不可读等）
	ScanFailed = `failed`
	// ScanCanceled 用户取消
	ScanCanceled = `canceled`
)

// 命中处置动作
const (
	// ActionQuarantine 已移入隔离区
	ActionQuarantine = `quarantine`
	// ActionReport 仅记录（隔离关闭或隔离失败时）
	ActionReport = `report`
)

// 隔离区记录状态
const (
	// QuarantineStored 文件在隔离区
	QuarantineStored = `quarantined`
	// QuarantineRestored 已还原到原路径
	QuarantineRestored = `restored`
	// QuarantineDeleted 已从隔离区删除
	QuarantineDeleted = `deleted`
)

// 超限文件策略（仅作用于上传即时扫描；目录扫描一律跳过并计入 skipped）
const (
	// OversizeReject 拒绝上传（fail-closed）
	OversizeReject = `reject`
	// OversizeSkip 放行但不扫描（页面上明确提示上限）
	OversizeSkip = `skip`
)

// 开关字面量（与 WAF / 商店等域保持同一约定）
const (
	FlagOn  = `on`
	FlagOff = `off`
)

// Setting 病毒扫描设置（单行记录，主键恒为 1）。
type Setting struct {
	Id              uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                       // 主键（恒为 1）
	Enabled         string `gorm:"column:enabled;size:3" json:"enabled" xml:"enabled"`                            // 模块开关 on/off
	UploadScan      string `gorm:"column:upload_scan;size:3" json:"upload_scan" xml:"upload_scan"`                // 上传即扫 on/off
	Quarantine      string `gorm:"column:quarantine;size:3" json:"quarantine" xml:"quarantine"`                   // 命中自动隔离 on/off
	OversizePolicy  string `gorm:"column:oversize_policy;size:16" json:"oversize_policy" xml:"oversize_policy"`   // reject / skip
	MaxFileMB       int    `gorm:"column:max_file_mb" json:"max_file_mb" xml:"max_file_mb"`                       // 单文件扫描上限（MB）
	Concurrency     int    `gorm:"column:concurrency" json:"concurrency" xml:"concurrency"`                       // 并发扫描文件数
	EngineAddress   string `gorm:"column:engine_address;size:255" json:"engine_address" xml:"engine_address"`     // 手动指定引擎地址（空=自动探测）
	ScanPath        string `gorm:"column:scan_path;size:500" json:"scan_path" xml:"scan_path"`                    // 定时扫描目录
	ScanTime        string `gorm:"column:scan_time;size:5" json:"scan_time" xml:"scan_time"`                      // 每日扫描时间 HH:MM
	ScheduleEnabled string `gorm:"column:schedule_enabled;size:3" json:"schedule_enabled" xml:"schedule_enabled"` // 定时扫描开关 on/off
	LastAutoDate    string `gorm:"column:last_auto_date;size:10" json:"last_auto_date" xml:"last_auto_date"`      // 最近一次自动扫描日期（YYYY-MM-DD）
	Created         uint   `gorm:"column:created" json:"created" xml:"created"`                                   // 创建时间（Unix 秒）
	Updated         uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                   // 更新时间（Unix 秒）
}

// TableName 表名
func (Setting) TableName() string { return `virus_setting` }

// Scan 一次扫描记录（手动 / 定时 / 上传即时扫描）。
type Scan struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                   // 主键
	TaskId      string `gorm:"column:task_id;size:40;index" json:"task_id" xml:"task_id"` // 关联任务中心任务 ID（上传扫描为空）
	Target      string `gorm:"column:target;size:500" json:"target" xml:"target"`         // 扫描目标（绝对路径）
	Source      string `gorm:"column:source;size:20" json:"source" xml:"source"`          // manual / schedule / upload / startup
	Status      string `gorm:"column:status;size:16;index" json:"status" xml:"status"`    // pending / running / done / failed / canceled
	Files       int64  `gorm:"column:files" json:"files" xml:"files"`                     // 已扫描文件数
	Infected    int64  `gorm:"column:infected" json:"infected" xml:"infected"`            // 命中文件数
	Skipped     int64  `gorm:"column:skipped" json:"skipped" xml:"skipped"`               // 跳过文件数（超限 / 非普通文件）
	Quarantined int64  `gorm:"column:quarantined" json:"quarantined" xml:"quarantined"`   // 已隔离文件数
	Bytes       int64  `gorm:"column:bytes" json:"bytes" xml:"bytes"`                     // 扫描字节数
	Message     string `gorm:"column:message;type:text" json:"message" xml:"message"`     // 结束说明（失败原因 / 命中摘要）
	Started     uint   `gorm:"column:started" json:"started" xml:"started"`               // 开始时间（Unix 秒，0=未开始）
	Finished    uint   `gorm:"column:finished" json:"finished" xml:"finished"`            // 结束时间（Unix 秒，0=未结束）
	Created     uint   `gorm:"column:created" json:"created" xml:"created"`               // 创建时间
}

// TableName 表名
func (Scan) TableName() string { return `virus_scan` }

// Finding 一次命中记录（一个文件一条）。
type Finding struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                       // 主键
	ScanId       uint   `gorm:"column:scan_id;index" json:"scan_id" xml:"scan_id"`             // 关联扫描记录（上传扫描为 0）
	Path         string `gorm:"column:path;size:1000" json:"path" xml:"path"`                  // 命中文件绝对路径
	Signature    string `gorm:"column:signature;size:255" json:"signature" xml:"signature"`    // 病毒签名（ClamAV 检出串）
	Size         int64  `gorm:"column:size" json:"size" xml:"size"`                            // 文件字节数
	Action       string `gorm:"column:action;size:16" json:"action" xml:"action"`              // quarantine / report
	QuarantineId uint   `gorm:"column:quarantine_id" json:"quarantine_id" xml:"quarantine_id"` // 关联隔离区记录（0=未隔离）
	Source       string `gorm:"column:source;size:20" json:"source" xml:"source"`              // manual / schedule / upload / startup
	Created      uint   `gorm:"column:created" json:"created" xml:"created"`                   // 命中时间
}

// TableName 表名
func (Finding) TableName() string { return `virus_finding` }

// Quarantine 隔离区文件（原路径 + 隔离区存储路径）。
type Quarantine struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                 // 主键
	OriginalPath string `gorm:"column:original_path;size:1000" json:"original_path" xml:"original_path"` // 原始绝对路径
	StoredPath   string `gorm:"column:stored_path;size:1000" json:"stored_path" xml:"stored_path"`       // 隔离区相对路径（相对 data 目录）
	Signature    string `gorm:"column:signature;size:255" json:"signature" xml:"signature"`              // 检出签名
	Size         int64  `gorm:"column:size" json:"size" xml:"size"`                                      // 文件字节数
	Status       string `gorm:"column:status;size:16;index" json:"status" xml:"status"`                  // quarantined / restored / deleted
	Source       string `gorm:"column:source;size:20" json:"source" xml:"source"`                        // manual / schedule / upload / startup
	Created      uint   `gorm:"column:created" json:"created" xml:"created"`                             // 隔离时间
	RestoredAt   uint   `gorm:"column:restored_at" json:"restored_at" xml:"restored_at"`                 // 还原 / 删除时间
}

// TableName 表名
func (Quarantine) TableName() string { return `virus_quarantine` }

// 扫描来源
const (
	SourceManual   = `manual`
	SourceSchedule = `schedule`
	SourceUpload   = `upload`
	SourceStartup  = `startup`
)
