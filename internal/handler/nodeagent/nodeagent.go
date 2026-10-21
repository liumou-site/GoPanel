// Package nodeagent 子节点 agent 域 gin 路由处理。
//
// 两组路由，鉴权方式完全不同，注册在两条链上：
//
//	RegisterAgent  /api/agent/*        主节点反代调用（X-Node-Token，见 middleware.NodeTokenAuth）
//	RegisterSelf   /api/nodeagent/self 面板管理员在子节点本机配置「接入哪台主节点」（会话登录）
package nodeagent

import (
	"errors"
	"io"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	nodeagentsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/nodeagent"
)

// Handler 子节点 agent 域路由处理器。
type Handler struct {
	svc *nodeagentsvc.Service // 子节点业务服务（令牌保管 / 协议应答 / 配置落盘）
}

// New 创建子节点 agent 处理器。
func New(svc *nodeagentsvc.Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterAgent 注册 agent 协议端点。
// 调用方必须已在该分组上挂 middleware.NodeTokenAuth——这里不重复做鉴权。
func (h *Handler) RegisterAgent(g *gin.RouterGroup) {
	g.GET(`/status`, h.Status)
	g.GET(`/hello`, h.Hello)
	g.GET(`/metrics`, h.Metrics)
	g.GET(`/upgrade`, h.UpgradeStatus)
	g.POST(`/upgrade`, h.Upgrade)
	g.POST(`/config`, h.Config)
}

// RegisterSelf 注册本机接入配置端点（需登录）。
func (h *Handler) RegisterSelf(g *gin.RouterGroup) {
	g.GET(`/self`, h.Self)
	g.PUT(`/self`, h.SetSelf)
	g.POST(`/self/refresh`, h.Refresh)
	g.DELETE(`/self`, h.ClearSelf)
}

// Status 节点运行信息（主节点在线探测接口）。
//
// @Summary 节点运行信息
// @Description 返回本机 GoPanel 的版本与运行平台，供主节点在线探测
// @Tags agent
// @Produce json
// @Param X-Node-Token header string true "节点接入令牌"
// @Success 200 {object} response.Body "操作成功"
// @Router /agent/status [get]
func (h *Handler) Status(c *gin.Context) {
	response.OK(c, h.svc.Status())
}

// Hello 握手：返回节点身份与协议版本。
//
// @Summary 节点握手
// @Description 返回本机主机名、版本、平台与 agent 协议版本
// @Tags agent
// @Produce json
// @Param X-Node-Token header string true "节点接入令牌"
// @Success 200 {object} response.Body "操作成功"
// @Router /agent/hello [get]
func (h *Handler) Hello(c *gin.Context) {
	response.OK(c, h.svc.Hello())
}

// Metrics 节点实时性能指标（主节点采样数据源）。
//
// @Summary 节点实时性能指标
// @Description 返回本机实时性能：负载、CPU/内存/交换分区使用率、磁盘使用率、网络累计流量、进程数
// @Tags agent
// @Produce json
// @Param X-Node-Token header string true "节点接入令牌"
// @Success 200 {object} response.Body "操作成功"
// @Router /agent/metrics [get]
func (h *Handler) Metrics(c *gin.Context) {
	response.OK(c, h.svc.Metrics())
}

// UpgradeStatus 节点升级状态（主节点「检查更新」的数据源）。
//
// @Summary 节点升级状态
// @Description 返回本机版本、最新可用版本、是否可升级、更新方式与升级进度
// @Tags agent
// @Produce json
// @Param X-Node-Token header string true "节点接入令牌"
// @Success 200 {object} response.Body "操作成功"
// @Router /agent/upgrade [get]
func (h *Handler) UpgradeStatus(c *gin.Context) {
	response.OK(c, h.svc.UpgradeStatus())
}

// Upgrade 受理主节点下发的升级指令（后台下载，可选自动重启）。
//
// @Summary 节点升级
// @Description 受理升级指令：后台检查并下载升级包，restart=true 时下载完成后自动重启生效；立即返回受理结果
// @Tags agent
// @Accept json
// @Produce json
// @Param X-Node-Token header string true "节点接入令牌"
// @Param body body nodeagentdata.UpgradeRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /agent/upgrade [post]
func (h *Handler) Upgrade(c *gin.Context) {
	in := nodeagentdata.UpgradeRequest{}
	// 请求体可选：不带 body 时按「只下载不重启」处理（重启必须显式要求）
	if err := c.ShouldBindJSON(&in); err != nil && !errors.Is(err, io.EOF) {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	response.OK(c, h.svc.StartUpgrade(in.Restart))
}

// Config 接收主节点推送的配置并落盘。
//
// @Summary 接收配置推送
// @Description 主节点把站点配置片段推送到节点，落盘到 data/node-config/<类型>/
// @Tags agent
// @Accept json
// @Produce json
// @Param X-Node-Token header string true "节点接入令牌"
// @Param body body nodeagentdata.ConfigPush true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /agent/config [post]
func (h *Handler) Config(c *gin.Context) {
	push := nodeagentdata.ConfigPush{}
	if err := c.ShouldBindJSON(&push); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	result, err := h.svc.ApplyConfig(push)
	if err != nil {
		if errors.Is(err, berrors.ErrInvalidInput) {
			response.BadRequest(c, "配置类型/文件名非法，或内容超出上限")
			return
		}
		_ = c.Error(err)
		response.ServerError(c, "配置落盘失败")
		return
	}
	response.OK(c, result)
}

// Self 查询本机接入状态。
//
// 顺带轮询一次审批结果：管理员在主节点点「同意」后，子节点刷新页面
// 即可看到状态变为已接入并拿到 API Key。
//
// @Summary 本机接入状态
// @Description 返回本机主机名、版本、申请状态与「是否已领取 API Key」
// @Tags nodeagent
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /nodeagent/self [get]
func (h *Handler) Self(c *gin.Context) {
	if _, err := h.svc.RefreshApply(); err != nil {
		logger.Warn(`轮询主节点审批结果失败`, zap.Error(err))
	}
	view, err := h.svc.Self()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询本机接入状态失败")
		return
	}
	response.OK(c, view)
}

// SetSelf 保存主节点地址并发起接入申请。
//
// 两步的语义：先写本机 KV（SetJoin），再带本机生成的申请凭据调主节点
// /api/agent/apply。主节点暂不可达时前者仍然生效，响应以 applied=false
// 带回 warning——地址已保存，网络恢复后重新保存一次即可（幂等）。
//
// @Summary 发起本机接入申请
// @Description 只填主节点地址；保存后自动提交申请，等待主节点管理员同意
// @Tags nodeagent
// @Accept json
// @Produce json
// @Param body body nodeagentdata.JoinInput true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /nodeagent/self [put]
func (h *Handler) SetSelf(c *gin.Context) {
	in := nodeagentdata.JoinInput{}
	if err := c.ShouldBindJSON(&in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	master, err := h.svc.SetJoin(in.Master)
	if err != nil {
		if errors.Is(err, berrors.ErrInvalidInput) {
			response.BadRequest(c, "主节点地址必须形如 http://10.0.0.2:12395")
			return
		}
		_ = c.Error(err)
		response.ServerError(c, "保存接入信息失败")
		return
	}
	result := &nodeagentdata.JoinResult{}
	if applied, err := h.svc.RequestJoin(master, in.Address); err != nil {
		result.Warning = err.Error()
		logger.Warn(`接入地址已保存，但提交申请失败`,
			zap.String(`master`, strings.TrimRight(master, `/`)), zap.Error(err))
	} else {
		*result = *applied
	}
	response.OK(c, result)
}

// Refresh 主动轮询审批结果（同意后领取 API Key）。
//
// @Summary 刷新接入申请状态
// @Description 向主节点查询最近一次申请的审批结果；通过时保存专属 API Key
// @Tags nodeagent
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /nodeagent/self/refresh [post]
func (h *Handler) Refresh(c *gin.Context) {
	state, err := h.svc.RefreshApply()
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	if state == nil {
		response.BadRequest(c, "本机尚未提交过接入申请")
		return
	}
	response.OK(c, state)
}

// ClearSelf 清除本机接入信息（本机不再接受任何主节点管理）。
//
// @Summary 解除本机接入
// @Description 清除主节点地址与接入令牌，本机立即停止响应 /api/agent/* 请求
// @Tags nodeagent
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /nodeagent/self [delete]
func (h *Handler) ClearSelf(c *gin.Context) {
	if err := h.svc.Leave(); err != nil {
		_ = c.Error(err)
		response.ServerError(c, "解除本机接入失败")
		return
	}
	response.OK(c, nil)
}
