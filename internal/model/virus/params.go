// params.go 病毒扫描域的请求参数与查询条件。
package virus

// ScanRequest 发起一次扫描（手动 / 定时共用）。
type ScanRequest struct {
	// Path 扫描目标绝对路径（文件或目录）
	Path string `json:"path"`
	// Quarantine 是否把命中文件移入隔离区（空=跟随全局设置）
	Quarantine string `json:"quarantine"`
	// Source 来源标记（manual / schedule；接口调用方不传）
	Source string `json:"-"`
}

// SettingsSave 保存扫描设置（未提供的字段保持原值）。
type SettingsSave struct {
	Enabled         *string `json:"enabled"`
	UploadScan      *string `json:"upload_scan"`
	Quarantine      *string `json:"quarantine"`
	OversizePolicy  *string `json:"oversize_policy"`
	MaxFileMB       *int    `json:"max_file_mb"`
	Concurrency     *int    `json:"concurrency"`
	EngineAddress   *string `json:"engine_address"`
	ScanPath        *string `json:"scan_path"`
	ScanTime        *string `json:"scan_time"`
	ScheduleEnabled *string `json:"schedule_enabled"`
}

// ScanQuery 扫描记录分页查询。
type ScanQuery struct {
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"page_size" form:"page_size"`
	Status   string `json:"status" form:"status"`
	Source   string `json:"source" form:"source"`
	Keyword  string `json:"keyword" form:"keyword"`
}

// FindingQuery 命中记录分页查询。
type FindingQuery struct {
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"page_size" form:"page_size"`
	ScanId   uint   `json:"scan_id" form:"scan_id"`
	Keyword  string `json:"keyword" form:"keyword"`
}

// QuarantineQuery 隔离区分页查询。
type QuarantineQuery struct {
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"page_size" form:"page_size"`
	Status   string `json:"status" form:"status"`
	Keyword  string `json:"keyword" form:"keyword"`
}
