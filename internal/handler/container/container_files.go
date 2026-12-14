// container_files.go 容器文件浏览 / 下载 / 上传路由。
package container

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
)

// maxContainerUploadBytes multipart 请求体上限（含表单项开销）。
const maxContainerUploadBytes int64 = 260 << 20

// ContainerFiles 列出容器内目录。
//
// @Summary 列出容器目录
// @Description 通过 Engine archive 接口读取目录条目；停止的容器同样可浏览
// @Tags container
// @Produce json
// @Param id query string true "容器 ID 或名称"
// @Param path query string false "容器内目录路径，默认 /"
// @Param endpoint query string false "目标引擎端点；留空为默认引擎"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "路径非法或引擎不支持"
// @Router /manager/container/container_files [get]
func (h *Handler) ContainerFiles(c *gin.Context) {
	id := strings.TrimSpace(c.Query(`id`))
	if id == `` {
		response.BadRequest(c, `容器 ID 不能为空`)
		return
	}
	list, err := h.svc.ListContainerFiles(id, c.Query(`path`), c.Query(`endpoint`))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", list)
}

// ContainerFileDownload 下载容器内单个文件。
//
// @Summary 下载容器文件
// @Description 流式返回容器内文件内容；目录需先进入目录选择文件
// @Tags container
// @Produce application/octet-stream
// @Param id query string true "容器 ID 或名称"
// @Param path query string true "容器内文件绝对路径"
// @Param endpoint query string false "目标引擎端点"
// @Success 200 {file} file "文件内容"
// @Failure 400 {object} response.Response "路径非法、目录或超过大小上限"
// @Router /manager/container/container_file_download [get]
func (h *Handler) ContainerFileDownload(c *gin.Context) {
	id := strings.TrimSpace(c.Query(`id`))
	if id == `` {
		response.BadRequest(c, `容器 ID 不能为空`)
		return
	}
	file, err := h.svc.OpenContainerFile(id, c.Query(`path`), c.Query(`endpoint`))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	defer func() { _ = file.Reader.Close() }()
	name := strings.ReplaceAll(file.Name, `"`, ``)
	c.Header(`Content-Disposition`, `attachment; filename="`+name+`"`)
	c.Header(`Content-Type`, `application/octet-stream`)
	c.Header(`Content-Length`, strconv.FormatInt(file.Size, 10))
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, file.Reader)
}

// ContainerFileUpload 上传文件到容器内目录。
//
// @Summary 上传容器文件
// @Description multipart 上传单个文件到容器内目录，单文件上限 256MiB
// @Tags container
// @Accept multipart/form-data
// @Produce json
// @Param id formData string true "容器 ID 或名称"
// @Param path formData string true "容器内目标目录"
// @Param endpoint formData string false "目标引擎端点"
// @Param file formData file true "文件内容"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "文件过大、目录不可写或引擎不支持"
// @Router /manager/container/container_file_upload [post]
func (h *Handler) ContainerFileUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxContainerUploadBytes)
	id := strings.TrimSpace(c.PostForm(`id`))
	if id == `` {
		response.BadRequest(c, `容器 ID 不能为空`)
		return
	}
	header, err := c.FormFile(`file`)
	if err != nil {
		response.BadRequest(c, `请选择要上传的文件: `+err.Error())
		return
	}
	f, err := header.Open()
	if err != nil {
		response.BadRequest(c, `读取上传文件失败: `+err.Error())
		return
	}
	defer func() { _ = f.Close() }()
	err = h.svc.UploadContainerFile(containerdata.ContainerFileUploadParams{
		ContainerID: id,
		TargetDir:   c.PostForm(`path`),
		Filename:    header.Filename,
		Content:     f,
		Size:        header.Size,
		Endpoint:    c.PostForm(`endpoint`),
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}
