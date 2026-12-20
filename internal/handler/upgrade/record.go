// record.go 升级记录查询路由（/upgrade/records）。
//
// 只读接口：升级记录由升级动作（下载 / 应用 / 回滚 / 看门狗回滚）自动写入，
// 不提供新增 / 修改 / 删除 —— 审计记录一旦可被改写就失去意义。
package upgrade

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// Records 升级记录分页列表。
//
// @Summary 升级记录列表
// @Description 分页返回升级记录（下载升级包 / 应用升级 / 回滚 / 看门狗自动回滚），按时间倒序，支持按更新通道、动作、来源过滤
// @Tags upgrade
// @Produce json
// @Param page query int false "页码（默认 1）"
// @Param size query int false "每页条数（默认 10，上限 100）"
// @Param channel query string false "更新通道 stable/dev"
// @Param action query string false "动作 download/apply/rollback/watch_rollback"
// @Param source query string false "来源 manual/auto/cli/node/watchdog"
// @Success 200 {object} response.Response{data=upgradedata.UpgradeRecordListResult} "操作成功"
// @Router /upgrade/records [get]
func (h *Handler) Records(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query(`page`))
	size, _ := strconv.Atoi(c.Query(`size`))
	params := &upgradedata.UpgradeRecordListParams{
		Page:    page,
		Size:    size,
		Channel: strings.TrimSpace(c.Query(`channel`)),
		Action:  strings.TrimSpace(c.Query(`action`)),
		Source:  strings.TrimSpace(c.Query(`source`)),
	}
	res, err := h.svc.Records(params)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询升级记录失败", err)
		return
	}
	response.Success(c, "操作成功", res)
}
