// Package backup 备份中心 HTTP 处理器。
//
// 路由分组 /api/backup（前缀由 routes.go 拼接），按资源拆文件：
// records / accounts / plans / exec（目标枚举与任务发起）。
package backup

import (
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	backupsvc "cnb.cool/liumou178/GoPanel/internal/service/backup"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liuyi178/library/response"

	"github.com/gin-gonic/gin"
)

// Handler 备份中心处理器。
type Handler struct {
	svc *backupsvc.Service
}

// New 创建处理器。
func New(svc *backupsvc.Service) *Handler { return &Handler{svc: svc} }

// Register 注册路由。
func (h *Handler) Register(g *gin.RouterGroup) {
	// 记录
	g.GET(`records`, h.Records)
	g.GET(`records/:id`, h.RecordDetail)
	g.DELETE(`records/:id`, h.RecordDelete)
	g.POST(`records/:id/download`, h.RecordDownload)
	// 账号
	g.GET(`accounts`, h.Accounts)
	g.POST(`accounts`, h.AccountCreate)
	g.PUT(`accounts/:id`, h.AccountUpdate)
	g.DELETE(`accounts/:id`, h.AccountDelete)
	g.POST(`accounts/:id/test`, h.AccountTest)
	g.POST(`accounts/test`, h.AccountTestForm)
	// 计划
	g.GET(`plans`, h.Plans)
	g.POST(`plans`, h.PlanCreate)
	g.PUT(`plans/:id`, h.PlanUpdate)
	g.DELETE(`plans/:id`, h.PlanDelete)
	g.POST(`plans/:id/enable`, h.PlanEnable)
	g.POST(`plans/:id/run`, h.PlanRun)
	// 目标与任务
	g.GET(`targets`, h.Targets)
	g.GET(`stats`, h.Stats)
	g.POST(`backup`, h.Backup)
	g.POST(`restore`, h.Restore)
}

// pathID 解析路径参数 ID（非法返回 0）。
func pathID(c *gin.Context) uint {
	v, err := strconv.ParseUint(c.Param(`id`), 10, 64)
	if err != nil || v == 0 {
		return 0
	}
	return uint(v)
}

// fail 按错误类型统一映射响应。
func fail(c *gin.Context, action string, err error) {
	switch {
	case err == nil:
		return
	case strings.Contains(err.Error(), berrors.ErrNotFound.Error()):
		response.NotFound(c, action+`：资源不存在`)
	case err == berrors.ErrInvalidInput:
		response.BadRequest(c, action+`：入参不合法`)
	default:
		httperr.Internal(c, err)
	}
}
