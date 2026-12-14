// login_bg.go 系统设置 - 登录背景路由。
//
// 面向管理后台「系统设置 → 登录背景」页：查询配置、保存配置、上传图片、清除背景。
// 登录页侧读取背景的公开接口在 handler/auth（GET /auth/login-bg[/image]）。
package settings

import (
	"strings"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	"cnb.cool/liuyi178/library/response"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
)

// registerLoginBg 注册登录背景路由（挂在 /manager/settings/login-bg 下）。
func (h *Handler) registerLoginBg(g *gin.RouterGroup) {
	g.GET(`/login-bg`, h.LoginBgState)
	g.POST(`/login-bg`, h.LoginBgSave)
	g.POST(`/login-bg/upload`, h.LoginBgUpload)
	g.DELETE(`/login-bg`, h.LoginBgClear)
}

// LoginBgState 查询登录背景配置与已上传文件信息。
//
// @Summary 登录背景配置查询
// @Description 返回已保存配置、当前生效图片地址、已上传文件信息与环境提示
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/login-bg [get]
func (h *Handler) LoginBgState(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.LoginBgState())
}

// LoginBgSave 保存登录背景配置（启用/来源/外链地址/遮罩浓度）。
//
// @Summary 保存登录背景配置
// @Description 启用时必须已有可用图片；source=upload 只能通过上传接口切换
// @Tags settings
// @Produce json
// @Param body body settingsdata.LoginBgSaveRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误 / 缺少图片"
// @Router /manager/settings/login-bg [post]
func (h *Handler) LoginBgSave(c *gin.Context) {
	req := &settingsdata.LoginBgSaveRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	if _, err := settingssvc.LoginBgSave(req, true); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", settingssvc.LoginBgState())
}

// LoginBgUpload 上传登录背景图（PNG/JPG/WebP/GIF/AVIF/BMP/SVG，上限 8MB）。
//
// @Summary 上传登录背景图
// @Description 保存上传图片到面板配置目录并切换来源为 upload；上传后仍需保存配置才会在登录页生效
// @Tags settings
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "背景图文件"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "未选择文件 / 非图片 / 体积超限"
// @Router /manager/settings/login-bg/upload [post]
func (h *Handler) LoginBgUpload(c *gin.Context) {
	fileHeader, err := c.FormFile(`file`)
	if err != nil {
		response.BadRequest(c, `请选择要上传的图片文件`)
		return
	}
	if contentType := settingsdata.LoginBgImageContentType(fileHeader.Filename); strings.Compare(contentType, ``) == 0 {
		response.BadRequest(c, `不支持的图片格式：仅支持 PNG / JPG / WebP / GIF / AVIF / BMP / SVG`)
		return
	}
	if fileHeader.Size > settingssvc.MaxLoginBgBytes {
		response.BadRequest(c, `图片过大（上限 8 MB）`)
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		response.BadRequest(c, `读取上传文件失败`)
		return
	}
	defer func() { _ = file.Close() }()
	result, err := settingssvc.SaveLoginBgImage(fileHeader.Filename, file)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", settingsdata.LoginBgUploadResult{Upload: result, State: settingssvc.LoginBgState()})
}

// LoginBgClear 清除登录背景：停止启用并删除已上传图片。
//
// @Summary 清除登录背景
// @Description 关闭自定义背景（登录页回退内置光斑背景），并删除面板上已上传的图片文件
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/login-bg [delete]
func (h *Handler) LoginBgClear(c *gin.Context) {
	if _, err := settingssvc.LoginBgClear(); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", settingssvc.LoginBgState())
}
