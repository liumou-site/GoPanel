// image_mirror.go 系统设置「镜像站」组的读写路由（/manager/settings/image_mirror）。
//
// 与 Docker 域的 daemon_config 分开的理由：daemon.json 改的是**引擎**的镜像加速，
// 需重启 Docker 才生效；这里是**面板拉取时**用的镜像站，保存即生效。
// 放同一处容易让人以为「改完还得重启 Docker」。
package settings

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/response"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// ImageMirrorGet 读取镜像站配置。
//
// @Summary 镜像站配置查询
// @Description 返回面板拉取镜像时使用的自定义镜像站地址（mirror 为「主机[:端口]」，空表示不启用）
// @Tags settings
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/image_mirror [get]
func (h *Handler) ImageMirrorGet(c *gin.Context) {
	response.OK(c, containersettings.ImageMirrorGet())
}

// ImageMirrorSave 保存镜像站配置（留空表示清除）。
//
// @Summary 保存镜像站配置
// @Description 保存面板拉取镜像时使用的镜像站；地址可带协议与结尾斜杠，服务端会去掉协议、路径与斜杠，只保留主机[:端口]；留空表示清除（拉取直连）
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveImageMirrorRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "镜像站地址不合法"
// @Router /manager/settings/image_mirror [post]
func (h *Handler) ImageMirrorSave(c *gin.Context) {
	req := &settingsdata.SaveImageMirrorRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	cfg, err := containersettings.ImageMirrorSave(req.Mirror)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// 镜像站切换后旧版本 tag 缓存失效，安装向导下一次取数走新镜像源
	storesvc.InvalidateVersionTagCache()
	response.OK(c, cfg)
}
