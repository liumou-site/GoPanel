// lxc_archive.go LXC 容器模板、克隆与镜像导出接口。
package container

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/response"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// LxcContainerTemplate 把容器制作为本地模板镜像（后台任务）。
//
// @Summary LXC 制作模板镜像
// @Description 创建「制作 LXC 模板」后台任务并立即返回 task_id；任务会停止容器、打包 rootfs 到 /opt/gopanel/data/lxc/images/local/<template_name>，完成后恢复运行，过程见任务日志
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.TemplateContainerOptions true "模板参数"
// @Success 200 {object} response.Body "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Body "模板参数非法"
// @Failure 409 {object} response.Body "已有模板制作任务进行中"
// @Router /manager/container/lxc_container_template [post]
func (h *Handler) LxcContainerTemplate(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt lxcapi.TemplateContainerOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	taskID, err := h.svc.LXCTemplateCreateTask(opt)
	switch {
	case err == nil:
		response.OK(c, gin.H{`task_id`: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `已有模板制作任务进行中，请等待其完成`)
	default:
		_ = c.Error(err)
		response.BadRequest(c, `制作模板镜像失败：`+err.Error())
	}
}

// LxcContainerClone 克隆 LXC 容器。
//
// @Summary LXC 克隆容器
// @Description 复制 rootfs、面板附加磁盘与配置，分配新的数字 ID；默认不启动新容器
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.CloneContainerOptions true "克隆参数"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_container_clone [post]
func (h *Handler) LxcContainerClone(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt lxcapi.CloneContainerOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.CloneLXCContainer(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `克隆容器失败：`+err.Error())
		return
	}
	response.OK(c, res)
}

// LxcContainerExport 导出 LXC 容器 rootfs 归档。
//
// @Summary LXC 导出容器镜像
// @Description 停止容器后把 rootfs 打包为 tar.gz，以附件下载；完成后恢复原运行状态
// @Tags container
// @Accept json
// @Produce application/gzip
// @Param body body lxcapi.ExportContainerOptions true "导出参数"
// @Success 200 {file} binary "rootfs tar.gz 归档"
// @Router /manager/container/lxc_container_export [post]
func (h *Handler) LxcContainerExport(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt lxcapi.ExportContainerOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.ExportLXCContainer(strings.TrimSpace(opt.Name))
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `导出容器镜像失败：`+err.Error())
		return
	}
	// c.File 同步写完后删除临时归档，避免大文件长期占用 /tmp。
	defer func() { _ = os.Remove(res.Path) }()
	c.Header(`Content-Disposition`, fmt.Sprintf(`attachment; filename="%s"`, res.FileName))
	c.Header(`Content-Type`, `application/gzip`)
	c.File(res.Path)
}
