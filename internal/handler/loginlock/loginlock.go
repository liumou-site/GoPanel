// Package loginlock 登录失败锁定黑名单域 gin 路由处理。
//
// 迁移自 backend/handler/login_lock*.go：REST 风格，
// 语义与旧接口一一对应（查看黑名单/解锁 IP；仅存进程内存，重启即失效）。
package loginlock

import (
	"strings"

	loginlockdata "cnb.cool/liumou178/GoPanel/internal/model/loginlock"
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/loginlock"
	"cnb.cool/liuyi178/library/response"
)

// Handler 登录锁定黑名单路由处理器。
type Handler struct{}

// New 创建黑名单处理器。
func New() *Handler {
	return &Handler{}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.POST(`unlock`, h.Unlock)
}

// Index 登录失败锁定黑名单列表与锁定策略。
//
// @Summary 登录失败锁定列表
// @Description 返回当前被锁定的客户端 IP 列表与锁定剩余时间
// @Tags login_lock
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /login-lock [get]
func (h *Handler) Index(c *gin.Context) {
	states := loginlock.LoginLock.LockedList()
	rows := make([]loginlockdata.Row, 0, len(states))
	for _, state := range states {
		rows = append(rows, loginlockdata.Row{
			IP:          state.IP,
			Failures:    state.Failures,
			LockedUntil: state.LockedUntil.Unix(),
			Remaining:   int(state.Remaining().Seconds()),
		})
	}
	cfg := loginlock.LoginLock.Config()
	response.Success(c, "操作成功", loginlockdata.StateResponse{
		List:    rows,
		Total:   len(rows),
		Enabled: cfg.Enabled,
		Config: loginlockdata.ConfigView{
			MaxFailures: cfg.MaxFailures,
			LockSeconds: int(cfg.LockTTL.Seconds()),
		},
	})
}

// Unlock 解锁指定 IP（留空或传 all 解锁全部）。
//
// @Summary 解锁 IP
// @Description 解锁指定 IP，或传入 all 解锁全部被锁定 IP
// @Tags login_lock
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /login-lock/unlock [post]
func (h *Handler) Unlock(c *gin.Context) {
	var form loginlockdata.UnlockRequest
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	if strings.Compare(form.IP, ``) == 0 || strings.EqualFold(form.IP, `all`) {
		unlocked := loginlock.LoginLock.UnlockAll()
		response.Success(c, "操作成功", loginlockdata.UnlockResponse{Unlocked: unlocked})
		return
	}
	if !loginlock.LoginLock.Unlock(form.IP) {
		response.NotFound(c, "该 IP 未被锁定")
		return
	}
	response.Success(c, "操作成功", loginlockdata.UnlockResponse{Unlocked: []string{form.IP}})
}
