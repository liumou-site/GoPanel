package apikey

// CreateInput 新建 API Key 参数。
type CreateInput struct {
	Name        string
	Remark      string
	Whitelist   []string
	CreatedBy   string
	Permissions []Permission
	ExpiresAt   int64
}
