// Package container 提供 LXC 专属镜像与容器创建接口。
//
// 这些接口不伪装成 Docker 语义：标准 LXC 没有镜像仓库，镜像缓存布局与
// 容器创建参数都由 lxcapi 直接处理。镜像与镜像源接口只依赖宿主机 LXC 是否
// 安装，与当前执行引擎无关；从镜像创建容器仍要求当前引擎为 LXC。
package container

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/response"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// maxLXCImageArchiveBytes 本地 LXC rootfs 归档上传上限（2 GiB）。
const maxLXCImageArchiveBytes = 2 << 30

// registerLXCRoutes 注册 LXC 镜像源、镜像拉取/上传、从镜像创建容器接口。
func (h *Handler) registerLXCRoutes(g *gin.RouterGroup) {
	g.GET(`lxc_mirror`, h.LxcMirrorGet)
	g.PUT(`lxc_mirror`, h.LxcMirrorSave)
	g.POST(`lxc_mirror_check`, h.LxcMirrorCheck)
	g.GET(`lxc_images`, h.LxcImages)
	g.POST(`lxc_image_pull`, h.LxcImagePull)
	g.POST(`lxc_image_import`, h.LxcImageImport)
	g.POST(`lxc_image_remove`, h.LxcImageRemove)
	g.POST(`lxc_container_create`, h.LxcContainerCreate)
}

// requireLXC 仅允许当前引擎为 LXC 时调用会改变运行状态的 LXC 接口。
func requireLXC(c *gin.Context) bool {
	_, kind, err := containersvc.ResolveEndpoint()
	if err == nil && kind == settingsdata.KindLXC {
		return true
	}
	response.BadRequest(c, `当前容器引擎不是 LXC，LXC 容器接口不可用`)
	return false
}

// requireLXCImages LXC 镜像缓存属于宿主机，不依赖当前执行引擎；
// 只要宿主机安装了 LXC 就允许管理镜像，便于 Docker 模式下预览 LXC 镜像。
func requireLXCImages(c *gin.Context) bool {
	if lxcapi.Available() {
		return true
	}
	response.BadRequest(c, `宿主机未安装 LXC，LXC 镜像接口不可用`)
	return false
}

// LxcMirrorGet 读取 LXC 镜像源与预置高校镜像站。
//
// @Summary LXC 镜像源
// @Description 返回当前 LXC 镜像站、默认值及国内高校预置列表
// @Tags container
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_mirror [get]
func (h *Handler) LxcMirrorGet(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	response.OK(c, containersettings.LXCMirrorGet())
}

// LxcMirrorSave 保存 LXC 镜像源。
//
// @Summary 保存 LXC 镜像源
// @Description 归一化并保存 LXC download 模板使用的镜像站地址
// @Tags container
// @Accept json
// @Produce json
// @Param body body settingsdata.SaveLXCMirrorRequest true "镜像源"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_mirror [put]
func (h *Handler) LxcMirrorSave(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	var req settingsdata.SaveLXCMirrorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `请求体非法: `+err.Error())
		return
	}
	cfg, err := containersettings.LXCMirrorSave(req.Mirror)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, cfg)
}

// LxcMirrorCheck 检测 LXC 镜像站是否可达。
//
// @Summary 检测 LXC 镜像站
// @Description 拉取 index-system 验证镜像站可用性并统计镜像数量
// @Tags container
// @Accept json
// @Produce json
// @Param body body settingsdata.SaveLXCMirrorRequest true "镜像源"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_mirror_check [post]
func (h *Handler) LxcMirrorCheck(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	var req settingsdata.SaveLXCMirrorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `请求体非法: `+err.Error())
		return
	}
	response.OK(c, containersettings.CheckLXCMirror(c.Request.Context(), req.Mirror))
}

// LxcImages 列出 LXC 缓存镜像、面板上传镜像与宿主机本地模板文件。
//
// @Summary LXC 镜像列表
// @Description 返回 download 缓存、面板上传目录 local/<name>、PVE 模板缓存 /var/lib/vz/template/cache 与 GOPANEL_LXC_IMAGE_DIRS 中的裸归档模板
// @Tags container
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_images [get]
func (h *Handler) LxcImages(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	items, err := lxcapi.ListImages()
	if err != nil {
		response.ServerError(c, `读取 LXC 镜像失败: `+err.Error())
		return
	}
	response.OK(c, items)
}

