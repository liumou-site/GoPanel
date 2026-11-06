// 离线安装应用：上传安装包（单文件组合包优先，兼容旧两文件），校验通过后复用既有安装向导。
package store

import (
	"errors"
	"io"
	"mime/multipart"
	"os"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/response"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// StoreOfflineUpload 上传并校验离线安装包（multipart/form-data）。
//
// 单文件组合包（推荐）：表单字段 package 为应用商店导出的组合包
// （gopanel-<ident>-<version>-<arch>-offline.tar.gz，内含专用配置 app.toml
// 与主应用包，≤ 2 GiB），服务端解包后走既有校验 / 登记 / 落盘链路；
// 兼容旧两文件上传：config（app.toml，≤ 1 MiB）+ archive（主应用包 ≤ 2 GiB）。
//
// 校验通过即登记应用记录并返回应用 ID（及镜像清单 / 警告），前端凭 ID 进入
// 既有安装向导；校验不通过返回 400（附加具体原因），不会登记任何记录。
//
// @Summary 上传离线安装包并校验
// @Description 上传单文件离线安装组合包（或旧版两文件），校验配置、架构与归档
// @Description 有效性，通过后登记应用记录并返回应用 ID（前端直接进入安装向导）；
// @Description 标识与既有应用 / 安装记录冲突时以警告放行（覆盖安装）。
// @Tags store
// @Accept multipart/form-data
// @Produce json
// @Param package formData file false "单文件离线安装组合包（-offline.tar.gz，内含配置与主应用包）"
// @Param config formData file false "旧版：专用配置文件（app.toml，与商店应用描述同规范）"
// @Param archive formData file false "旧版：主应用包（docker 镜像归档 tar / 二进制 .tar.gz）"
// @Success 200 {object} response.Body{data=storesvc.StoreOfflineUploadResult} "操作成功"
// @Failure 400 {object} response.Body "配置文件或主应用包校验失败"
// @Router /store/offline/upload [post]
func (h *Handler) StoreOfflineUpload(c *gin.Context) {
	// 单文件组合包优先（package 字段存在即按组合包处理）
	if pkgHdr, perr := c.FormFile(`package`); perr == nil {
		h.uploadOfflineBundle(c, pkgHdr)
		return
	}
	_, cfgErr := c.FormFile(`config`)
	_, arcErr := c.FormFile(`archive`)
	hasConfig, hasArchive := cfgErr == nil, arcErr == nil
	switch {
	case hasConfig && hasArchive:
		h.uploadOfflineLegacy(c)
	case hasConfig || hasArchive:
		response.BadRequest(c, "离线安装包不完整：请上传单文件组合包（gopanel-*-offline.tar.gz），或同时上传专用配置文件（app.toml）与主应用包")
	default:
		response.BadRequest(c, "请上传单文件离线安装组合包（gopanel-*-offline.tar.gz）")
	}
}

// uploadOfflineBundle 单文件组合包上传：流式落暂存后交服务层解包校验与登记
func (h *Handler) uploadOfflineBundle(c *gin.Context, pkgHdr *multipart.FileHeader) {
	if pkgHdr.Size > storesvc.StoreOfflineMaxArchiveBytes {
		response.BadRequest(c, "离线安装组合包超过 2 GiB 上限")
		return
	}
	// 大文件先流式落暂存目录（不占内存），再交给服务层解包与校验
	tmpPath, err := h.stageOfflineArchive(pkgHdr)
	if err != nil {
		response.ServerError(c, "保存离线安装组合包失败: "+err.Error())
		return
	}
	defer func() { _ = os.Remove(tmpPath) }()
	result, uerr := h.svc.OfflineUploadBundle(tmpPath, pkgHdr.Filename)
	if uerr != nil {
		respondOfflineError(c, uerr, "导入离线安装组合包失败")
		return
	}
	response.OK(c, result)
}

// uploadOfflineLegacy 旧两文件上传（config + archive），兼容存量离线包
func (h *Handler) uploadOfflineLegacy(c *gin.Context) {
	configHdr, err := c.FormFile(`config`)
	if err != nil {
		response.BadRequest(c, "请上传专用配置文件（app.toml）")
		return
	}
	if configHdr.Size > storesvc.StoreOfflineMaxConfigBytes {
		response.BadRequest(c, "专用配置文件超过 1 MiB 上限")
		return
	}
	configSrc, err := configHdr.Open()
	if err != nil {
		response.ServerError(c, "读取配置文件失败")
		return
	}
	configData, readErr := io.ReadAll(configSrc)
	_ = configSrc.Close()
	if readErr != nil {
		response.ServerError(c, "读取配置文件失败: "+readErr.Error())
		return
	}

	archiveHdr, err := c.FormFile(`archive`)
	if err != nil {
		response.BadRequest(c, "请上传主应用包（docker 镜像归档 tar 或二进制 .tar.gz 压缩包）")
		return
	}
	if archiveHdr.Size > storesvc.StoreOfflineMaxArchiveBytes {
		response.BadRequest(c, "主应用包超过 2 GiB 上限")
		return
	}
	// 大文件先流式落暂存目录（不占内存），再交给服务层校验与归档
	tmpPath, err := h.stageOfflineArchive(archiveHdr)
	if err != nil {
		response.ServerError(c, "保存主应用包失败: "+err.Error())
		return
	}
	defer func() { _ = os.Remove(tmpPath) }()

	result, uerr := h.svc.OfflineUpload(configData, tmpPath, archiveHdr.Filename)
	if uerr != nil {
		respondOfflineError(c, uerr, "上传离线安装包失败")
		return
	}
	response.OK(c, result)
}

// respondOfflineError 离线上传的统一错误响应：参数类错误转 400，其余 500
func respondOfflineError(c *gin.Context, err error, fallback string) {
	if errors.Is(err, berrors.ErrInvalidInput) {
		response.BadRequest(c, err.Error())
		return
	}
	response.ServerError(c, fallback+": "+err.Error())
}

// stageOfflineArchive 把上传的安装包流式写入暂存目录，返回临时文件绝对路径。
func (h *Handler) stageOfflineArchive(header *multipart.FileHeader) (string, error) {
	src, err := header.Open()
	if err != nil {
		return ``, err
	}
	defer func() { _ = src.Close() }()
	staging := h.svc.OfflineStaging()
	if err := os.MkdirAll(staging, 0o750); err != nil {
		return ``, err
	}
	tmp, err := os.CreateTemp(staging, `upload-*.pkg`)
	if err != nil {
		return ``, err
	}
	tmpPath := tmp.Name()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return ``, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return ``, err
	}
	return tmpPath, nil
}

