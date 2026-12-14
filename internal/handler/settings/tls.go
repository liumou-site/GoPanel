// tls.go HTTPS 证书源管理的路由处理（GET/POST /manager/settings/tls）。
package settings

import (
	"errors"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liuyi178/library/response"
)

func (h *Handler) registerTls(g *gin.RouterGroup) {
	g.GET(`/tls`, h.TlsGet)
	g.POST(`/tls`, h.TlsSave)
}

// TlsGet 查询 HTTPS 证书状态。
//
// @Summary HTTPS 证书状态
// @Description 面板端口 HTTPS 运行态、当前证书源（自建 CA / 自定义）、两套证书摘要与实际生效证书
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/tls [get]
func (h *Handler) TlsGet(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.TlsState())
}

// TlsSave 切换证书源（自定义证书粘贴 PEM 保存，热生效）。
//
// @Summary 切换 HTTPS 证书源
// @Description source=custom 时校验并保存证书/私钥 PEM（tls.X509KeyPair 校验，不匹配当场报错），source=self 切回自建证书；均热生效无需重启
// @Tags settings
// @Accept json
// @Produce json
// @Param body body settingssvc.TlsSaveRequest true "证书源切换请求"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误或证书与私钥不匹配"
// @Router /manager/settings/tls [post]
func (h *Handler) TlsSave(c *gin.Context) {
	var req settingssvc.TlsSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	state, err := settingssvc.TlsSave(&req)
	if err != nil {
		if errors.Is(err, berrors.ErrInvalidInput) {
			response.BadRequest(c, "证书源取值非法，或既未选择证书资产也未粘贴证书/私钥")
			return
		}
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", state)
}