// LxcImagePull 从镜像站拉取 LXC 镜像到本地缓存。
//
// @Summary 拉取 LXC 镜像
// @Description 下载 rootfs 与元数据到 /var/cache/lxc/download，不创建容器
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.PullImageOptions true "镜像参数"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_image_pull [post]
func (h *Handler) LxcImagePull(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	var req lxcapi.PullImageOptions
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `请求体非法: `+err.Error())
		return
	}
	if strings.TrimSpace(req.Mirror) == `` {
		req.Mirror = containersettings.LXCMirrorGet().Mirror
	}
	item, err := lxcapi.PullImage(c.Request.Context(), req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, item)
}

// LxcImageImport 上传本地 rootfs 归档作为 LXC 镜像。
//
// @Summary 上传 LXC 本地镜像
// @Description 上传 tar / tar.gz / tgz / tar.xz / tar.zst rootfs 归档，保存为 local/<name>
// @Tags container
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "rootfs 归档"
// @Param name formData string false "镜像名（默认取文件名）"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_image_import [post]
func (h *Handler) LxcImageImport(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	file, err := c.FormFile(`file`)
	if err != nil {
		response.BadRequest(c, `请选择要上传的 rootfs 归档`)
		return
	}
	if file.Size > maxLXCImageArchiveBytes {
		response.BadRequest(c, `镜像归档超过 2GiB 上限`)
		return
	}
	name := strings.TrimSpace(c.PostForm(`name`))
	if name == `` {
		name = strings.TrimSuffix(file.Filename, filepath.Ext(file.Filename))
	}
	src, err := file.Open()
	if err != nil {
		response.ServerError(c, `读取上传文件失败`)
		return
	}
	defer func() { _ = src.Close() }()
	tmp, err := os.CreateTemp(``, `gopanel-lxc-image-*`)
	if err != nil {
		response.ServerError(c, `创建临时文件失败: `+err.Error())
		return
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err = io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		response.ServerError(c, `保存上传文件失败: `+err.Error())
		return
	}
	_ = tmp.Close()
	item, err := lxcapi.ImportLocalImage(lxcapi.ImportImageOptions{
		TempPath: tmpPath, Name: name, OriginalName: file.Filename,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, item)
}

// LxcImageRemove 删除 LXC 远程缓存镜像、面板上传镜像或宿主机本地模板文件。
//
// @Summary 删除 LXC 镜像
// @Description 远程镜像删除缓存目录；面板上传镜像删除 local/<name>；PVE / 自定义目录中的模板删除对应宿主机归档文件
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcRemoveImageRequest true "镜像 ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_image_remove [post]
func (h *Handler) LxcImageRemove(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	var req lxcRemoveImageRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ID) == `` {
		response.BadRequest(c, `镜像 ID 不能为空`)
		return
	}
	if err := lxcapi.RemoveImage(req.ID); err != nil {
		response.ServerError(c, `删除 LXC 镜像失败: `+err.Error())
		return
	}
	response.OK(c, gin.H{`id`: req.ID})
}

// LxcContainerCreate 从缓存镜像或本地镜像创建 LXC 容器。
//
// @Summary 创建 LXC 容器
// @Description remote 镜像使用 download 模板（优先命中缓存）；local 镜像解包上传的 rootfs
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.CreateContainerOptions true "创建参数"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/lxc_container_create [post]
func (h *Handler) LxcContainerCreate(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var req lxcapi.CreateContainerOptions
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `请求体非法: `+err.Error())
		return
	}
	if strings.TrimSpace(req.Mirror) == `` {
		req.Mirror = containersettings.LXCMirrorGet().Mirror
	}
	result, err := lxcapi.CreateContainer(c.Request.Context(), req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, result)
}

type lxcRemoveImageRequest struct {
	ID string `json:"id"`
}
