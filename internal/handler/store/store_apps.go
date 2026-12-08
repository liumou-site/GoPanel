// 应用商店应用：概览 / 列表 / 详情 / 安装计划 / 安装。
package store

import (
	"errors"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/response"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// Overview 商店概览。
//
// @Summary 应用市场总览
// @Description 返回应用市场总览（仓库数、应用数、已安装数）
// @Tags store
// @Produce json
// @Success 200 {object} response.Body{data=storesvc.StoreOverview} "操作成功"
// @Router /store/overview [get]
func (h *Handler) Overview(c *gin.Context) {
	overview, err := h.svc.Overview()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取商店概览失败")
		return
	}
	response.OK(c, overview)
}

// Apps 应用列表。
//
// @Summary 应用列表
// @Description 查询仓库内可用应用，支持按仓库与关键字筛选
// @Tags store
// @Produce json
// @Param keyword query string false "关键字（名称 / 标识 / 标签 / 作者 / 发布者）"
// @Param repo query string false "仓库标识"
// @Param cate query string false "分类"
// @Param type query string false "应用类型（docker / binary / package）"
// @Param channel query string false "版本类型（stable / beta / dev）"
// @Param arch query string false "仅返回支持该架构的应用（如 amd64 / arm64）"
// @Param author query string false "按作者 / 团队名称精确筛选"
// @Param upgradable query bool false "仅返回可升级的应用（已安装且商店版本更新）"
// @Param sort query string false "排序方式：空=按名称；installs=按安装次数；updated=按更新时间倒序"
// @Param page query int false "页码（默认 1）"
// @Param size query int false "每页条数（默认 10）"
// @Success 200 {object} response.Body{data=response.ListData{list=[]storesvc.StoreAppView}} "操作成功"
// @Router /store/apps [get]
func (h *Handler) Apps(c *gin.Context) {
	req := &storedata.AppQueryRequest{
		Keyword:    c.Query("keyword"),
		Category2:  c.Query("cate"),
		Type:       optQuery(c, "type"),
		Channel:    optQuery(c, "channel"),
		Arch:       optQuery(c, "arch"),
		Author:     optQuery(c, "author"),
		Upgradable: optBoolQuery(c, "upgradable"),
		Sort:       c.Query("sort"),
		Page:       atoi(c, "page"),
		Size:       atoi(c, "size"),
	}
	req.Normalize()
	page, err := h.svc.Apps(req)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询商店应用失败")
		return
	}
	response.List(c, &response.ListParams{List: page.Rows, Total: int64(page.Total), Page: req.Page, Size: req.Size})
}

// AppDetail 应用详情。
//
// @Summary 应用详情
// @Description 按 ID 查询应用详情（含参数与部署说明）
// @Tags store
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} response.Body{data=storesvc.StoreAppView} "操作成功"
// @Router /store/apps/{id} [get]
func (h *Handler) AppDetail(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	detail, err := h.svc.AppDetail(id)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "应用不存在")
			return
		}
		response.ServerError(c, "读取应用详情失败")
		return
	}
	response.OK(c, detail)
}

// AppTags 读取应用的版本 tag 列表（本地快照优先）。
//
// @Summary 应用版本列表
// @Description 按部署类型返回版本 tag（最新在前）：二进制与原生包应用取源码仓库 Git tag（GitHub / Gitee / CNB），容器应用只取镜像仓库实际 tag，不读源码仓库。列表来自服务端每日同步的本地快照（updated_at 为最后一次成功同步时间），进页面不再实时请求远端；快照过期时先返回旧列表并在后台刷新，force=1 时同步重新取数并更新快照。离线应用或无法定位对应来源时返回 400
// @Tags store
// @Produce json
// @Param id path int true "应用ID"
// @Param force query boolean false "立即刷新（true / 1：忽略本地快照同步重新取数，切换镜像源或网络恢复后重试）"
// @Param image query string false "当前选择的完整镜像地址（含镜像源）；传了就按该仓库实时取数，不回落到应用默认镜像的快照"
// @Param type query string false "本次安装的部署类型（docker / binary / package）；多类型应用按向导所选，决定取镜像 tag 还是源码 Git tag"
// @Success 200 {object} response.Body{data=storesvc.StoreRepoTagsResult} "操作成功"
// @Failure 400 {object} response.Body "离线应用 / 缺少可识别的项目地址"
// @Router /store/apps/{id}/tags [get]
func (h *Handler) AppTags(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	force := c.Query("force") == "1" || strings.EqualFold(c.Query("force"), "true")
	image := strings.TrimSpace(c.Query("image"))
	installType := strings.TrimSpace(c.Query("type"))
	var result *storesvc.StoreRepoTagsResult
	var err error
	if image != `` {
		result, err = h.svc.AppRepoTagsWithImage(id, image)
	} else if installType != `` {
		result, err = h.svc.AppRepoTagsForType(id, force, installType)
	} else {
		result, err = h.svc.AppRepoTags(id, force)
	}
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "应用不存在")
			return
		}
		if errors.Is(err, berrors.ErrInvalidInput) {
			response.BadRequest(c, err.Error())
			return
		}
		_ = c.Error(err)
		response.ServerError(c, "拉取版本列表失败")
		return
	}
	response.OK(c, result)
}

