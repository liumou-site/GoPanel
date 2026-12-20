// Package ipwhitelist IP 白名单域 gin 路由处理。
//
// 迁移自 backend/handler/ip_whitelist.go：REST 风格，
// 语义与旧接口一一对应（列表/新增/删除/当前 IP）。
// 条目校验与读改写持久化在 service 层（ipwhitelist.Add/Remove），
// 本包只做参数绑定、错误映射与响应包装。
package ipwhitelist

import (
	"errors"

	ipwhitelistdata "cnb.cool/liumou178/GoPanel/internal/model/ipwhitelist"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	ipwhitelistsvc "cnb.cool/liumou178/GoPanel/internal/service/ipwhitelist"
	"cnb.cool/liuyi178/library/response"
)

// Handler IP 白名单路由处理器。
type Handler struct{}

// New 创建白名单处理器。
func New() *Handler {
	return &Handler{}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.POST(``, h.Add)
	g.DELETE(``, h.Delete)
	g.GET(`current_ip`, h.CurrentIP)
}

// Index 白名单列表（空列表表示所有 IP 均可访问）。
//
// @Summary IP 白名单列表
// @Description 返回 IP 白名单列表
// @Tags ip_whitelist
// @Produce json
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /ip-whitelist [get]
func (h *Handler) Index(c *gin.Context) {
	entries, err := ipwhitelistsvc.LoadEntries()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "读取 IP 白名单失败", err)
		return
	}
	rows := make([]ipwhitelistdata.Row, 0, len(entries))
	for i, e := range entries {
		rows = append(rows, ipwhitelistdata.Row{ID: i + 1, IP: e.IP, Remark: e.Remark, Created: e.Created})
	}
	response.Success(c, "操作成功", ipwhitelistdata.ListResult{List: rows, Total: len(rows)})
}

// Add 添加单个 IP 或 CIDR 段到白名单。
//
// @Summary 新增 IP 白名单
// @Description 把指定 IP 加入白名单（白名单非空时仅名单内 IP 可访问后台）
// @Tags ip_whitelist
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ip-whitelist [post]
func (h *Handler) Add(c *gin.Context) {
	var form struct {
		IP     string `json:"ip"`     // 白名单 IP 或网段
		Remark string `json:"remark"` // 备注
	}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := ipwhitelistsvc.Add(form.IP, form.Remark); err != nil {
		_ = c.Error(err)
		switch {
		case errors.Is(err, ipwhitelistsvc.ErrInvalidIP):
			response.BadRequest(c, "无效的 IP 地址或 CIDR 段")
		case errors.Is(err, ipwhitelistsvc.ErrDuplicateIP):
			response.BadRequest(c, "该 IP 已在白名单中")
		default:
			httperr.Failure(c, "保存白名单失败", err)
		}
		return
	}
	response.Success(c, "操作成功", ipwhitelistdata.Result{IP: form.IP})
}

// Delete 从白名单删除指定 IP。
//
// @Summary 删除 IP 白名单
// @Description 从白名单中移除指定 IP
// @Tags ip_whitelist
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ip-whitelist [delete]
func (h *Handler) Delete(c *gin.Context) {
	var form struct {
		IP string `json:"ip"` // 待移除的 IP 或网段
	}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := ipwhitelistsvc.Remove(form.IP); err != nil {
		_ = c.Error(err)
		if errors.Is(err, ipwhitelistsvc.ErrEntryNotFound) {
			response.NotFound(c, "该 IP 不在白名单中")
			return
		}
		httperr.Failure(c, "保存白名单失败", err)
		return
	}
	response.Success(c, "操作成功", ipwhitelistdata.Result{IP: form.IP})
}

// CurrentIP 返回当前请求来源 IP。
//
// @Summary 当前客户端 IP
// @Description 返回当前请求的客户端出口 IP，便于一键加入白名单
// @Tags ip_whitelist
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ip-whitelist/current_ip [get]
func (h *Handler) CurrentIP(c *gin.Context) {
	response.Success(c, "操作成功", ipwhitelistdata.Result{IP: c.ClientIP()})
}
