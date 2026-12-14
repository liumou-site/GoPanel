// lxc_snapshot.go LXC 快照路由。
package container

import (
	"github.com/gin-gonic/gin"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
)

// LXCSnapshots 列出容器快照。
//
// @Summary 列出 LXC 快照
// @Tags container
// @Produce json
// @Param container query string true "LXC 容器名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_snapshots [get]
func (h *Handler) LXCSnapshots(c *gin.Context) {
	list, err := h.svc.ListLXCSnapshots(c.Query(`container`))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", list)
}

// LXCSnapshotCreate 创建快照（运行中的容器会短暂停机并自动恢复）。
//
// @Summary 创建 LXC 快照
// @Tags container
// @Accept json
// @Produce json
// @Param body body container.LXCSnapshotAction true "容器名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_snapshot_create [post]
func (h *Handler) LXCSnapshotCreate(c *gin.Context) {
	var req containerdata.LXCSnapshotAction
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	snapshot, err := h.svc.CreateLXCSnapshot(req.Container)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", snapshot)
}

// LXCSnapshotRestore 恢复快照（覆盖当前容器内容）。
//
// @Summary 恢复 LXC 快照
// @Tags container
// @Accept json
// @Produce json
// @Param body body container.LXCSnapshotAction true "容器名与快照名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_snapshot_restore [post]
func (h *Handler) LXCSnapshotRestore(c *gin.Context) {
	var req containerdata.LXCSnapshotAction
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := h.svc.RestoreLXCSnapshot(req.Container, req.Name); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// LXCSnapshotRemove 删除快照。
//
// @Summary 删除 LXC 快照
// @Tags container
// @Accept json
// @Produce json
// @Param body body container.LXCSnapshotAction true "容器名与快照名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_snapshot_remove [post]
func (h *Handler) LXCSnapshotRemove(c *gin.Context) {
	var req containerdata.LXCSnapshotAction
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := h.svc.DeleteLXCSnapshot(req.Container, req.Name); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}