// AppPlan 预演安装计划（dry-run）。
//
// @Summary 应用部署计划
// @Description 按 ID 生成应用部署计划（即将创建的资源与端口占用预览）
// @Tags store
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} response.Body{data=storesvc.StoreInstallPlan} "操作成功"
// @Router /store/apps/{id}/plan [post]
func (h *Handler) AppPlan(c *gin.Context) {
	app, ok := h.appByID(c)
	if !ok {
		return
	}
	form := storesvc.StoreApplyForm{}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	req := (&storesvc.StoreApplyForm{
		Ident:                app.Ident,
		Type:                 form.Type,
		Channel:              form.Channel,
		Version:              form.Version,
		Values:               form.Values,
		Compose:              form.Compose,
		Databases:            form.Databases,
		CustomOptions:        form.CustomOptions,
		ExtraEnv:             form.ExtraEnv,
		Mounts:               form.Mounts,
		Ports:                form.Ports,
		PermissionsConfirmed: form.PermissionsConfirmed,
	}).ToRequest()
	// 离线导入的应用：计划展示与安装执行共用同一数据来源（本地归档），
	// 步骤 2 的部署计划据此隐藏「拉取 / 下载」信息并展示离线提示
	req.Offline = storesvc.StoreIsOfflineApp(app)
	plan, err := h.svc.BuildInstallPlan(app, req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, plan)
}

// AppApply 安装或升级应用。
//
// @Summary 部署应用
// @Description execute=true 时创建后台安装任务并立即返回 task_id（前端轮询 /tasks/{id} 获取进度与日志，无响应超时）；execute=false 仅返回安装计划
// @Tags store
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误 / 已有运行中的安装任务"
// @Router /store/apps/{id}/apply [post]
func (h *Handler) AppApply(c *gin.Context) {
	app, ok := h.appByID(c)
	if !ok {
		return
	}
	form := storesvc.StoreApplyForm{}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	req := (&storesvc.StoreApplyForm{
		Ident:                app.Ident,
		Type:                 form.Type,
		Channel:              form.Channel,
		Version:              form.Version,
		Values:               form.Values,
		Execute:              form.Execute,
		AutoStart:            form.AutoStart,
		InstalledBy:          c.Query("operator"),
		Compose:              form.Compose,
		Databases:            form.Databases,
		CustomOptions:        form.CustomOptions,
		ExtraEnv:             form.ExtraEnv,
		Mounts:               form.Mounts,
		Ports:                form.Ports,
		PermissionsConfirmed: form.PermissionsConfirmed,
	}).ToRequest()
	// 离线导入的应用：安装任务的数据来源切换为上传的本地归档（不联网），
	// 见 service/store_task.go 的镜像加载步骤与 store_binary_task.go 的本地解压
	req.Offline = storesvc.StoreIsOfflineApp(app)
	// 实际安装：改走任务中心，创建即返回，安装过程后台执行
	if req.Execute {
		taskID, err := h.svc.ApplyStoreTask(app, req)
		if err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		response.OK(c, gin.H{"task_id": taskID})
		return
	}
	// 仅生成计划（不落盘、不启动）：保持同步返回
	result, err := h.svc.ApplyStore(app, req)
	if err != nil {
		if result != nil && result.Logs != `` {
			response.Error(c, 500, err.Error())
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, result.ToApplyResult())
}

// appByID 解析并校验 id 参数对应的商店应用。
func (h *Handler) appByID(c *gin.Context) (*storedata.App, bool) {
	id, ok := params.ID(c, "id")
	if !ok {
		return nil, false
	}
	app, err := h.svc.AppModel(id)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "应用不存在")
			return nil, false
		}
		response.ServerError(c, "读取应用失败")
		return nil, false
	}
	return app, true
}

// optQuery 读取可选的查询参数（空串返回 nil，便于仓储层跳过该筛选条件）
func optQuery(c *gin.Context, key string) *string {
	value := strings.TrimSpace(c.Query(key))
	if value == `` {
		return nil
	}
	return &value
}

// optBoolQuery 读取可选的布尔查询参数（"true" / "false"，其余视为未传）
func optBoolQuery(c *gin.Context, key string) *bool {
	value := strings.TrimSpace(c.Query(key))
	switch strings.ToLower(value) {
	case `true`:
		out := true
		return &out
	case `false`:
		out := false
		return &out
	default:
		return nil
	}
}
