// registry.go Docker 镜像仓库管理路由处理。
//
// 契约对齐前端 frontend/management/src/api/container_registry.ts：
//
//	GET  /manager/container/registry        仓库列表（不回传密码，has_auth 标识）
//	POST /manager/container/registry        新增仓库
//	POST /manager/container/registry_update 编辑仓库（password 留空保持不变）
//	POST /manager/container/registry_remove 删除仓库
//	POST /manager/container/registry_check  连通性检测（结果写回条目）
package container

import (
	"errors"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/response"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// RegistryList 镜像仓库列表。
//
// @Summary 镜像仓库列表
// @Description 返回全部 Docker 镜像仓库（密码不回传，has_auth 标识是否已配置凭据）
// @Tags container
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/container/registry [get]
func (h *Handler) RegistryList(c *gin.Context) {
	items, err := h.svc.ListRegistries()
	if err != nil {
		response.ServerError(c, "查询镜像仓库失败: "+err.Error())
		return
	}
	response.OK(c, items)
}

// RegistryCreate 新增镜像仓库。
//
// @Summary 新增镜像仓库
// @Description 新增 Docker 镜像仓库（名称唯一；密码加密落库；地址只填 host[:port]）
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误 / 名称重复"
// @Router /manager/container/registry [post]
func (h *Handler) RegistryCreate(c *gin.Context) {
	in := &containersvc.RegistryInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	item, err := h.svc.CreateRegistry(in)
	if err != nil {
		registryRespondError(c, err, `新增`)
		return
	}
	response.OK(c, item)
}

// RegistryUpdate 编辑镜像仓库。
//
// @Summary 编辑镜像仓库
// @Description 编辑镜像仓库（password 留空表示保持原密码不变；关闭认证时清除凭据）
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误 / 名称重复"
// @Failure 404 {object} response.Body "仓库不存在"
// @Router /manager/container/registry_update [post]
func (h *Handler) RegistryUpdate(c *gin.Context) {
	in := &struct {
		Id uint `json:"id"` // 仓库主键
		containersvc.RegistryInput
	}{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	item, err := h.svc.UpdateRegistry(in.Id, &in.RegistryInput)
	if err != nil {
		registryRespondError(c, err, `编辑`)
		return
	}
	response.OK(c, item)
}

// RegistryRemove 删除镜像仓库。
//
// @Summary 删除镜像仓库
// @Description 按主键删除镜像仓库条目（仅删除面板记录，不影响已登录凭据）
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 404 {object} response.Body "仓库不存在"
// @Router /manager/container/registry_remove [post]
func (h *Handler) RegistryRemove(c *gin.Context) {
	in := &struct {
		Id uint `json:"id"` // 仓库主键
	}{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := h.svc.DeleteRegistry(in.Id); err != nil {
		registryRespondError(c, err, `删除`)
		return
	}
	response.OK(c, nil)
}

// RegistryCheck 镜像仓库连通性检测。
//
// @Summary 检测镜像仓库连通性
// @Description 认证仓库经 daemon /auth 校验凭据，匿名仓库探测 /v2/ 端点；结果写回条目并返回
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "操作成功（data 为最新条目）"
// @Failure 404 {object} response.Body "仓库不存在"
// @Router /manager/container/registry_check [post]
func (h *Handler) RegistryCheck(c *gin.Context) {
	in := &struct {
		Id uint `json:"id"` // 仓库主键
	}{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	item, err := h.svc.CheckRegistry(in.Id)
	if err != nil {
		registryRespondError(c, err, `检测`)
		return
	}
	response.OK(c, item)
}

// RegistryCheckSettings 读取镜像仓库凭据定时检测设置。
//
// @Summary 镜像仓库凭据定时检测设置
// @Description 返回后台定时检测的开关与周期
// @Tags container
// @Produce json
// @Success 200 {object} response.Body "操作成功（data 为 settings）"
// @Router /manager/container/registry_check_settings [get]
func (h *Handler) RegistryCheckSettings(c *gin.Context) {
	response.OK(c, containersvc.RegistryCheckSettingsGet())
}

// RegistryCheckSettingsSave 保存镜像仓库凭据定时检测设置。
//
// @Summary 保存镜像仓库凭据定时检测设置
// @Description 更新后台定时检测的开关与周期（周期 5~1440 分钟）
// @Tags container
// @Accept json
// @Produce json
// @Success 200 {object} response.Body "操作成功（data 为 settings）"
// @Failure 400 {object} response.Body "参数错误"
// @Router /manager/container/registry_check_settings [put]
func (h *Handler) RegistryCheckSettingsSave(c *gin.Context) {
	in := &containersvc.RegistryCheckSettings{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	settings, err := containersvc.RegistryCheckSettingsUpdate(in)
	if err != nil {
		response.ServerError(c, `保存镜像仓库检测设置失败: `+err.Error())
		return
	}
	containersvc.GlobalRegistryCheckScheduler.Wake()
	response.OK(c, settings)
}

// registryRespondError 仓库领域错误统一映射（已写响应时返回 true）。
func registryRespondError(c *gin.Context, err error, action string) {
	switch {
	case errors.Is(err, berrors.ErrNotFound):
		response.NotFound(c, `镜像仓库不存在`)
	case errors.Is(err, containersvc.ErrRegistryInvalidInput),
		errors.Is(err, containersvc.ErrRegistryNameExists):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, action+`镜像仓库失败: `+err.Error())
	}
}
