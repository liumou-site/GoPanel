// docker_pull_strategy.go 拉取策略读写路由（/manager/docker/pull_strategy）。
//
// 与镜像站设置同属「面板拉取」域：镜像站决定走哪个入口，策略决定多个入口
// 是并行竞速还是串行兜底，两者都在保存后立即生效、不需要重启 Docker。
package docker

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/docker"
	"cnb.cool/liumou178/GoPanel/internal/response"
	dockersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/docker"
)

// PullStrategyGet 读取拉取策略。
//
// @Summary 拉取策略查询
// @Description 返回面板拉取镜像时的多站策略：parallel（并行竞速，默认）/ serial（串行兜底）
// @Tags docker
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/pull_strategy [get]
func (h *Handler) PullStrategyGet(c *gin.Context) {
	response.OK(c, dockersettings.PullStrategyGet())
}

// PullStrategySave 保存拉取策略。
//
// @Summary 保存拉取策略
// @Description 可选 parallel（并行竞速，默认）/ serial（串行兜底）；留空表示恢复默认并行
// @Tags docker
// @Accept json
// @Produce json
// @Param body body settingsdata.SavePullStrategyRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "策略取值不合法"
// @Router /manager/docker/pull_strategy [post]
func (h *Handler) PullStrategySave(c *gin.Context) {
	req := &settingsdata.SavePullStrategyRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	cfg, err := dockersettings.PullStrategySave(req.Strategy)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, cfg)
}
