// 已安装应用导出离线安装包：预览 / 专用配置文件下载 / 主应用包下载。
package store

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/response"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// InstalledExportPreview 导出预览：应用信息、架构限定与两份文件的规范文件名。
//
// @Summary 已安装应用导出预览
// @Description 核对已安装应用能否导出为离线安装包，返回导出包限定的架构
// @Description （仅当前宿主机架构）、将打包的镜像清单与两份文件的规范文件名；
// @Description problems 非空时表示不可导出（原因在 problems 中逐条给出）。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Success 200 {object} response.Body{data=storesvc.StoreExportPreview} "操作成功"
// @Failure 404 {object} response.Body "安装记录不存在"
// @Router /store/installed/{id}/export/preview [get]
func (h *Handler) InstalledExportPreview(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	preview, err := h.svc.InstalledExportPreview(uint(id))
	if err != nil {
		exportErrorResponse(c, err, "读取导出预览失败")
		return
	}
	response.OK(c, preview)
}

// InstalledExportConfig 下载导出的专用配置文件（app.toml）。
//
// @Summary 下载离线安装专用配置文件
// @Description 由应用描述改写生成：架构仅保留当前宿主机架构（导出包不可跨架构
// @Description 安装）、部署类型固化为安装时所选类型、版本取实际安装版本；
// @Description 渠道镜像与镜像相关参数固化为本机安装时的实际值。
// @Tags store
// @Produce octet-stream
// @Param id path int true "安装ID"
// @Success 200 {object} string "app.toml 附件下载"
// @Failure 400 {object} response.Body "应用不可导出（缺少描述 / 编排等）"
// @Failure 404 {object} response.Body "安装记录不存在"
// @Router /store/installed/{id}/export/config [get]
func (h *Handler) InstalledExportConfig(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	preview, data, err := h.exportPreviewChecked(c, uint(id))
	if err != nil {
		return // 响应已写出
	}
	contentDisposition(c, preview.ConfigName)
	c.Data(200, `application/octet-stream`, data)
}

// InstalledExportArchive 下载导出的主应用包（docker 镜像归档 / binary 应用包）。
//
// @Summary 下载离线安装主应用包
// @Description docker 应用为 docker save 打包本机实际运行镜像的 .tar.gz 归档
// @Description （大镜像打包可能耗时数分钟）；binary 应用为工作目录重打包的
// @Description .tar.gz（排除变量文件；离线导入的应用直接复用原始安装包）。
// @Tags store
// @Produce application/gzip
// @Param id path int true "安装ID"
// @Success 200 {object} string "tar.gz 附件下载"
// @Failure 400 {object} response.Body "应用不可导出（镜像缺失 / 文件缺失等）"
// @Failure 404 {object} response.Body "安装记录不存在"
// @Router /store/installed/{id}/export/archive [get]
func (h *Handler) InstalledExportArchive(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	preview, err := h.svc.InstalledExportPreview(uint(id))
	if err != nil {
		exportErrorResponse(c, err, "读取导出预览失败")
		return
	}
	if len(preview.Problems) > 0 {
		detail := strings.Join(preview.Problems, "；")
		response.BadRequest(c, "该应用当前无法导出："+detail)
		return
	}
	archive, aerr := h.svc.InstalledExportArchive(uint(id))
	if aerr != nil {
		exportErrorResponse(c, aerr, "打包主应用包失败")
		return
	}
	// 临时生成的归档下载后即删；离线导入应用复用的原包必须保留（重新安装仍需）
	if archive.Remove {
		defer func() { _ = os.Remove(archive.Path) }()
	}
	contentDisposition(c, preview.ArchiveName)
	c.Header(`Content-Type`, `application/gzip`)
	c.Header(`Cache-Control`, `no-store`)
	c.File(archive.Path)
}

// exportPreviewChecked 读取导出预览并生成配置文件内容（下载接口共用）。
// 预览报告不可导出（problems 非空）时拒绝并逐条返回原因。
func (h *Handler) exportPreviewChecked(c *gin.Context, id uint) (*storesvc.StoreExportPreview, []byte, error) {
	preview, err := h.svc.InstalledExportPreview(id)
	if err != nil {
		exportErrorResponse(c, err, "读取导出预览失败")
		return nil, nil, err
	}
	if len(preview.Problems) > 0 {
		detail := strings.Join(preview.Problems, "；")
		response.BadRequest(c, "该应用当前无法导出："+detail)
		return nil, nil, fmt.Errorf("%w: %s", berrors.ErrInvalidInput, detail)
	}
	data, err := h.svc.InstalledExportConfig(id)
	if err != nil {
		exportErrorResponse(c, err, "生成配置文件失败")
		return nil, nil, err
	}
	return preview, data, nil
}

// exportErrorResponse 导出接口的统一错误响应：404（记录不存在）/ 400（不可导出）/ 500
func exportErrorResponse(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, berrors.ErrNotFound):
		response.NotFound(c, "安装记录不存在")
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, fallback+": "+err.Error())
	}
}

// contentDisposition 附件下载响应头（文件名全部为安全 ASCII 字符，
// filename* 兜底非 ASCII 场景，与 docker 导出口径一致）
func contentDisposition(c *gin.Context, filename string) {
	c.Header(`Content-Disposition`,
		`attachment; filename="`+filename+`"; filename*=UTF-8''`+url.PathEscape(filename))
}
