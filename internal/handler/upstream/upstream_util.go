// upstream_util.go：上游域参数解析工具函数。
// 从 upstream.go 拆出以满足 checkline 单文件行数上限。
// ID 解析统一走 internal/handler/params（严格 ParseUint，非法即 400）。
package upstream

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
)

func strPtr(s string) *string { return &s }

// atoi 解析分页查询参数（非法输入回退 0，由 QueryRequest.Normalize 兜默认值）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}
