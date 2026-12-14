// proxy.go 系统设置「代理地址」组：查询 / 保存 / 连通性测试。
//
// 生效范围见 internal/pkg/httpx 包注释：升级检查/下载、应用商店、AI 对话/平台、
// Docker registry 探测、SSL 证书签发等对外请求走代理；子节点与内网服务保持直连。
package settings

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liuyi178/library/response"
)

// ProxyGet 查询代理地址配置。
//
// @Summary 代理地址配置查询
// @Description 返回代理开关与地址（面板对外请求经 internal/pkg/httpx 走该代理）
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/proxy [get]
func (h *Handler) ProxyGet(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.ProxyGet())
}

// ProxySave 保存代理地址设置。
//
// @Summary 保存代理地址
// @Description 启用时地址必填（http/https/socks5，可带 user:pass@）；关闭时保留原地址
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveProxyRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/proxy [post]
func (h *Handler) ProxySave(c *gin.Context) {
	req := &settingsdata.SaveProxyRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	cfg, err := settingssvc.ProxySave(req.Enabled, req.Address)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", cfg)
}

// ProxyTest 代理连通性测试。
//
// @Summary 代理连通性测试
// @Description 经指定代理（留空则用已保存配置）请求目标 URL，返回状态码与耗时
// @Tags settings
// @Produce json
// @Param body body settingsdata.ProxyTestRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/proxy/test [post]
func (h *Handler) ProxyTest(c *gin.Context) {
	req := &settingsdata.ProxyTestRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	// 测不通不是接口错误：结果由 Success / Error 字段承载，前端原样展示
	response.Success(c, "操作成功", settingssvc.ProxyTest(req))
}
