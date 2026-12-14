// waf_install.go WAF 引擎与 CRS 规则集的安装接口（后台任务化）。
//
// 从 waf.go 拆出的原因：gvt 单文件行数门禁（.go 上限 300 行），
// 安装链路自成一体（任务防重入语义一致），独立后便于维护。
package waf

import (
	"errors"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
	"github.com/gin-gonic/gin"
)

// InstallEngine 安装 coraza-nginx 引擎（Linux 原生 nginx/openresty）。
//
// @Summary 安装 WAF 引擎（后台任务）
// @Description 下载 coraza-nginx、编译 nginx 动态模块并注入，可能耗时数分钟；
// @Description 接口立即返回后台任务 ID，脚本输出可在任务中心实时查看
// @Tags waf
// @Produce json
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 409 {object} response.Response "已有引擎安装任务进行中"
// @Router /waf/engine/install [post]
func (h *Handler) InstallEngine(c *gin.Context) {
	taskID, err := h.svc.InstallEngineTask()
	if errors.Is(err, tasksvc.ErrTaskRunning) {
		response.Conflict(c, `已有引擎安装任务进行中，请等待完成`)
		return
	}
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
}

// InstallCrs 下载安装 OWASP CRS 规则集。
//
// @Summary 安装 OWASP CRS（后台任务）
// @Description 下载并安装 OWASP CRS 规则集，接口立即返回后台任务 ID
// @Tags waf
// @Produce json
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 409 {object} response.Response "已有 CRS 安装任务进行中"
// @Router /waf/crs/install [post]
func (h *Handler) InstallCrs(c *gin.Context) {
	taskID, err := h.svc.InstallCrsTask()
	if errors.Is(err, tasksvc.ErrTaskRunning) {
		response.Conflict(c, `已有 CRS 安装任务进行中，请等待完成`)
		return
	}
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
}
