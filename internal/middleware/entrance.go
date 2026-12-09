// 安全入口相关的 gin 中间件。
package middleware

import (
	"crypto/subtle"
	"net/http"

	"encoding/base64"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	"cnb.cool/liumou178/GoPanel/internal/internalinvoke"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/response"
	"cnb.cool/liumou178/GoPanel/internal/service/safeentry"
)

// entranceWhitelist 安全入口启用后仍无需携带入口即可访问的接口：
// 仅保留「未登录也必须可达」的引导/状态接口。
// 登录、验证码、SM2 密钥、安装进度等其余 /api 接口一律要求入口，
// 前端在入口 URL 下访问时会自动携带（EntranceCode 头 / SecurityEntrance Cookie）。
//
// 登录页背景（配置 + 图片）必须在此：安全入口拦截提示页在**未携带入口**时
// 渲染，若背景接口被拦，管理员看到的永远是内置背景，表现为「设置了不生效」。
//
// 验证码与 SM2 公钥同为登录页硬前置（验证码图片 / 登录密码加密），入口被
// 重置（-sr / 管理页）后浏览器可能仍携带旧入口，若被 401 表现为「验证码
// 无法显示 / 密码无法加密」。两类接口按随机 ID 取图 / 下发公钥，不泄露
// 入口路径，与 login-bg 同一安全口径。
var entranceWhitelist = map[string]struct{}{
	`/api/auth/entry`:            {},
	`/api/auth/safe-entry-guide`: {},
	`/api/auth/login-bg`:         {},
	`/api/auth/login-bg/image`:   {},
	`/api/auth/captcha`:          {},
	`/api/auth/sm2-key`:          {},
}

// ticketAuthWSPaths 以一次性票据鉴权的 WebSocket 端点路径后缀。
//
// 浏览器 WebSocket 握手无法携带 EntranceCode 头；HTTP（未启用 TLS）部署下
// Secure 的 SecurityEntrance Cookie 又会被浏览器丢弃，握手因此必然被安全入口
// 拦成 401，表现为日志/终端/实时指标一直「连接异常」。这些端点在升级前已经由
// 登录态 REST 接口签发 32 字节随机、60 秒有效、一次性的票据，票据本身就是握手
// 凭据，安全入口在这里是重复校验。仅放行 Upgrade: websocket 的请求，普通 HTTP
// 访问仍需携带入口；票据无效时仍由各 handler 返回 403。
//
// 后缀匹配同时覆盖主节点 /api/node/<uuid>/... 的 WS 反代路径。
var ticketAuthWSPaths = []string{
	`/manager/container/log_stream`,
	`/manager/container/terminal`,
	`/manager/database/terminal`,
	`/system/metrics_stream`,
	`/system/panel_stream`,
	`/ssh/terminal`,
	`/bastion/terminal`,
	`/bastion/session-monitor`,
	`/desktop/ws`,
}

// isTicketAuthWS 判断当前请求是否为票据鉴权的 WebSocket 升级请求。
func isTicketAuthWS(c *gin.Context) bool {
	if !strings.EqualFold(strings.TrimSpace(c.GetHeader(`Upgrade`)), `websocket`) {
		return false
	}
	path := c.Request.URL.Path
	for _, suffix := range ticketAuthWSPaths {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}

// EntranceGuard 安全入口中间件（对齐 1Panel 校验语义）。
//
// 安全入口启用后，除白名单外，所有 /api 请求必须携带与配置一致的随机入口：
//   - 请求头 `EntranceCode`（base64，1Panel 线格式）
//   - 或 Cookie `SecurityEntrance`（base64，登录成功后由后端回写）
//
// 未携带 / 不一致时直接返回 401 拦截内容，不暴露实际入口路径。
// 未启用安全入口时对所有请求直接放行。
//
// 首次部署（尚未完成初始化）时同样放行：安全入口默认开启后，安装向导所需的
// /api/setup/*、/api/progress 等接口必须可达，否则管理员会被锁在系统外
// （与 RewritePath 对根路径/安装向导的豁免一致）。
func EntranceGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 进程内自调用（AI 数据工具 / MCP）不受安全入口约束：
		// 令牌只有面板进程自己知道，等价于「已从面板内部发起」（见 internalinvoke 包）。
		if strings.Compare(internalinvoke.UID(c.Request), ``) != 0 {
			c.Next()
			return
		}
		if !safeentry.SafeEntry.Enabled() {
			c.Next()
			return
		}
		if !safeentry.Installed() {
			c.Next()
			return
		}
		want := safeentry.SafeEntry.Path()
		if strings.Compare(want, ``) == 0 {
			c.Next()
			return
		}
		if _, ok := entranceWhitelist[c.FullPath()]; ok {
			c.Next()
			return
		}
		// WebSocket 握手带不了自定义头；一次性票据已由登录态接口签发，
		// 这里放行升级请求，票据本身仍由各 WS handler 严格核销。
		if isTicketAuthWS(c) {
			c.Next()
			return
		}
		if !secureEqual(entranceFromRequest(c), want) {
			// 只记「以什么形式携带」，不记入口内容：安全入口是进面板的唯一口令
			// 路径，把请求里带的明文写进日志文件等于让口令落到磁盘上。
			reason := fmt.Sprintf(`安全入口校验失败：请求%s`, entranceCarrier(c))
			_ = c.Error(fmt.Errorf(`%s`, reason))
			response.Error(c, 401, "安全入口路径无效")
			RecordBlock(c, ngingdata.OperationActionBlockEntry, reason, http.StatusUnauthorized)
			c.Abort()
			return
		}
		c.Next()
	}
}

// secureEqual 常数时间比较安全入口（入口路径等价口令，按字节比较会泄漏前缀）。
func secureEqual(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// entranceCarrier 描述请求以何种形式携带安全入口（只回形式，不回内容）。
func entranceCarrier(c *gin.Context) string {
	if strings.Compare(c.GetHeader(auth.EntranceHeaderName), ``) != 0 {
		return `携带了 ` + auth.EntranceHeaderName + ` 请求头`
	}
	if _, err := c.Cookie(auth.EntranceCookieName); err == nil {
		return `携带了 ` + auth.EntranceCookieName + ` Cookie`
	}
	return `未携带安全入口（请求头与 Cookie 均为空）`
}

// entranceFromRequest 从请求头 / Cookie 读取安全入口路径（base64 解码）。
func entranceFromRequest(c *gin.Context) string {
	if h := c.GetHeader(auth.EntranceHeaderName); strings.Compare(h, ``) != 0 {
		if b, err := base64.StdEncoding.DecodeString(h); err == nil {
			return string(b)
		}
		return h
	}
	if cookie, err := c.Cookie(auth.EntranceCookieName); err == nil && strings.Compare(cookie, ``) != 0 {
		if b, err := base64.StdEncoding.DecodeString(cookie); err == nil {
			return string(b)
		}
		return cookie
	}
	return ``
}
