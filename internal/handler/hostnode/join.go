// join.go 接入申请受理（主节点侧，挂在 agent 前缀上）。
//
// 这条链的调用方是「还没被批准接入的子节点」，不可能持有面板会话：
//
//	POST /api/agent/apply        提交申请（此时没有任何凭据）
//	GET  /api/agent/apply/:id    凭申请时生成的 secret 轮询审批结果并领取 API Key
//
// 与 hostnode.go 里一众「会话内的节点管理」端点分开，鉴权语义完全不同。
package hostnode

import (
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	hostnodesvc "cnb.cool/liumou178/GoPanel/internal/service/hostnode"
	"cnb.cool/liuyi178/library/response"
)

// RegisterJoin 注册接入申请端点（挂在 agent 前缀上，不经会话与安全入口）。
//
// 这是整条链路上唯一无凭据即可写入的入口：按来源 IP 限流，POST 申请
// 每分钟 10 次、GET 轮询每分钟 120 次（子节点轮询间隔数秒，正常使用足够），
// 避免被批量刷申请落库与通知轰炸（SEC-03）。
func (h *Handler) RegisterJoin(g *gin.RouterGroup) {
	g.POST(`/apply`, middleware.RateLimit(10, time.Minute), h.ApplyNode)
	g.GET(`/apply/:id`, middleware.RateLimit(120, time.Minute), h.ApplyState)
}

// ApplyNode 受理节点接入申请（POST /api/agent/apply）。
//
// @Summary 提交节点接入申请
// @Description 子节点只填主节点地址即可发起申请；主节点管理员同意后下发专属 API Key
// @Tags agent
// @Accept json
// @Produce json
// @Param body body hostnodedata.ApplyInput true "申请信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /agent/apply [post]
func (h *Handler) ApplyNode(c *gin.Context) {
	in := &hostnodedata.ApplyInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	result, err := h.svc.Apply(in)
	switch {
	case err == nil:
		response.Success(c, "操作成功", result)
	case errors.Is(err, hostnodesvc.ErrChildNode):
		// 本机已是别人的子节点：明确告知申请方「这里不能再挂节点」
		response.ErrorResponse(c, 403, err.Error())
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, "申请标识与申请凭据不能为空")
	default:
		_ = c.Error(err)
		httperr.Failure(c, "受理接入申请失败", err)
	}
}

// ApplyState 查询申请状态并领取 API Key（GET /api/agent/apply/:id）。
//
// 申请凭据走 X-Apply-Secret 头：申请还没被批准时节点没有任何身份，
// 只能用这枚申请时本机生成的 secret 证明「这张申请是我提的」。
//
// @Summary 查询接入申请状态
// @Description 凭申请凭据轮询；审批通过后的首次（及 5 分钟内的重复）轮询返回专属 API Key 明文
// @Tags agent
// @Produce json
// @Param id path string true "申请ID"
// @Param X-Apply-Secret header string true "申请凭据"
// @Success 200 {object} response.Response "操作成功"
// @Router /agent/apply/{id} [get]
func (h *Handler) ApplyState(c *gin.Context) {
	applySecret := strings.TrimSpace(c.GetHeader(nodeagentdata.HeaderApplySecret))
	view, err := h.svc.ApplyState(c.Param(`id`), applySecret)
	switch {
	case err == nil:
		response.Success(c, "操作成功", view)
	case errors.Is(err, berrors.ErrUnauthorized):
		response.ErrorResponse(c, 401, `申请凭据无效`)
	case errors.Is(err, berrors.ErrNotFound):
		response.NotFound(c, `接入申请不存在`)
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, "参数错误")
	default:
		_ = c.Error(err)
		httperr.Failure(c, "查询接入申请失败", err)
	}
}
