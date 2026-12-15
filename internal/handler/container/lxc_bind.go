// lxc_bind.go LXC 宿主机目录绑定挂载接口。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
)

// LxcContainerBinds 列出 LXC 容器宿主机目录绑定挂载。
//
// @Summary LXC 目录绑定挂载列表
// @Description 返回 lxc.mount.entry 中非面板管理磁盘的宿主机目录挂载
// @Tags container
// @Produce json
// @Param name query string true "容器名"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_binds [get]
func (h *Handler) LxcContainerBinds(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	name := strings.TrimSpace(c.Query(`name`))
	if name == `` {
		response.BadRequest(c, `容器名不能为空`)
		return
	}
	items, err := h.svc.ListLXCBinds(name)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `查询目录绑定失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", items)
}

// LxcContainerBindPreview 只读预览 LXC 目录绑定调整。
//
// @Summary 预览 LXC 目录绑定调整
// @Description 只读计算新增、切换读写或移除一条目录绑定的变更与是否将重启容器，不写配置
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCBindPreviewOptions true "预览参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_bind_preview [post]
func (h *Handler) LxcContainerBindPreview(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCBindPreviewOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.PreviewLXCBind(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `预览目录绑定失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}

// LxcContainerBindAdd 新增 LXC 宿主机目录绑定挂载。
//
// @Summary 新增 LXC 目录绑定挂载
// @Description 写入 lxc.mount.entry（bind,create=dir，可选 ro）；运行中的容器会重启使配置生效
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCBindMountAddOptions true "绑定参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_bind_add [post]
func (h *Handler) LxcContainerBindAdd(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCBindMountAddOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.AddLXCBind(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `添加目录绑定失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}

// LxcContainerBindRemove 移除 LXC 宿主机目录绑定挂载。
//
// @Summary 移除 LXC 目录绑定挂载
// @Description 只删除 lxc.mount.entry，不删除宿主机源目录；运行中的容器会重启使配置生效
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCBindMountRemoveOptions true "移除参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_container_bind_remove [post]
func (h *Handler) LxcContainerBindRemove(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCBindMountRemoveOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.RemoveLXCBind(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `移除目录绑定失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}
