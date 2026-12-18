// update_record.go 应用更新记录表：记录手动更新、自动更新与 runner-go 部署触发的更新。
package store

// 更新触发来源。
const (
	UpdateTriggerManual       = `manual`        // 已安装应用页手动点击一键更新
	UpdateTriggerAuto         = `auto`          // 定时自动更新
	UpdateTriggerBatch        = `batch`         // 手动触发批量自动更新
	UpdateTriggerRunnerDeploy = `runner_deploy` // runner-go 自动化部署下发
)

// 更新记录状态。
const (
	UpdateStatusRunning  = `running`
	UpdateStatusSuccess  = `success`
	UpdateStatusFailed   = `failed`
	UpdateStatusCanceled = `canceled`
)

// UpdateRecord 应用更新记录（表 store_update_record）。
type UpdateRecord struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id"`
	Ident       string `gorm:"column:ident;size:120;index" json:"ident"`
	AppName     string `gorm:"column:app_name;size:120" json:"app_name"`
	AppType     string `gorm:"column:app_type;size:20" json:"app_type"`
	FromVersion string `gorm:"column:from_version;size:120" json:"from_version"`
	ToVersion   string `gorm:"column:to_version;size:120" json:"to_version"`
	Trigger     string `gorm:"column:trigger;size:30;index" json:"trigger"`
	Operator    string `gorm:"column:operator;size:100" json:"operator"`
	TaskID      string `gorm:"column:task_id;size:64;index" json:"task_id"`
	Status      string `gorm:"column:status;size:20;index" json:"status"`
	Message     string `gorm:"column:message;type:text" json:"message"`
	StartedAt   int64  `gorm:"column:started_at;index" json:"started_at"`
	FinishedAt  int64  `gorm:"column:finished_at" json:"finished_at"`
}

// TableName 指定更新记录表名。
func (UpdateRecord) TableName() string { return `store_update_record` }

// UpdateRecordQuery 更新记录分页查询参数。
type UpdateRecordQuery struct {
	Ident   string
	Trigger string
	Status  string
	Keyword string
	Page    int
	Size    int
}

// Normalize 归一化分页参数。
func (q *UpdateRecordQuery) Normalize() {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.Size <= 0 {
		q.Size = 20
	}
	if q.Size > 100 {
		q.Size = 100
	}
}
