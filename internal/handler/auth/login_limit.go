// login_limit.go 登录账号维度限流的响应处理（自 auth_login.go 拆出，控制函数语句数）。
package auth

import (
	"net/http"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	authdata "cnb.cool/liumou178/GoPanel/internal/model/auth"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	"cnb.cool/liuyi178/library/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// loginAccountLimiter 登录按「客户端 IP + 用户名」限流，防止单一账号被分布式/轮换 IP 爆破。
var loginAccountLimiter = middleware.NewKeyLimiter(10, time.Minute)

// allowLoginAccount 检查账号维度限流；超限时写入 429 响应与拦截审计并返回 false。
func allowLoginAccount(c *gin.Context, req *authdata.LoginRequest, ip string) bool {
	key := ip + `|` + strings.ToLower(strings.TrimSpace(req.User))
	if loginAccountLimiter.Allow(key) {
		return true
	}
	logger.Warn(`登录被拒：账号维度请求过于频繁`,
		zap.String(`username`, req.User),
		zap.String(`client_ip`, ip),
		zap.String(`request_id`, requestid.FromContext(c)))
	recordLoginEvent(c, authdata.LoginEventParams{
		Category: ngingdata.OperationCategoryBlock,
		Action:   ngingdata.OperationActionBlockLock,
		Username: req.User,
		Status:   http.StatusTooManyRequests,
		Message:  `登录请求过于频繁，请稍后再试`,
	})
	response.ErrorResponse(c, http.StatusTooManyRequests, "登录请求过于频繁，请稍后再试")
	return false
}
