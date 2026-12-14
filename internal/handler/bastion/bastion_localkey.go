// 本机私钥：列出面板所在机器 ~/.ssh 下可用的私钥，供新增主机时直接选用。
//
// 面向「本机已做好免密登录」的场景：用户不必再打开私钥文件复制粘贴，
// 在下拉里选一个文件名即可，面板读取后与粘贴私钥走同一条加密落库路径。
package bastion

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
)

// LocalKeys 列出本机私钥（不返回私钥内容）。
//
// @Summary 本机私钥列表
// @Description 扫描面板所在机器目标用户 ~/.ssh 目录，返回可用私钥（算法、SHA256 指纹、是否带口令、是否存在同名公钥），供新增受管主机时直接选用
// @Tags bastion
// @Produce json
// @Param user query string false "目标用户（默认面板进程所属用户，通常为 root）"
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/local-keys [get]
func (h *Handler) LocalKeys(c *gin.Context) {
	res, err := bastion.LocalKeyList(c.Query(`user`))
	if err != nil {
		response.ServerError(c, "读取本机私钥失败: "+bastionError(err))
		return
	}
	response.Success(c, "操作成功", res)
}
