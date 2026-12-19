// repos.go 仓库收藏 / Fork / 提交次数指标查询接口（CNB / GitHub）。
package statistics

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// Repos 仓库收藏 / Fork / 提交次数指标与趋势（CNB / GitHub）。
//
// @Summary 仓库收藏、Fork 与提交次数
// @Description 返回 CNB 与 GitHub 仓库的收藏（Star）/ Fork / 默认分支提交次数当前数量及最近 N 天收藏与 Fork 趋势（按日快照）
// @Tags statistics
// @Produce json
// @Param days query int false "天数（默认 30，上限 100）"
// @Success 200 {object} response.Response "操作成功"
// @Router /statistics/repos [get]
func (h *Handler) Repos(c *gin.Context) {
	data, err := h.svc.RepoStats(queryInt(c, `days`))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, msgServiceUnavailable)
		return
	}
	response.Success(c, "操作成功", data)
}
