// lxc_bind_group.go LXC 绑定组接口。
package container

import (
	"github.com/gin-gonic/gin"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liuyi178/library/response"
)

// LxcBindGroups 列出 LXC 绑定组。
//
// @Summary LXC 绑定组列表
// @Description 返回全部可复用的宿主机目录绑定组
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_bind_groups [get]
func (h *Handler) LxcBindGroups(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	items, err := h.svc.ListLXCBindGroups()
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `查询绑定组失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", items)
}

// LxcBindGroupSave 新建或更新 LXC 绑定组。
//
// @Summary 保存 LXC 绑定组
// @Description id 为空时新建，否则更新；binds 为宿主机目录到容器路径的配置集合
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCBindGroupSaveOptions true "绑定组参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_bind_group_save [post]
func (h *Handler) LxcBindGroupSave(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCBindGroupSaveOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	var (
		group *containermodel.LXCBindGroup
		err   error
	)
	if opt.ID > 0 {
		group, err = h.svc.UpdateLXCBindGroup(opt)
	} else {
		group, err = h.svc.CreateLXCBindGroup(opt)
	}
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `保存绑定组失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", group)
}

// LxcBindGroupRemove 删除 LXC 绑定组。
//
// @Summary 删除 LXC 绑定组
// @Description 只删除绑定组配置，不影响已应用该组的容器
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCBindGroupRemoveOptions true "删除参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_bind_group_remove [post]
func (h *Handler) LxcBindGroupRemove(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCBindGroupRemoveOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	if err := h.svc.DeleteLXCBindGroup(opt.ID); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `删除绑定组失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", containermodel.LXCBindGroupIDResponse{ID: opt.ID})
}

// LxcBindGroupApplyPreview 只读预览绑定组应用到容器的变更。
//
// @Summary 预览应用 LXC 绑定组
// @Description 只读计算新增、更新、跳过条目与是否将重启容器，不写配置
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCBindGroupApplyOptions true "预览参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_bind_group_apply_preview [post]
func (h *Handler) LxcBindGroupApplyPreview(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCBindGroupApplyOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.PreviewLXCBindGroupApply(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `预览绑定组应用失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}

// LxcBindGroupApply 把绑定组应用到容器。
//
// @Summary 应用 LXC 绑定组
// @Description 将绑定组条目复制到容器配置；运行中的容器只重启一次，冲突条目会拒绝应用
// @Tags container
// @Accept json
// @Produce json
// @Param body body containermodel.LXCBindGroupApplyOptions true "应用参数"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/lxc_bind_group_apply [post]
func (h *Handler) LxcBindGroupApply(c *gin.Context) {
	if !requireLXC(c) {
		return
	}
	var opt containermodel.LXCBindGroupApplyOptions
	if err := c.ShouldBindJSON(&opt); err != nil {
		response.BadRequest(c, `请求参数错误：`+err.Error())
		return
	}
	res, err := h.svc.ApplyLXCBindGroup(opt)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `应用绑定组失败：`+err.Error())
		return
	}
	response.Success(c, "操作成功", res)
}