// StoreOfflineApps 列出已导入的离线应用（复用应用视图，供「离线安装」标签页展示）。
//
// @Summary 离线安装应用列表
// @Description 列出通过离线安装包导入的应用（含安装状态），供重复安装 / 升级
// @Tags store
// @Produce json
// @Success 200 {object} response.Body{data=[]storesvc.StoreAppView} "操作成功"
// @Router /store/offline/apps [get]
func (h *Handler) StoreOfflineApps(c *gin.Context) {
	views, err := h.svc.OfflineApps()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取离线应用列表失败")
		return
	}
	response.OK(c, views)
}

// StoreOfflineAppDelete 删除离线导入的应用（应用记录 + 归档目录）。
//
// @Summary 删除离线导入应用
// @Description 删除离线导入的应用记录与归档目录；已安装（或安装任务进行中）的
// @Description 应用须先卸载，非离线导入的商店应用不在本接口管理范围。
// @Tags store
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "应用已安装或非离线导入应用"
// @Failure 404 {object} response.Body "应用不存在"
// @Router /store/offline/apps/{id} [delete]
func (h *Handler) StoreOfflineAppDelete(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.OfflineAppDelete(uint(id)); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "离线应用不存在")
			return
		}
		if errors.Is(err, berrors.ErrInvalidInput) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "删除离线应用失败: "+err.Error())
		return
	}
	response.OK(c, nil)
}
