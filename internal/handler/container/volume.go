// 卷管理接口：创建 / 删除。
//
// 只读查询（列表 / 详情）在 docker_query.go 与 docker_detail.go，
// 未使用卷清理在 docker_infra_clean.go，本文件补齐卷的写操作。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liuyi178/library/response"
)

// VolumeCreate 创建卷。
//
// @Summary 创建卷
// @Description 创建命名卷，支持指定驱动、驱动选项与标签；卷名不合法或同名卷已存在时直接拒绝
// @Tags container
// @Accept json
// @Produce json
// @Param body body containersvc.VolumeCreateInput true "卷配置"
// @Success 200 {object} response.Response "返回 {name, driver, mountpoint}"
// @Failure 400 {object} response.Response "卷名不合法 / 同名卷已存在(DOCKER.VOLUME.NAME_CONFLICT) / 驱动插件不可用(DOCKER.VOLUME.DRIVER_UNAVAILABLE)"
// @Failure 503 {object} response.Response "Docker 引擎不可用"
// @Router /manager/container/volume_create [post]
func (h *Handler) VolumeCreate(c *gin.Context) {
	var req containersvc.VolumeCreateInput
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.CreateVolumeAt(c.Query(`endpoint`), &req)
	if err != nil {
		infraError(c, err, "创建卷")
		return
	}
	response.Success(c, "操作成功", res)
}

// VolumeRemove 删除卷。
//
// @Summary 删除卷
// @Description 按名称删除卷；被容器引用时默认拒绝（DOCKER.VOLUME.IN_USE），force=true 时强制删除（卷内数据一并丢失）
// @Tags container
// @Produce json
// @Param name query string true "卷名"
// @Param force query bool false "是否强制删除（默认 false）"
// @Param endpoint query string false "目标引擎端点；聚合列表按行传入"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "卷名不合法 / 卷被容器占用(DOCKER.VOLUME.IN_USE) / 驱动插件不可用(DOCKER.VOLUME.DRIVER_UNAVAILABLE)"
// @Failure 404 {object} response.Response "卷不存在(DOCKER.VOLUME.NOT_FOUND)"
// @Failure 503 {object} response.Response "Docker 引擎不可用"
// @Router /manager/container/volume_remove [post]
func (h *Handler) VolumeRemove(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	if err := h.svc.RemoveVolumeAt(c.Query("endpoint"), name, strings.EqualFold(c.Query("force"), `true`)); err != nil {
		infraError(c, err, "删除卷")
		return
	}
	response.Success(c, "操作成功", nil)
}
