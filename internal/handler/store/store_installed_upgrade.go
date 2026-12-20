// 已安装应用的一键更新：预览（只读）与创建更新任务。
//
// 从 store_installed.go 拆出（单文件行数门禁 300 行）：那份只保留列表 / 详情 /
// 日志 / 电源等常规读取与操作，更新这条链路（预览 → 执行）独立成文。
package store

import (
	"errors"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liuyi178/library/response"
)

// InstalledUpgrade 一键更新已安装应用。
//
// @Summary 一键更新应用
// @Description 把已安装应用升级到目标版本（默认平台最新版本），安装时确定的自定义参数
// @Description（选项、.env、挂载、端口、数据库关联、AI 绑定）全部保留：
// @Description docker 沿用现有编排文件并重建容器；binary 只替换主程序；package 只替换安装包并按原状态恢复服务，
// @Description 原本运行的服务重启。返回后台任务 ID，进度见任务中心。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Param operator query string false "操作人（用于安装记录/任务审计）"
// @Param version query string false "目标版本 tag（建议传预览返回的 target_tag；空=平台最新 tag）"
// @Success 200 {object} response.Response{data=storesvc.StoreUpgradeResult} "操作成功"
// @Router /store/installed/{id}/upgrade [post]
func (h *Handler) InstalledUpgrade(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	taskID, err := h.svc.UpgradeStore(uint(id), c.Query("operator"), c.Query("version"))
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, err.Error())
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "安装记录不存在")
		default:
			httperr.Internal(c, err)
		}
		return
	}
	response.Success(c, "操作成功", storesvc.StoreUpgradeResult{TaskID: taskID})
}

// InstalledUpgradePreview 一键更新预览。
//
// @Summary 一键更新预览
// @Description 更新前把这次要装什么摊开：当前实际版本（二进制应用探测 version_arg 得到的
// @Description 运行版本，探测失败回退安装记录）、目标 tag、发布时间、发布通道
// @Description（正式版 / 预发布 / 开发版）与该 tag 的发布说明。
// @Description 发布信息取不到时降级为 warning，不阻断更新。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Success 200 {object} response.Response{data=store.UpgradePreview} "操作成功"
// @Router /store/installed/{id}/upgrade/preview [get]
func (h *Handler) InstalledUpgradePreview(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	preview, err := h.svc.UpgradePreview(uint(id))
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, err.Error())
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "安装记录不存在")
		default:
			httperr.Internal(c, err)
		}
		return
	}
	response.Success(c, "操作成功", preview)
}
