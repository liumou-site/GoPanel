// automation_responses.go 自动化部署域接口强类型响应模型。
package settings

// RunnerLinkResponse runner-go 接入设置与运行状态响应。
type RunnerLinkResponse struct {
	Settings RunnerLinkSettings `json:"settings"`
	Status   RunnerLinkStatus   `json:"status"`
}

// StoreAutoUpdateResponse 应用自动更新设置与最近一次运行记录响应。
type StoreAutoUpdateResponse struct {
	Settings StoreAutoUpdateSettings `json:"settings"`
	Record   StoreAutoUpdateRecord   `json:"record"`
	Running  bool                    `json:"running"`
}

// StoreAutoUpdateRunResponse 手动触发自动更新检查响应。
type StoreAutoUpdateRunResponse struct {
	TaskID string `json:"task_id"`
}
