// 镜像导入：接收 docker save 归档并流式载入 Docker 引擎。
package docker

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"
)

// maxImageArchiveBytes 镜像归档上传上限（2 GiB）。
const maxImageArchiveBytes = 2 << 30

// ImageImport 导入镜像归档（.tar / .tar.gz / .tgz / .tar.zst），
// 直接流式交给 Docker 引擎（等价 docker load），服务端不留存副本。
//
// @Summary 导入镜像
// @Description 上传镜像 tar 包并导入到 Docker
// @Tags docker
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/image_import [post]
func (h *Handler) ImageImport(c *gin.Context) {
	file, err := c.FormFile(`file`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请选择要导入的镜像归档文件")
		return
	}
	if file.Size > maxImageArchiveBytes {
		response.BadRequest(c, "镜像归档超过 2GiB 上限")
		return
	}
	src, err := file.Open()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取上传文件失败")
		return
	}
	defer func() { _ = src.Close() }()
	// 引擎侧解析镜像归档可能耗时（大镜像常见数分钟），单独放宽超时。
	ctx, cancel := dockersvc.ImportContext()
	defer cancel()
	result, err := h.svc.ImportImage(ctx, src, file.Filename)
	if err != nil {
		if errors.Is(err, dockersvc.ErrUnsupportedArchive) {
			response.BadRequest(c, "仅支持 .tar / .tar.gz / .tgz / .tar.zst 归档")
			return
		}
		response.Error(c, http.StatusInternalServerError, "导入镜像失败: "+err.Error())
		return
	}
	response.OK(c, result)
}
