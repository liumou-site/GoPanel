// API Key 业务权限守卫：认证之后、RBAC 之前的 Key 级授权。
//
// 会话 / 普通 JWT 不受此层影响；只有从 CtxAPIKeyID 识别到 API Key
// 的请求才要求 Key 自带业务资源/动作权限。Key 权限与用户 RBAC 是
// 交集关系：本层通过后仍要经过 Authz，任一失败都拒绝。
package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/response"
	"cnb.cool/liumou178/GoPanel/internal/service/apikey"
	rbacsvc "cnb.cool/liumou178/GoPanel/internal/service/rbac"
)

// APIKeyGuard 拒绝 API Key 访问未授权或非业务资源。
func APIKeyGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		keyID := c.GetString(CtxAPIKeyID)
		if strings.Compare(keyID, ``) == 0 {
			c.Next()
			return
		}
		path := c.FullPath()
		if strings.Compare(path, ``) == 0 {
			path = c.Request.URL.Path
		}
		resource := rbacsvc.ResourceForPath(path)
		action := rbacsvc.NormalizeAction(c.Request.Method)
		// /api/mcp 的协议入口是 POST，但所有工具均为只读语义；
		// 按 read 判定，避免要求 Key 勾选无意义的 mcp:write。
		if strings.EqualFold(resource, `mcp`) {
			action = `read`
		}
		if strings.Compare(resource, ``) == 0 || !apikey.Authorize(keyID, resource, action) {
			reason := fmt.Sprintf(`API Key 拒绝: key=%s resource=%s action=%s path=%s`, keyID, resource, action, path)
			_ = c.Error(fmt.Errorf(`%s`, reason))
			response.Error(c, http.StatusForbidden, `API Key 无权访问该资源（仅支持业务接口且不超过创建人权限）`)
			RecordBlock(c, ngingdata.OperationActionBlockOther, reason, http.StatusForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}
