// Package container 提供 LXC 专属镜像与容器创建接口。
//
// 这些接口不伪装成 Docker 语义：标准 LXC 没有镜像仓库，镜像缓存布局与
// 容器创建参数都由 lxcapi 直接处理。镜像与镜像源接口只依赖宿主机 LXC 是否
// 安装，与当前执行引擎无关；从镜像创建容器仍要求当前引擎为 LXC。
package container

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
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
	g.GET(`lxc_image_index`, h.LxcImageIndex)
	g.POST(`lxc_image_index_sync`, h.LxcImageIndexSync)
	g.POST(`lxc_container_preflight`, h.LxcContainerPreflight)
	g.POST(`lxc_container_create`, h.LxcContainerCreate)
	g.GET(`lxc_network`, h.LxcNetworkInspect)
	g.POST(`lxc_network`, h.LxcNetworkEnsure)
	g.GET(`lxc_container_disk`, h.LxcContainerDisk)
	g.POST(`lxc_container_disk_resize`, h.LxcContainerDiskResize)
	g.GET(`lxc_disks`, h.LxcContainerDisks)
	g.POST(`lxc_disk_create`, h.LxcDiskCreate)
	g.POST(`lxc_disk_attach`, h.LxcDiskAttach)
	g.POST(`lxc_disk_detach`, h.LxcDiskDetach)
	g.POST(`lxc_disk_remove`, h.LxcDiskRemove)
	g.GET(`lxc_container_resource`, h.LxcContainerResource)
	g.POST(`lxc_container_resource_update`, h.LxcContainerResourceUpdate)
	g.GET(`lxc_container_startup`, h.LxcContainerStartup)
	g.POST(`lxc_container_startup_update`, h.LxcContainerStartupUpdate)
	g.GET(`lxc_container_binds`, h.LxcContainerBinds)
	g.POST(`lxc_container_bind_preview`, h.LxcContainerBindPreview)
	g.POST(`lxc_container_bind_add`, h.LxcContainerBindAdd)
	g.POST(`lxc_container_bind_remove`, h.LxcContainerBindRemove)
	g.GET(`lxc_bind_groups`, h.LxcBindGroups)
	g.POST(`lxc_bind_group_save`, h.LxcBindGroupSave)
	g.POST(`lxc_bind_group_remove`, h.LxcBindGroupRemove)
	g.POST(`lxc_bind_group_apply_preview`, h.LxcBindGroupApplyPreview)
	g.POST(`lxc_bind_group_apply`, h.LxcBindGroupApply)
	g.POST(`lxc_container_template`, h.LxcContainerTemplate)
	g.POST(`lxc_container_clone`, h.LxcContainerClone)
	g.POST(`lxc_container_export`, h.LxcContainerExport)
}

// requireLXC 仅允许当前引擎为 LXC 时调用会改变运行状态的 LXC 接口。
func requireLXC(c *gin.Context) bool {
	_, kind, err := containersvc.ResolveEndpoint()
	if err == nil && strings.EqualFold(kind, settingsdata.KindLXC) {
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
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_mirror [get]
func (h *Handler) LxcMirrorGet(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	response.Success(c, "操作成功", containersettings.LXCMirrorGet())
}

// LxcMirrorSave 保存 LXC 镜像源。
//
// @Summary 保存 LXC 镜像源
// @Description 归一化并保存 LXC download 模板使用的镜像站地址
// @Tags container
// @Accept json
// @Produce json
// @Param body body settingsdata.SaveLXCMirrorRequest true "镜像源"
// @Success 200 {object} response.Response "操作成功"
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
	response.Success(c, "操作成功", cfg)
}

// LxcMirrorCheck 检测 LXC 镜像站是否可达。
//
// @Summary 检测 LXC 镜像站
// @Description 拉取 index-system 验证镜像站可用性并统计镜像数量
// @Tags container
// @Accept json
// @Produce json
// @Param body body settingsdata.SaveLXCMirrorRequest true "镜像源"
// @Success 200 {object} response.Response "操作成功"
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
	response.Success(c, "操作成功", containersettings.CheckLXCMirror(c.Request.Context(), req.Mirror))
}

// LxcImages 列出 LXC 缓存镜像、面板上传镜像与宿主机本地模板文件。
//
// @Summary LXC 镜像列表
// @Description 默认读取启动时后台扫描的镜像缓存；refresh=1 时重新扫描 /opt/gopanel/data/lxc/images、面板上传目录 local/<name>、PVE 模板缓存 /var/lib/vz/template/cache 与 GOPANEL_LXC_IMAGE_DIRS 中的裸归档模板
// @Tags container
// @Produce json
// @Param refresh query bool false "true=强制重新扫描本地镜像目录"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_images [get]
func (h *Handler) LxcImages(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	refresh := strings.Compare(c.Query(`refresh`), `1`) == 0 || strings.Compare(c.Query(`refresh`), `true`) == 0
	var items []lxcapi.ImageEntry
	var err error
	if refresh {
		items, err = lxcapi.RefreshImages()
	} else {
		items, err = lxcapi.ListImages()
	}
	if err != nil {
		response.ServerError(c, `读取 LXC 镜像失败: `+err.Error())
		return
	}
	response.Success(c, "操作成功", items)
}

// LxcImagePull 从镜像站拉取 LXC 镜像到本地缓存（后台任务）。
//
// @Summary 拉取 LXC 镜像
// @Description 创建「拉取 LXC 镜像」后台任务并立即返回 task_id；下载 rootfs 与元数据到 /opt/gopanel/data/lxc/images，不创建容器，过程输出见任务日志
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.PullImageOptions true "镜像参数"
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Response "镜像参数非法"
// @Failure 409 {object} response.Response "同一镜像已有拉取任务进行中"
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
	taskID, err := h.svc.LXCPullImageTask(req)
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, `该镜像已有拉取任务进行中，请等待其完成`)
	default:
		response.BadRequest(c, err.Error())
	}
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
// @Success 200 {object} response.Response "操作成功"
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
	if strings.Compare(name, ``) == 0 {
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
	response.Success(c, "操作成功", item)
}

// LxcImageRemove 删除 LXC 远程缓存镜像、面板上传镜像或宿主机本地模板文件。
//
// @Summary 删除 LXC 镜像
// @Description 远程镜像删除缓存目录；面板上传镜像删除 local/<name>；PVE / 自定义目录中的模板删除对应宿主机归档文件
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcRemoveImageRequest true "镜像 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_image_remove [post]
func (h *Handler) LxcImageRemove(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	var req lxcRemoveImageRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.Compare(strings.TrimSpace(req.ID), ``) == 0 {
		response.BadRequest(c, `镜像 ID 不能为空`)
		return
	}
	if err := lxcapi.RemoveImage(req.ID); err != nil {
		response.ServerError(c, `删除 LXC 镜像失败: `+err.Error())
		return
	}
	response.Success(c, "操作成功", containermodel.LXCImageIDResponse{ID: req.ID})
}

type lxcRemoveImageRequest struct {
	ID string `json:"id"`
}
