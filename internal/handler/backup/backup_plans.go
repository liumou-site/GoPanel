// backup_plans.go 备份计划接口：CRUD / 启停 / 立即执行。
package backup

import (
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liuyi178/library/response"

	"github.com/gin-gonic/gin"
)

// planEnableReq 启停请求体。
type planEnableReq struct {
	Enabled bool `json:"enabled"`
}

// Plans 计划列表。
//
// @Summary 备份计划列表
// @Description 返回全部定时备份计划（含下次执行时间）
// @Tags backup
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/plans [get]
func (h *Handler) Plans(c *gin.Context) {
	rows, err := h.svc.ListPlans()
	if err != nil {
		fail(c, `查询备份计划`, err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// PlanCreate 新建计划。
//
// @Summary 新建备份计划
// @Description 新建定时备份计划（cron 表达式校验通过后入库并装载）
// @Tags backup
// @Accept json
// @Produce json
// @Param body body backupdata.PlanCreate true "计划信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/plans [post]
func (h *Handler) PlanCreate(c *gin.Context) {
	var req backupdata.PlanCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	view, err := h.svc.CreatePlan(&req)
	if err != nil {
		fail(c, `新建备份计划`, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// PlanUpdate 修改计划。
//
// @Summary 修改备份计划
// @Description 修改计划配置（cron 变更时重算下次执行时间）
// @Tags backup
// @Accept json
// @Produce json
// @Param id path int true "计划 ID"
// @Param body body backupdata.PlanUpdate true "计划信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/plans/{id} [put]
func (h *Handler) PlanUpdate(c *gin.Context) {
	var req backupdata.PlanUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	req.Id = pathID(c)
	if err := h.svc.UpdatePlan(&req); err != nil {
		fail(c, `修改备份计划`, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// PlanDelete 删除计划。
//
// @Summary 删除备份计划
// @Description 删除定时备份计划（历史记录保留）
// @Tags backup
// @Produce json
// @Param id path int true "计划 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/plans/{id} [delete]
func (h *Handler) PlanDelete(c *gin.Context) {
	if err := h.svc.DeletePlan(pathID(c)); err != nil {
		fail(c, `删除备份计划`, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// PlanEnable 启停计划。
//
// @Summary 启用 / 停用计划
// @Description 切换计划启用状态（启用时重算下次执行时间）
// @Tags backup
// @Accept json
// @Produce json
// @Param id path int true "计划 ID"
// @Param body body planEnableReq true "启停状态"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/plans/{id}/enable [post]
func (h *Handler) PlanEnable(c *gin.Context) {
	var req planEnableReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := h.svc.SetPlanEnabled(pathID(c), req.Enabled); err != nil {
		fail(c, `切换计划状态`, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// PlanRun 立即执行一次计划。
//
// @Summary 立即执行计划
// @Description 不等下次调度时间，立即按计划目标执行一轮备份
// @Tags backup
// @Produce json
// @Param id path int true "计划 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/plans/{id}/run [post]
func (h *Handler) PlanRun(c *gin.Context) {
	h.svc.RunPlanOnce(pathID(c))
	response.Success(c, "操作成功", nil)
}
