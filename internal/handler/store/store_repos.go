// 应用商店仓库源：列表 / 新增 / 编辑 / 删除 / 同步。
package store

import (
	"errors"

	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	storesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/store"
)

// RepoIndex 仓库源列表。
//
// @Summary 应用仓库列表
// @Description 返回已配置的应用仓库（store repo）列表
// @Tags store
// @Produce json
// @Success 200 {object} response.Body{data=[]storedata.RepoView} "操作成功"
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
		response.ServerError(c, "查询商店仓库失败")
		return
	}
	response.List(c, &response.ListParams{List: rows, Total: total, Page: req.Page, Size: req.Size})
}

// RepoAdd 新增仓库源。
//
// @Summary 新增应用仓库
// @Description 新增应用仓库（应用市场索引来源）
// @Tags store
// @Produce json
// @Success 200 {object} response.Body "操作成功"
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
		response.OK(c, storedata.RepoCreateResult{})
	case errors.Is(err, berrors.ErrInvalidInput):
		// 服务层包装了具体原因（仓库地址为空 / 唯一 KEY 不合法），直接透出
		response.BadRequest(c, err.Error())
	case errors.Is(err, berrors.ErrConflict):
		response.BadRequest(c, "仓库已存在（名称或唯一 KEY 冲突）")
	default:
		response.ServerError(c, "新增商店仓库失败")
	}
}

// RepoEdit 编辑仓库源。
//
// @Summary 编辑应用仓库
// @Description 按 ID 更新应用仓库
// @Tags store
// @Produce json
// @Param id path int true "仓库ID"
// @Success 200 {object} response.Body "操作成功"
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
		response.ServerError(c, "更新商店仓库失败")
		return
	}
	response.OK(c, nil)
}

// RepoDelete 删除仓库源。
//
// @Summary 删除应用仓库
// @Description 按 ID 删除应用仓库
// @Tags store
// @Produce json
// @Param id path int true "仓库ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /store/repos/{id} [delete]
func (h *Handler) RepoDelete(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteRepo(id); err != nil {
		response.ServerError(c, "删除商店仓库失败")
		return
	}
	response.OK(c, nil)
}

// RepoSync 同步仓库源（不传 id 同步全部）。
//
// @Summary 同步应用仓库
// @Description 从远端拉取并同步仓库内应用清单
// @Tags store
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /store/repos/sync [post]
func (h *Handler) RepoSync(c *gin.Context) {
	id := idOfQuery(c, "id")
	if id > 0 {
		repo, err := h.svc.ListReposByID(id)
		if err != nil {
			response.NotFound(c, "仓库不存在")
			return
		}
		count, err := h.svc.SyncRepo(repo)
		if err != nil {
			response.Error(c, 502, "同步失败: "+err.Error())
			return
		}
		response.OK(c, storesvc.StoreSyncResult{Apps: count})
		return
	}
	total, err := h.svc.SyncAll()
	if err != nil {
		response.Error(c, 502, "同步失败: "+err.Error())
		return
	}
	response.OK(c, storesvc.StoreSyncResult{Apps: total})
}
