// hosts.go 主机 hosts（/etc/hosts）管理的路由处理。
package settings

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liuyi178/library/response"
)

// registerHosts 注册 hosts 管理路由。
func (h *Handler) registerHosts(g *gin.RouterGroup) {
	g.GET(`/hosts`, h.HostsGet)
	g.POST(`/hosts`, h.HostsSave)
}

// HostsGet 查询 /etc/hosts 解析记录。
//
// @Summary 主机 hosts 查询
// @Description 返回 /etc/hosts 的全部行：解析记录（entry，可结构化编辑）与原样保留行（raw，注释 / 空行），附写权限探测
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/hosts [get]
func (h *Handler) HostsGet(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.HostsGet())
}

// HostsSave 保存 /etc/hosts。
//
// @Summary 主机 hosts 保存
// @Description 整表校验后先备份原文件（/etc/hosts.gopanel.bak）再原子写回；至少保留一条解析记录
// @Tags settings
// @Accept json
// @Produce json
// @Param body body settingsdata.HostsSaveRequest true "全部行（与查询同构）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数或记录校验失败"
// @Router /manager/settings/hosts [post]
func (h *Handler) HostsSave(c *gin.Context) {
	var req settingsdata.HostsSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	view, err := settingssvc.HostsSave(req.Lines)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}
