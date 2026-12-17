package container

import (
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	"cnb.cool/liuyi178/library/response"
	"github.com/gin-gonic/gin"
)

// LxcStorageGet 返回当前默认的 LXC 容器磁盘保存路径。
//
// @Summary LXC 默认存储配置
// @Description 返回当前默认的容器磁盘保存根目录（默认安装目录下 data/lxc/disk）
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_storage [get]
func (h *Handler) LxcStorageGet(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	response.Success(c, "操作成功", lxcapi.LXCStorageConfig())
}

type lxcRemoveImageRequest struct {
	ID string `json:"id"`
}
