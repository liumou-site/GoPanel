// responses.go 病毒扫描域的响应结构（状态卡片 / 引擎信息 / 记录条目）。
package virus

// EngineStatus 引擎探测与运行状态（状态卡片数据）。
type EngineStatus struct {
	// Installed 是否探测到 ClamAV（商店应用 / 宿主机 / 手动地址任一命中）
	Installed bool `json:"installed"`
	// Online clamd 是否应答 PING
	Online bool `json:"online"`
	// Mode 运行形态：container / host / remote
	Mode string `json:"mode"`
	// Address 实际使用的 clamd 地址（tcp://… 或 unix://…）
	Address string `json:"address"`
	// Container 容器名（container 形态；其余为空）
	Container string `json:"container"`
	// Version clamd 版本（VERSION 应答，未在线为空）
	Version string `json:"version"`
	// SignatureVersion 病毒库版本号（VERSION 应答中的序号）
	SignatureVersion string `json:"signature_version"`
	// SignatureDate 病毒库日期（VERSION 应答中的日期串）
	SignatureDate string `json:"signature_date"`
	// SignatureAgeDays 病毒库距今天数（无法解析为 -1）
	SignatureAgeDays int `json:"signature_age_days"`
	// SignatureStale 病毒库超过 7 天未更新
	SignatureStale bool `json:"signature_stale"`
	// DefsDir 病毒库目录（宿主机绝对路径）
	DefsDir string `json:"defs_dir"`
	// DefsSize 病毒库目录占用字节数
	DefsSize int64 `json:"defs_size"`
	// Error 探测失败原因（用户可读）
	Error string `json:"error"`
}

// StatusResult 页面首屏聚合：引擎状态 + 设置 + 计数。
type StatusResult struct {
	Engine            EngineStatus `json:"engine"`
	Settings          Setting      `json:"settings"`
	ScanCount         int64        `json:"scan_count"`
	TodayScanCount    int64        `json:"today_scan_count"`
	QuarantineCount   int64        `json:"quarantine_count"`
	InfectedTotal     int64        `json:"infected_total"`
	LastScanAt        uint         `json:"last_scan_at"`
	LastScanStatus    string       `json:"last_scan_status"`
	LastScanTarget    string       `json:"last_scan_target"`
	LastScanInfected  int64        `json:"last_scan_infected"`
	UploadScanEnabled bool         `json:"upload_scan_enabled"`
}

// ScanItem 扫描记录列表项。
type ScanItem struct {
	Id          uint   `json:"id"`
	TaskId      string `json:"task_id"`
	Target      string `json:"target"`
	Source      string `json:"source"`
	Status      string `json:"status"`
	Files       int64  `json:"files"`
	Infected    int64  `json:"infected"`
	Skipped     int64  `json:"skipped"`
	Quarantined int64  `json:"quarantined"`
	Bytes       int64  `json:"bytes"`
	Message     string `json:"message"`
	Started     uint   `json:"started"`
	Finished    uint   `json:"finished"`
	Created     uint   `json:"created"`
}

// FindingItem 命中记录列表项。
type FindingItem struct {
	Id           uint   `json:"id"`
	ScanId       uint   `json:"scan_id"`
	Path         string `json:"path"`
	Signature    string `json:"signature"`
	Size         int64  `json:"size"`
	Action       string `json:"action"`
	QuarantineId uint   `json:"quarantine_id"`
	Source       string `json:"source"`
	Created      uint   `json:"created"`
}

// QuarantineItem 隔离区列表项。
type QuarantineItem struct {
	Id           uint   `json:"id"`
	OriginalPath string `json:"original_path"`
	StoredPath   string `json:"stored_path"`
	Signature    string `json:"signature"`
	Size         int64  `json:"size"`
	Status       string `json:"status"`
	Source       string `json:"source"`
	Created      uint   `json:"created"`
	RestoredAt   uint   `json:"restored_at"`
}

// ScanDetail 扫描详情：记录 + 命中清单。
type ScanDetail struct {
	Scan     ScanItem      `json:"scan"`
	Findings []FindingItem `json:"findings"`
}

// StartResult 异步动作返回（扫描 / 更新病毒库）。
type StartResult struct {
	TaskId string `json:"task_id"`
	ScanId uint   `json:"scan_id"`
}

// QuarantineRestoreResponse 隔离区恢复响应。
type QuarantineRestoreResponse struct {
	Restored bool `json:"restored"` // 是否恢复成功
}

// QuarantineDeleteResponse 隔离区删除响应。
type QuarantineDeleteResponse struct {
	Deleted bool `json:"deleted"` // 是否删除成功
}

// QuarantineSaveResponse 隔离区加入白名单响应。
type QuarantineSaveResponse struct {
	Saved bool `json:"saved"` // 是否保存成功
}
