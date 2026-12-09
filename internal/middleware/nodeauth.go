// 节点令牌鉴权中间件（子节点侧）。
//
// 用途：主节点把资源请求反代到子节点时，子节点无法校验主节点的会话，
// 改由「与该节点 UUID 强绑定的专属 API Key」鉴权——主节点在
// X-Node-API-Key 头里带上明文，子节点解密本地保存的 Key 并校验内嵌
// 节点 UUID 与本机一致后，再做常数时间比对。
//
// 安全边界（与本机的安全入口中间件并列，互不替代）：
//   - 该链路只挂在 agent 协议与资源域白名单路由上（见 server/routes_agent.go），
//     不覆盖用户 / 升级 / 设置 / 备份等面板自身域；
//   - Key 缺失、本机未通过接入审批或 Key 与本机节点 ID 不匹配一律 401，
//     不做任何降级放行。
package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	"cnb.cool/liumou178/GoPanel/internal/response"
)

// NodeTokenAuth 校验 X-Node-API-Key 是否与本机保存的专属 API Key 一致。
//
// verify 由调用方注入（service/nodeagent 的 VerifyReason），避免 middleware
// 直接依赖具体服务实现；verify 为 nil（本机未装配 agent 服务）时一律拒绝。
//
// 失败原因经 c.Error 挂进统一错误链路：这条链上既没有登录会话也没有用户名，
// 出问题时（节点被删除导致 Key 失效、还没通过接入审批、扫描器在扫端口）
// 请求日志是唯一现场。只记原因，**从不记录 Key 内容**。
func NodeTokenAuth(verify func(token string) nodeagentdata.VerifyReason) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader(nodeagentdata.HeaderAPIKey))
		var reason nodeagentdata.VerifyReason
		switch {
		case verify == nil:
			reason = nodeagentdata.VerifyNotJoined
		case strings.Compare(token, ``) == 0:
			reason = nodeagentdata.VerifyNoToken
		default:
			reason = verify(token)
		}
		if reason != nodeagentdata.VerifyOK {
			_ = c.Error(errors.New(`节点 API Key 鉴权失败：` + reason.String()))
			response.Error(c, http.StatusUnauthorized, "节点 API Key 无效，或本机尚未通过主节点接入审批")
			c.Abort()
			return
		}
		c.Next()
	}
}
