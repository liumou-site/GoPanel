// RBAC 授权中间件：登录态之后、业务 handler 之前的第二道门。
package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacsvc "cnb.cool/liumou178/GoPanel/internal/service/rbac"
	"cnb.cool/liuyi178/library/response"
)

// ContextKey 授权相关上下文键。
const (
	// CtxUserRoles 当前请求命中的角色名（由 Authz 写入，供审计/调试使用）
	CtxUserRoles = "ctx_user_roles"
)

// Authz 按「资源域 + 读/写动作」执行 RBAC 判定。
//
// 必须挂在 AuthRequired 之后；未登录请求由 AuthRequired 先拦截。资源域从
// gin 路由模板归一化（见 rbac.ResourceForPath），不直接取原始 URL：原始路径
// 里的 ID / 文件名不能改变资源归属，否则同一接口会因参数不同而绕过策略。
//
// 授权服务未就绪、用户无角色、策略查询失败均按拒绝处理（fail-closed）。
func Authz(svc *rbacsvc.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		// CtxUserID 是登录链路写入的用户名（TokenManager.Issue、
		// SessionManager.SetUser、apikey.CreatedBy 均为用户名口径）。
		uid := c.GetString(CtxUserID)
		if strings.Compare(uid, ``) == 0 {
			response.ErrorResponse(c, http.StatusUnauthorized, "未登录或会话已过期")
			c.Abort()
			return
		}
		fullPath := c.FullPath()
		if strings.Compare(fullPath, ``) == 0 {
			fullPath = c.Request.URL.Path
		}
		resource := rbacsvc.ResourceForPath(fullPath)
		if strings.Compare(resource, ``) == 0 {
			// 无法归类的路由没有可授权资源，直接拒绝，避免新路由默认放行。
			_ = c.Error(fmt.Errorf(`RBAC 无法识别路由资源: %s`, fullPath))
			response.ErrorResponse(c, http.StatusForbidden, "无权访问该资源")
			RecordBlock(c, ngingdata.OperationActionBlockOther,
				`RBAC 资源域识别失败: `+fullPath, http.StatusForbidden)
			c.Abort()
			return
		}
		allowed, roles := svc.AuthorizeInfo(uid, resource, c.Request.Method)
		if !allowed {
			_ = c.Error(fmt.Errorf(`RBAC 拒绝: user=%s resource=%s method=%s`, uid, resource, c.Request.Method))
			response.ErrorResponse(c, http.StatusForbidden, "无权访问该资源")
			RecordBlock(c, ngingdata.OperationActionBlockOther,
				fmt.Sprintf(`RBAC 拒绝: user=%s resource=%s method=%s`, uid, resource, c.Request.Method),
				http.StatusForbidden)
			c.Abort()
			return
		}
		c.Set(CtxUserRoles, roles)
		c.Next()
	}
}
