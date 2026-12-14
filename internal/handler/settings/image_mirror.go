// image_mirror.go 系统设置「镜像站」组的读写路由（/manager/settings/image_mirror）。
//
// 与 Docker 域的 daemon_config 分开的理由：daemon.json 改的是**引擎**的镜像加速，
// 需重启 Docker 才生效；这里是**面板拉取时**用的镜像站，保存即生效。
// 放同一处容易让人以为「改完还得重启 Docker」。
package settings

import (
	"encoding/json"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liuyi178/library/response"
)

// ImageMirrorGet 读取镜像站配置。
//
// @Summary 镜像站配置查询
// @Description 返回面板加速镜像池（mirrors 为「主机[:端口]」列表；custom=false 表示未手动配置、运行时使用在线免登录的自动站点池）
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/image_mirror [get]
func (h *Handler) ImageMirrorGet(c *gin.Context) {
	response.Success(c, "操作成功", containersettings.ImageMirrorGet())
}

// ImageMirrorSave 保存镜像池配置（可增删站点；空池表示拉取直连，auto=true 恢复自动站点池）。
//
// @Summary 保存镜像池配置
// @Description 保存面板加速镜像池：mirrors 为站点列表（最多 3 个，可带协议与结尾斜杠，服务端只保留主机[:端口]）；空数组表示清空（拉取直连）；auto=true 恢复在线免登录的自动站点池
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveImageMirrorRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "镜像站地址不合法"
// @Router /manager/settings/image_mirror [post]
func (h *Handler) ImageMirrorSave(c *gin.Context) {
	req := &settingsdata.SaveImageMirrorRequest{}
	dec := json.NewDecoder(c.Request.Body)
	// 拒绝未知字段：避免把旧字段 / 拼写错误静默忽略后误以为保存成功
	dec.DisallowUnknownFields()
	if err := dec.Decode(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	var (
		cfg settingsdata.ImageMirrorSettings
		err error
	)
	if req.Auto {
		if req.Mirrors != nil {
			response.BadRequest(c, `auto=true 时不能同时提交 mirrors`)
			return
		}
		cfg, err = containersettings.ImageMirrorResetPool()
	} else {
		if req.Mirrors == nil {
			response.BadRequest(c, `缺少 mirrors（空数组表示清空镜像池）`)
			return
		}
		cfg, err = containersettings.ImageMirrorSavePool(*req.Mirrors)
	}
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// 镜像站切换后旧版本 tag 缓存失效，安装向导下一次取数走新镜像源
	storesvc.InvalidateVersionTagCache()
	response.Success(c, "操作成功", cfg)
}
