// 应用商店仓库源：列表 / 新增 / 编辑 / 删除 / 同步。
package store

import (
	"errors"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// RepoIndex 仓库源列表。
//
// @Summary 应用仓库列表
// @Description 返回已配置的应用仓库（store repo）列表
// @Tags store
// @Produce json
// @Success 200 {object} response.Response{data=[]storedata.RepoView} "操作成功"
// @Router /store/repos [get]
func (h *Handler) RepoIndex(c *gin.Context) {
	req := &storedata.RepoQueryRequest{
		LikeName: c.Query("name"),
		Page:     atoi(c, "page"),
		Size:     atoi(c, "size"),
	}
	req.Normalize()
	rows, total, err := h.svc.ListRepos(req)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询商店仓库失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: req.Page, PageSize: req.Size}))
}

// RepoAdd 新增仓库源。
//
// @Summary 新增应用仓库
// @Description 新增应用仓库（应用市场索引来源）
// @Tags store
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /store/repos [post]
func (h *Handler) RepoAdd(c *gin.Context) {
	in := &storedata.RepoInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	switch err := h.svc.CreateRepo(in); {
	case err == nil:
		response.Success(c, "操作成功", storedata.RepoCreateResult{})
	case errors.Is(err, berrors.ErrInvalidInput):
		// 服务层包装了具体原因（仓库地址为空 / 唯一 KEY 不合法），直接透出
		response.BadRequest(c, err.Error())
	case errors.Is(err, berrors.ErrConflict):
		response.BadRequest(c, "仓库已存在（名称或唯一 KEY 冲突）")
	default:
		httperr.Failure(c, "新增商店仓库失败", err)
	}
}

// RepoEdit 编辑仓库源。
//
// @Summary 编辑应用仓库
// @Description 按 ID 更新应用仓库
// @Tags store
// @Produce json
// @Param id path int true "仓库ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /store/repos/{id} [put]
func (h *Handler) RepoEdit(c *gin.Context) {
	in := &storedata.RepoInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.UpdateRepo(id, in); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "仓库不存在")
			return
		}
		httperr.Failure(c, "更新商店仓库失败", err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// RepoDelete 删除仓库源。
//
// @Summary 删除应用仓库
// @Description 按 ID 删除应用仓库
// @Tags store
// @Produce json
// @Param id path int true "仓库ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /store/repos/{id} [delete]
func (h *Handler) RepoDelete(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteRepo(id); err != nil {
		httperr.Failure(c, "删除商店仓库失败", err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// RepoSync 创建仓库源同步后台任务（不传 id 同步全部）。
//
// @Summary 同步应用仓库
// @Description 创建仓库同步后台任务并立即返回 task_id；前端轮询 /tasks/{id} 查看步骤、进度与日志，不再等待同步结束
// @Tags store
// @Produce json
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Router /store/repos/sync [post]
func (h *Handler) RepoSync(c *gin.Context) {
	id := idOfQuery(c, "id")
	taskID, err := h.svc.SyncRepoTasks(id)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, berrors.ErrNotFound):
		response.NotFound(c, "仓库不存在")
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.BadRequest(c, err.Error())
	default:
		_ = c.Error(err)
		httperr.Failure(c, "创建仓库同步任务失败", err)
	}
}
