// request.go 备份中心的请求 DTO（账号 / 计划 / 备份 / 恢复 / 查询）。
package backup

// AccountCreate 新建备份账号请求
type AccountCreate struct {
	Name      string `json:"name"`       // 名称
	Type      string `json:"type"`       // 类型：LOCAL / S3
	Endpoint  string `json:"endpoint"`   // S3 Endpoint
	Region    string `json:"region"`     // S3 Region
	Bucket    string `json:"bucket"`     // S3 Bucket
	RootPath  string `json:"root_path"`  // 根路径前缀
	AccessKey string `json:"access_key"` // 访问密钥 ID（S3 必填）
	SecretKey string `json:"secret_key"` // 访问密钥 Secret（S3 必填）
	PathStyle bool   `json:"path_style"` // 是否 path-style 寻址
	Remark    string `json:"remark"`     // 备注
}

// AccountUpdate 修改备份账号请求（凭据留空表示保持不变）
type AccountUpdate struct {
	Id        uint    `json:"id"`
	Name      *string `json:"name"`
	Endpoint  *string `json:"endpoint"`
	Region    *string `json:"region"`
	Bucket    *string `json:"bucket"`
	RootPath  *string `json:"root_path"`
	AccessKey *string `json:"access_key"` // 传空 = 不修改
	SecretKey *string `json:"secret_key"` // 传空 = 不修改
	PathStyle *bool   `json:"path_style"`
	Enabled   *bool   `json:"enabled"`
	Remark    *string `json:"remark"`
}

// AccountQuery 账号列表查询
type AccountQuery struct {
	Type    string `json:"type"`    // 按类型筛选（可空）
	Enabled *bool  `json:"enabled"` // 按启用状态筛选（nil = 全部）
}

// RecordQuery 备份记录分页查询
type RecordQuery struct {
	Page       int    `json:"page"`        // 页码（从 1 起）
	Size       int    `json:"size"`        // 每页条数
	TargetType string `json:"target_type"` // 目标类型（可空）
	Status     string `json:"status"`      // 状态（可空）
	Trigger    string `json:"trigger"`     // 触发方式（可空）
	AccountId  uint   `json:"account_id"`  // 存储账号（0 = 全部）
	PlanId     uint   `json:"plan_id"`     // 触发计划（0 = 全部）
	Keyword    string `json:"keyword"`     // 关键字（匹配目标名 / 文件名）
}

// Normalize 规范化分页参数（缺省 1/20，上限 100）
func (q *RecordQuery) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size < 1 {
		q.Size = 20
	}
	if q.Size > 100 {
		q.Size = 100
	}
}

// BackupCreate 手工发起备份请求
type BackupCreate struct {
	TargetType string   `json:"target_type"` // 目标类型：app / database / directory
	TargetId   uint     `json:"target_id"`   // 目标 ID（目录类为 0）
	TargetPath string   `json:"target_path"` // 目录类的目标路径（白名单根内）
	DbName     string   `json:"db_name"`     // 数据库类的库名（空 = 整实例 `*`）
	Excludes   []string `json:"excludes"`    // 目录类的排除规则
	AccountIds []uint   `json:"account_ids"` // 上传账号（空 = 仅本地账号）
	Remark     string   `json:"remark"`      // 备注
}

// RestoreRequest 恢复请求
type RestoreRequest struct {
	RecordId  uint   `json:"record_id"`  // 备份记录 ID
	TargetDir string `json:"target_dir"` // 目录恢复的还原目标（白名单根内；空 = 原路径）
}

// PlanCreate 新建备份计划请求
type PlanCreate struct {
	Name       string `json:"name"`        // 名称
	TargetType string `json:"target_type"` // 目标类型
	TargetIds  string `json:"target_ids"`  // 目标 ID 集合（逗号分隔；空或 all = 全部）
	Spec       string `json:"spec"`        // cron 表达式（5 段）
	AccountIds string `json:"account_ids"` // 上传账号 ID 集合
	Retention  int    `json:"retention"`   // 保留份数
	Retry      int    `json:"retry"`       // 失败重试次数
	Enabled    bool   `json:"enabled"`     // 启用
	Remark     string `json:"remark"`      // 备注
}

// PlanUpdate 修改备份计划请求（指针字段，仅更新传入项）
type PlanUpdate struct {
	Id         uint    `json:"id"`
	Name       *string `json:"name"`
	TargetIds  *string `json:"target_ids"`
	Spec       *string `json:"spec"`
	AccountIds *string `json:"account_ids"`
	Retention  *int    `json:"retention"`
	Retry      *int    `json:"retry"`
	Enabled    *bool   `json:"enabled"`
	Remark     *string `json:"remark"`
}
