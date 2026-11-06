// 已安装应用导出离线安装包：预览 + 单文件组合包下载（打包可能耗时较长）。
package store

import (
	"errors"
	"net/url"
	"os"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/response"
)

// InstalledExportPreview 导出预览：应用信息、架构限定与组合包规范文件名。
//
// @Summary 已安装应用导出预览
// @Description 核对已安装应用能否导出为离线安装包，返回导出包限定的架构
// @Description （仅当前宿主机架构）、将打包的镜像清单与组合包规范文件名；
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

// InstalledExportPackage 下载导出的单文件离线安装组合包
// （gzip 压缩 tar，内含专用配置 app.toml 与主应用包）。
//
// @Summary 下载离线安装组合包
// @Description 打包单文件离线安装组合包（gopanel-<ident>-<version>-<arch>-offline.tar.gz）：
// @Description docker 应用为 docker save 打包本机实际运行镜像的归档 + 专用配置
// @Description （大镜像打包可能耗时数分钟）；binary 应用为工作目录重打包 + 专用配置
// @Description （排除变量文件；离线导入的应用直接复用原始安装包）。
// @Tags store
// @Produce application/gzip
// @Param id path int true "安装ID"
// @Success 200 {object} string "组合包 tar.gz 附件下载"
// @Failure 400 {object} response.Body "应用不可导出（镜像缺失 / 文件缺失等）"
// @Failure 404 {object} response.Body "安装记录不存在"
// @Router /store/installed/{id}/export/package [get]
func (h *Handler) InstalledExportPackage(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	pkg, err := h.svc.InstalledExportPackage(uint(id))
	if err != nil {
		exportErrorResponse(c, err, "打包离线安装组合包失败")
		return
	}
	// 组合包为临时文件，下载完成即删
	defer func() { _ = os.Remove(pkg.Path) }()
	contentDisposition(c, pkg.FileName)
	c.Header(`Content-Type`, `application/gzip`)
	c.Header(`Cache-Control`, `no-store`)
	c.File(pkg.Path)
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
