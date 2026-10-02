// Request.go 应用商店域的写操作请求体（入参）。
//
// 仓库源写操作走 RepoInput（不直接暴露落库实体，避免实体的内部字段被外部改写）。
package store

// RepoInput 仓库源新增/编辑入参。
// 唯一 KEY 不在入参范围：KEY 由仓库索引 index.toml 声明（面板只读采用），
// 未声明时按仓库地址自动生成，前端不可修改。
type RepoInput struct {
	Name        string `json:"name"`        // 名称（留空取 URL）
	URL         string `json:"url"`         // 仓库地址：远端索引地址或本地目录
	Branch      string `json:"branch"`      // 远端仓库分支（缺省 main）
	Description string `json:"description"` // 描述
	Enabled     string `json:"enabled"`     // 1=启用 0=停用（缺省 1）
	Priority    int    `json:"priority"`    // 排序，越小越靠前
}
