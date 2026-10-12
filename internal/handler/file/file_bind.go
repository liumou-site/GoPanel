// file_bind.go 请求参数绑定辅助（查询参数 → model 传参结构体）。
package file

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	filedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/file"
)

// boolQuery 解析布尔型查询参数（1/true/yes/on 均为真）。
func boolQuery(c *gin.Context, key string) bool {
	switch strings.ToLower(strings.TrimSpace(c.Query(key))) {
	case `1`, `true`, `yes`, `on`:
		return true
	default:
		return false
	}
}

// queryParams 组装目录浏览参数。
func queryParams(c *gin.Context) filedata.ListParams {
	return filedata.ListParams{
		Path:       c.Query(`path`),
		Keyword:    c.Query(`keyword`),
		SortBy:     c.Query(`sort_by`),
		Desc:       boolQuery(c, `desc`),
		ShowHidden: boolQuery(c, `show_hidden`),
	}
}

// readParams 组装文件读取参数（max_bytes 非法时回退服务默认值）。
func readParams(c *gin.Context, path string) filedata.ReadParams {
	limit, err := strconv.ParseInt(strings.TrimSpace(c.Query(`max_bytes`)), 10, 64)
	if err != nil || limit <= 0 {
		limit = 0
	}
	return filedata.ReadParams{Path: path, MaxBytes: limit}
}

// bind 绑定 JSON 请求体（失败返回 false，已写入响应）。
func bind(c *gin.Context, target any) bool {
	return c.ShouldBindJSON(target) == nil
}

// textValue 取表单 / 查询参数（multipart 上传与 URL 参数通用）。
func textValue(c *gin.Context, key string) string {
	return strings.TrimSpace(c.PostForm(key))
}
