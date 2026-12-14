// login_bg.go 登录页背景的公开接口（登录页在未登录状态下读取）。
//
// 两个接口进安全入口白名单（middleware.entranceWhitelist）：
// 登录页只依赖它们决定要不要画自定义背景，被入口拦掉会表现为「背景设置不生效」。
package auth

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	authdata "cnb.cool/liumou178/GoPanel/internal/model/auth"
	"cnb.cool/liuyi178/library/response"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
)

// LoginBg 登录页背景配置（未启用时 on=false，其余字段不返回，不泄露配置）。
//
// @Summary 登录页背景
// @Description 返回管理员配置的登录页背景图（on=是否启用、url=图片地址、source=来源 url/upload、mask=遮罩浓度 0-100）；未配置或未启用时 on=false
// @Tags auth
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /auth/login-bg [get]
func (h *Handler) LoginBg(c *gin.Context) {
	url := settingssvc.LoginBgEffectiveURL()
	if strings.Compare(url, ``) == 0 {
		response.Success(c, "操作成功", authdata.LoginBgResponse{On: false})
		return
	}
	cfg := settingssvc.LoginBgSettingsGet()
	if cfg == nil {
		response.Success(c, "操作成功", authdata.LoginBgResponse{On: false})
		return
	}
	response.Success(c, "操作成功", authdata.LoginBgResponse{
		On:     true,
		URL:    url,
		Source: cfg.Source,
		Mask:   cfg.Mask,
	})
}

// LoginBgImage 已上传背景图的匿名读取接口（登录页 <img>/CSS 直接引用）。
//
// @Summary 登录页背景图
// @Description 返回管理员上传的背景图二进制内容（未上传时 404）；带 ETag 缓存，换图后文件名与 v 参数都会变化
// @Tags auth
// @Produce application/octet-stream
// @Success 200 {file} file "图片内容"
// @Failure 404 {object} response.Response "未配置背景图"
// @Router /auth/login-bg/image [get]
func (h *Handler) LoginBgImage(c *gin.Context) {
	data, contentType, modTime, err := settingssvc.OpenLoginBgImage()
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	etag := `"` + strconv.FormatInt(modTime.UnixNano(), 36) + `-` + strconv.Itoa(len(data)) + `"`
	if strings.Compare(c.GetHeader(`If-None-Match`), etag) == 0 {
		c.Status(http.StatusNotModified)
		return
	}
	c.Header(`ETag`, etag)
	c.Header(`Cache-Control`, `public, max-age=300`)
	c.Header(`X-Content-Type-Options`, `nosniff`)
	c.Data(http.StatusOK, contentType, data)
}
