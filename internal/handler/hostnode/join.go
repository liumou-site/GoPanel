// join.go 注册命令签发（主节点侧）与节点自助注册受理（节点侧调用）的处理器。
//
// 两组入口分居两条链，鉴权方式不同：
//
//	IssueCommand /api/hostnode/command  会话登录（主节点管理员）
//	RegisterNode /api/agent/register     X-Node-Token（执行注册命令的节点）
//
// 从 hostnode.go 拆出的原因：RegisterNode 挂在 agent 前缀上（不经会话与
// EntranceGuard），与 hostnode.go 里一众「会话内节点管理」端点语义不同。
package hostnode

import (
	"errors"
	"io"
	"strings"

	"github.com/gin-gonic/gin"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"
	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
)

// RegisterJoin 注册节点自助注册端点（挂在 agent 前缀上，令牌头鉴权，不经会话）。
//
// 与 Register（会话内的节点管理）分开的原因：这条链的调用方是「正在执行
// 注册命令的节点」，不可能持有面板会话；鉴权完全由 X-Node-Token 头的
// 注册令牌承担（service.Register 内部对 node_join 逐枚校验）。
func (h *Handler) RegisterJoin(g *gin.RouterGroup) {
	g.POST(`/register`, h.RegisterNode)
}

// IssueCommand 签发节点注册命令（令牌明文只返回一次，不创建节点记录）。
//
// @Summary 签发节点注册命令
// @Description 生成一枚注册令牌并返回明文；前端据此拼出 `gopanel -node-join=<地址> -node-token=<令牌>`，由子节点执行完成自助注册
// @Tags hostnode
// @Accept json
// @Produce json
// @Param body body hostnodedata.CommandInput false "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /hostnode/command [post]
func (h *Handler) IssueCommand(c *gin.Context) {
	in := &hostnodedata.CommandInput{}
	// 请求体可选：不带 body 时按「无备注」处理
	if err := c.ShouldBindJSON(in); err != nil && !errors.Is(err, io.EOF) {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	token, err := h.svc.IssueCommand(in.Remark)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "签发注册命令失败")
		return
	}
	response.OK(c, token)
}

// RegisterNode 受理节点自助注册（POST /api/agent/register）。
//
// 令牌走 X-Node-Token 头（与 agent 协议一致），身份信息由节点在请求体自报。
// 校验通过才创建 host_node 记录——主节点从此没有任何「直接添加节点」的入口。
//
// @Summary 节点自助注册
// @Description 节点持注册令牌向主节点自报身份，注册成功返回节点 UUID
// @Tags agent
// @Accept json
// @Produce json
// @Param X-Node-Token header string true "注册令牌"
// @Param body body hostnodedata.RegisterInput true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Failure 401 {object} response.Body "令牌无效"
// @Router /agent/register [post]
func (h *Handler) RegisterNode(c *gin.Context) {
	in := &hostnodedata.RegisterInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	token := strings.TrimSpace(c.GetHeader(nodeagentdata.HeaderToken))
	result, err := h.svc.Register(token, in)
	switch {
	case err == nil:
		response.OK(c, result)
	case errors.Is(err, berrors.ErrUnauthorized):
		response.Error(c, 401, `接入令牌无效`)
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, "令牌与自报信息不能为空")
	default:
		_ = c.Error(err)
		response.ServerError(c, "节点注册失败")
	}
}
