// container_more.go 容器「更多」操作接口：重命名 / 提交为镜像。
package container

import (
	"errors"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ContainerRename 容器重命名（新名称重复或非法时拒绝）。
//
// @Summary 重命名容器
// @Description 校验新名称合法性与占用后执行引擎改名；运行中的容器同样支持
// @Tags container
// @Produce json
// @Param id query string true "容器 ID 或名称"
// @Param name query string true "新容器名（字母数字开头，仅含字母数字 _ . -）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "名称为空 / 不合法 / 已被占用"
// @Router /manager/container/container_rename [post]
func (h *Handler) ContainerRename(c *gin.Context) {
	id, name := c.Query(`id`), c.Query(`name`)
	if err := h.svc.RenameContainer(id, name); err != nil {
		response.BadRequest(c, "重命名容器失败: "+err.Error())
		return
	}
	h.svc.RenameContainerEgress(id, name)
	response.Success(c, "操作成功", containermodel.ContainerNameResponse{Name: name})
}

// ContainerCommitRequest 提交容器为镜像请求体。
type ContainerCommitRequest struct {
	ID      string `json:"id"`      // 容器 ID 或名称
	Repo    string `json:"repo"`    // 镜像仓库名（可含 registry 前缀）
	Tag     string `json:"tag"`     // 标签（缺省 latest）
	Author  string `json:"author"`  // 作者（可选）
	Comment string `json:"comment"` // 提交说明（可选）
}

// ContainerCommit 提交容器为镜像（后台任务）。
//
// @Summary 提交容器为镜像
// @Description 把容器当前文件系统状态提交为新镜像；大容器耗时可达分钟级，
// @Description 接口立即返回后台任务 ID，结果与进度见任务中心或进度弹窗
// @Tags container
// @Accept json
// @Produce json
// @Param body body ContainerCommitRequest true "容器 ID 与目标镜像名"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "参数缺失"
// @Failure 409 {object} response.Response "同容器同目标镜像已有提交任务进行中"
// @Router /manager/container/container_commit [post]
func (h *Handler) ContainerCommit(c *gin.Context) {
	var req ContainerCommitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	taskID, err := h.svc.CommitContainerTask(&containersvc.CommitContainerRequest{
		ID:      req.ID,
		Repo:    req.Repo,
		Tag:     req.Tag,
		Author:  req.Author,
		Comment: req.Comment,
	})
	if errors.Is(err, tasksvc.ErrTaskRunning) {
		response.Conflict(c, "该容器已有提交任务进行中，请等待完成")
		return
	}
	if err != nil {
		response.BadRequest(c, "提交容器为镜像失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
}
