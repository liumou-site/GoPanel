// file_archive.go 压缩与解压接口。
package file

import (
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"github.com/gin-gonic/gin"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
	"cnb.cool/liuyi178/library/response"
)

// Compress 压缩文件或目录。
//
// @Summary 压缩
// @Description 把若干路径压缩为归档文件（zip / tar / tar.gz / tar.bz2 / tar.xz）
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.CompressRequest true "源列表、目标目录、归档名与格式"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/compress [post]
func (h *Handler) Compress(c *gin.Context) {
	var req filedata.CompressRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: paths 与 name 不能为空")
		return
	}
	result, err := h.svc.Compress(filedata.CompressParams(req))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", result)
}

// Extract 解压归档文件。
//
// @Summary 解压
// @Description 解压归档文件到目标目录（target 为空时解压到归档同级同名目录）
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.ExtractRequest true "压缩包路径与目标目录"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/extract [post]
func (h *Handler) Extract(c *gin.Context) {
	var req filedata.ExtractRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: path 不能为空")
		return
	}
	result, err := h.svc.Extract(req.Path, req.Target)
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", result)
}
