// file_transfer.go 文件上传 / 下载（流式 IO，与其它接口分离）。
//
// 下载走 gin 的 c.FileAttachment：由 net/http 负责 Range、Content-Length 与
// Content-Disposition，避免手工拼响应头。
package file

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	filesvc "cnb.cool/liumou178/GoPanel/internal/service/file"
	"cnb.cool/liuyi178/library/response"
)

// Upload 上传文件（支持分片追加：chunk_index>0 时以追加模式写入同名文件）。
//
// @Summary 上传文件
// @Description 保存上传内容到目标目录；分片上传时后续分片用 append=1 追加
// @Tags file
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "文件内容"
// @Param dir formData string false "目标目录（相对根目录）"
// @Param name formData string false "文件名（默认取上传文件名）"
// @Param overwrite formData bool false "是否覆盖同名文件"
// @Param append formData bool false "是否追加写入（分片续传）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/upload [post]
func (h *Handler) Upload(c *gin.Context) {
	header, err := c.FormFile(`file`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请选择要上传的文件")
		return
	}
	name := textValue(c, `name`)
	if strings.Compare(name, ``) == 0 {
		name = filepath.Base(header.Filename)
	}
	reader, err := header.Open()
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	defer func() { _ = reader.Close() }()
	rel, err := h.svc.Upload(filesvc.UploadParams{
		Dir:       c.PostForm(`dir`),
		Name:      name,
		Reader:    reader,
		Size:      header.Size,
		Overwrite: boolForm(c, `overwrite`),
		Append:    boolForm(c, `append`),
		Ctx:       c.Request.Context(),
	})
	if err != nil {
		// 病毒扫描拒绝属于「请求内容不可接受」，不是服务端故障：带业务错误码的
		// 一律按 4xx 回，前端才能把签名 / 上限提示原样展示给用户。
		var coded *berrors.Error
		if errors.As(err, &coded) {
			_ = c.Error(errors.New(coded.Detail()))
			switch coded.Code {
			case berrors.CodeVirusUploadOversize:
				response.ErrorResponse(c, 413, coded.Error())
			default:
				response.BadRequest(c, coded.Error())
			}
			return
		}
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", filedata.FileSavedResponse{Path: rel, Name: name})
}

// boolForm 解析表单布尔字段（1/true/yes/on 均为真）。
func boolForm(c *gin.Context, key string) bool {
	switch strings.ToLower(textValue(c, key)) {
	case `1`, `true`, `yes`, `on`:
		return true
	default:
		return false
	}
}

// Download 下载单个文件。
//
// @Summary 下载文件
// @Description 以附件方式下载指定文件
// @Tags file
// @Produce application/octet-stream
// @Param path query string true "相对文件路径"
// @Success 200 {file} binary "文件内容"
// @Router /manager/file/download [get]
func (h *Handler) Download(c *gin.Context) {
	rel := c.Query(`path`)
	if strings.Compare(rel, ``) == 0 {
		response.BadRequest(c, "path 参数不能为空")
		return
	}
	abs, err := h.svc.ResolveFile(rel)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.FileAttachment(abs, filepath.Base(abs))
}

// DownloadArchive 把多个路径（文件或目录）打包成 ZIP 直接下载。
// 递归打包在 service 层（file.WriteArchive），本方法只做参数解析、
// 响应头与流对接。
//
// @Summary 打包下载
// @Description 将选中的文件与目录打包为 ZIP 流式下载（目录递归）
// @Tags file
// @Produce application/zip
// @Param paths query string true "相对路径列表，逗号分隔"
// @Success 200 {file} binary "ZIP 内容"
// @Router /manager/file/archive [get]
func (h *Handler) DownloadArchive(c *gin.Context) {
	paths := splitPaths(c.Query(`paths`))
	if len(paths) == 0 {
		response.BadRequest(c, "paths 参数不能为空")
		return
	}
	items, err := h.svc.ResolveMany(paths)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	name := `gopanel-files.zip`
	c.Header(`Content-Type`, `application/zip`)
	c.Header(`Content-Disposition`, contentDisposition(name))
	c.Status(200)
	if err := h.svc.WriteArchive(c.Writer, items); err != nil {
		// 响应头已发出，只能记录并终止；客户端侧表现为下载提前结束
		_ = c.Error(err)
		response.ServerError(c, "打包下载失败")
	}
}

// splitPaths 拆分逗号分隔的路径列表（去空去重）。
func splitPaths(raw string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, item := range strings.Split(raw, `,`) {
		trimmed := strings.TrimSpace(item)
		if strings.Compare(trimmed, ``) == 0 || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

// contentDisposition 生成兼容中文文件名的响应头（RFC 5987）。
func contentDisposition(name string) string {
	escaped := url.PathEscape(name)
	return `attachment; filename="` + escaped + `"; filename*=UTF-8''` + escaped
}
