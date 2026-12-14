// lxc_disk.go LXC 容器磁盘容量与扩容接口。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// LxcContainerDisk 查询 LXC 容器磁盘容量。
//
// @Summary LXC 容器磁盘容量
// @Description 返回 rootfs 类型、当前容量、已用空间与可用的扩容方式；目录型 rootfs 扩容时会转换为独立 loop 镜像
// @Tags container
// @Produce json
// @Param name query string true "容器名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_disk [get]
func (h *Handler) LxcContainerDisk(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	name := strings.TrimSpace(c.Query(`name`))
	if name == `` {
		response.BadRequest(c, `容器名不能为空`)
		return
	}
	info, err := h.svc.LXCContainerDisk(name)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `查询 LXC 容器磁盘失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}

// LxcContainerDiskResize 扩容 LXC 容器磁盘。
//
// @Summary LXC 容器磁盘扩容
// @Description 目录型 rootfs 复制为独立 loop 镜像并扩展（原目录保留为备份）；loop rootfs 原地扩展。运行中的容器会先停止，完成后恢复运行
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcapi.DiskResizeOptions true "扩容参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_disk_resize [post]
func (h *Handler) LxcContainerDiskResize(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt lxcapi.DiskResizeOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.ResizeLXCContainerDisk(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `LXC 容器磁盘扩容失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}

// LxcContainerDisks 列出 LXC 容器附加磁盘。
//
// @Summary LXC 容器磁盘列表
// @Description 返回 disk/<容器 ID>/ 下的附加磁盘、宿主机目录、容器内挂载路径与占用
// @Tags container
// @Produce json
// @Param name query string true "容器名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_disks [get]
func (h *Handler) LxcContainerDisks(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	name := strings.TrimSpace(c.Query(`name`))
	if name == `` {
		response.BadRequest(c, `容器名不能为空`)
		return
	}
	items, err := h.svc.ListLXCDisks(name)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `查询 LXC 容器磁盘失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", items)
}

// LxcDiskCreate 创建 LXC 附加磁盘。
//
// @Summary 创建 LXC 附加磁盘
// @Description 在 /opt/gopanel/data/lxc/disk/<容器 ID>/<磁盘名> 下创建目录卷；填写 target 时立即挂载
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCDiskCreateOptions true "创建参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_disk_create [post]
func (h *Handler) LxcDiskCreate(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCDiskCreateOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.CreateLXCDisk(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `创建 LXC 磁盘失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}

// LxcDiskAttach 挂载 LXC 附加磁盘。
//
// @Summary 挂载 LXC 附加磁盘
// @Description 写入 lxc.mount.entry；运行中的容器会自动重启使配置生效
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCDiskAttachOptions true "挂载参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_disk_attach [post]
func (h *Handler) LxcDiskAttach(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCDiskAttachOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.AttachLXCDisk(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `挂载 LXC 磁盘失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}

// LxcDiskDetach 卸载 LXC 附加磁盘。
//
// @Summary 卸载 LXC 附加磁盘
// @Description 删除对应 lxc.mount.entry；运行中的容器会自动重启使配置生效
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCDiskDetachOptions true "卸载参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_disk_detach [post]
func (h *Handler) LxcDiskDetach(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCDiskDetachOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.DetachLXCDisk(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `卸载 LXC 磁盘失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}

// LxcDiskRemove 删除 LXC 附加磁盘。
//
// @Summary 删除 LXC 附加磁盘
// @Description 删除未挂载磁盘目录；仍挂载时必须先卸载
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCDiskRemoveOptions true "删除参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_disk_remove [post]
func (h *Handler) LxcDiskRemove(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCDiskRemoveOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.RemoveLXCDisk(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `删除 LXC 磁盘失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}
