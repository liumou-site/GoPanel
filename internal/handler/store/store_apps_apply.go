// store_apps_apply.go 应用安装执行与查询参数辅助。
package store

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liuyi178/library/response"
	"github.com/gin-gonic/gin"
)

// AppApply 安装或升级应用。
//
// @Summary 部署应用
// @Description execute=true 时创建后台安装任务并立即返回 task_id（前端轮询 /tasks/{id} 获取进度与日志，无响应超时）；execute=false 仅返回安装计划
// @Tags store
// @Produce json
// @Param id path int true "应用ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误 / 已有运行中的安装任务"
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
		Network:              form.Network,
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
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
		return
	}
	// 仅生成计划（不落盘、不启动）：保持同步返回
	result, err := h.svc.ApplyStore(app, req)
	if err != nil {
		if result != nil && strings.Compare(result.Logs, ``) != 0 {
			httperr.Internal(c, err)
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result.ToApplyResult())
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
	if strings.Compare(value, ``) == 0 {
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
