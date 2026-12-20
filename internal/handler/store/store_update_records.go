// 应用更新记录查询：手动更新 / 自动更新 / runner-go 部署触发均写入 store_update_record。
package store

import (
	"github.com/gin-gonic/gin"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// UpdateRecords 应用更新记录列表。
//
// @Summary 应用更新记录
// @Description 分页查询应用更新记录（手动更新、自动更新与 runner-go 部署触发）
// @Tags store
// @Produce json
// @Param ident query string false "应用标识（精确匹配）"
// @Param trigger query string false "触发来源：manual / auto / batch / runner_deploy"
// @Param status query string false "状态：running / success / failed / canceled"
// @Param keyword query string false "应用标识或名称关键字"
// @Param page query int false "页码（默认 1）"
// @Param size query int false "每页条数（默认 20）"
// @Success 200 {object} response.Response "操作成功"
// @Router /store/updates [get]
func (h *Handler) UpdateRecords(c *gin.Context) {
	req := &storedata.UpdateRecordQuery{
		Ident:   c.Query("ident"),
		Trigger: c.Query("trigger"),
		Status:  c.Query("status"),
		Keyword: c.Query("keyword"),
		Page:    atoi(c, "page"),
		Size:    atoi(c, "size"),
	}
	req.Normalize()
	rows, total, err := h.svc.ListStoreUpdateRecords(req)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询应用更新记录失败", err)
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{
		Items: rows, Total: total, Page: req.Page, PageSize: req.Size,
	}))
}
