// request.go GitHub 加速站点的创建 / 编辑入参。
package githubsite

// SiteInput 新增 / 编辑自定义加速站点。
type SiteInput struct {
	Name    string `json:"name"`
	Prefix  string `json:"prefix"`
	Enabled *bool  `json:"enabled"` // 指针区分「未传」与「显式停用」
}
