// Package statistics 统计端对外接口（上报 + 公共查询）。
//
// 与其它业务域最大的区别：**整站没有登录态**。
//   - 写：POST /api/statistics/report（主程序自动上报，安装 ID 做幂等键）
//   - 读：GET  /api/statistics/{overview,versions,archs,apps,trend}
//   - 主程序商店页排序：GET /api/statistics/apps/counts?idents=a,b,c
//
// 路由刻意不挂在 EnterGuard / AuthRequired 之下：统计端是一个独立部署的公共服务
// （statistics.gopanel.liumou.site），那里没有任何会话，挂鉴权等于把自己锁死。
package statistics

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
	statsvc "cnb.cool/liumou178/GoPanel/internal/service/statistics"
	"cnb.cool/liuyi178/library/response"
)

// RateLimitPerMinute 单 IP 每分钟允许的上报次数（心跳约每小时一次，20 倍余量）。
const RateLimitPerMinute = 30

// maxReportBytes 单次上报请求体上限：上报内容是几十个字段的 JSON，
// 64KB 已远超实际需要；公网无鉴权接口必须先挡住超大请求体。
const maxReportBytes = 64 << 10

// msgServiceUnavailable 公网接口的 5xx 文案：不回显内部错误（SQL / 文件路径），
// 根因由 c.Error 挂进错误链，由访问日志记录。
const msgServiceUnavailable = "统计服务暂不可用"

// Handler 统计端路由处理器。
type Handler struct {
	svc *statsvc.Service // 统计业务服务
	lim *ipLimiter       // 上报接口的按 IP 限流
}

// New 创建统计端处理器。
func New(svc *statsvc.Service) *Handler {
	return &Handler{svc: svc, lim: newIPLimiter(RateLimitPerMinute, time.Minute)}
}

// Register 注册统计端公开路由（无需登录，统计端没有管理员账号）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.POST(`/report`, h.Report)
	g.GET(`/overview`, h.Overview)
	g.GET(`/versions`, h.Versions)
	g.GET(`/archs`, h.Archs)
	g.GET(`/apps`, h.Apps)
	g.GET(`/apps/counts`, h.AppCounts)
	g.GET(`/trend`, h.Trend)
	g.GET(`/repos`, h.Repos)
}

// Report 接收一次上报。
//
// @Summary 上报安装统计
// @Description 主程序自动上报（默认开启数据共享，可在系统设置关闭）：按安装 ID 幂等记录安装 / 升级 / 应用清单
// @Tags statistics
// @Accept json
// @Produce json
// @Param body body statdata.ReportRequest true "上报内容"
// @Success 200 {object} response.Response "上报成功"
// @Failure 400 {object} response.Response "参数错误"
// @Failure 429 {object} response.Response "上报过于频繁"
// @Router /statistics/report [post]
func (h *Handler) Report(c *gin.Context) {
	ip := c.ClientIP()
	if !h.lim.allow(ip) {
		// 走统一错误响应：429 也要在日志里留痕（按 IP 的限流命中是排查上报风暴的唯一线索）
		response.ErrorResponse(c, http.StatusTooManyRequests, `上报过于频繁，请稍后再试`)
		return
	}
	req := &statdata.ReportRequest{}
	// 请求体上限必须在解析前生效：否则超大 JSON 会先被读进内存再判定
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxReportBytes)
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	result, err := h.svc.Ingest(req, ip)
	if err != nil {
		// 根因挂到 gin 错误链：logError 的 detail 与访问日志的 error 字段都取它，
		// 否则日志里只剩「上报失败」四个字，分不清是缺 install_id 还是库写不进去
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}

// Overview 统计概览。
//
// @Summary 统计概览
// @Description 返回安装次数 / 实例数 / 升级次数 / 升级失败数 / 活跃实例 / 应用安装总数
// @Tags statistics
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /statistics/overview [get]
func (h *Handler) Overview(c *gin.Context) {
	data, err := h.svc.Overview()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, msgServiceUnavailable)
		return
	}
	response.Success(c, "操作成功", data)
}

// Versions 版本号分布（分页）。
//
// @Summary 版本号分布（分页）
// @Description 按实例数降序返回各版本号的实例数量；主页取第一页即 Top 10，翻页完整遍历
// @Tags statistics
// @Produce json
// @Param page query int false "页码（默认 1）"
// @Param page_size query int false "每页条数（默认 10，上限 100）"
// @Success 200 {object} response.Response "操作成功"
// @Router /statistics/versions [get]
func (h *Handler) Versions(c *gin.Context) {
	data, err := h.svc.PagedVersions(queryInt(c, `page`), queryInt(c, `page_size`))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, msgServiceUnavailable)
		return
	}
	response.Success(c, "操作成功", data)
}

// Archs 架构分布（分页）。
//
// @Summary 架构分布（分页）
// @Description 按实例数降序返回各 CPU 架构的实例数量；主页取第一页即 Top 10，翻页完整遍历
// @Tags statistics
// @Produce json
// @Param page query int false "页码（默认 1）"
// @Param page_size query int false "每页条数（默认 10，上限 100）"
// @Success 200 {object} response.Response "操作成功"
// @Router /statistics/archs [get]
func (h *Handler) Archs(c *gin.Context) {
	data, err := h.svc.PagedArchs(queryInt(c, `page`), queryInt(c, `page_size`))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, msgServiceUnavailable)
		return
	}
	response.Success(c, "操作成功", data)
}

// Apps 应用安装次数排行（分页）。
//
// @Summary 应用安装次数排行（分页）
// @Description 按安装次数（装着该应用的实例数）降序返回应用列表；主页取第一页即 Top 10，翻页完整遍历
// @Tags statistics
// @Produce json
// @Param page query int false "页码（默认 1）"
// @Param page_size query int false "每页条数（默认 10，上限 100）"
// @Success 200 {object} response.Response "操作成功"
// @Router /statistics/apps [get]
func (h *Handler) Apps(c *gin.Context) {
	data, err := h.svc.PagedApps(queryInt(c, `page`), queryInt(c, `page_size`))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, msgServiceUnavailable)
		return
	}
	response.Success(c, "操作成功", data)
}

// AppCounts 批量查询应用安装次数（主程序商店页按安装次数排序用）。
//
// @Summary 批量查询应用安装次数
// @Description 按应用标识（ident，逗号分隔）返回安装次数；未出现过的应用不在结果里（按 0 处理）
// @Tags statistics
// @Produce json
// @Param idents query string true "应用标识，逗号分隔（单次上限 200 个）"
// @Success 200 {object} response.Response "操作成功"
// @Router /statistics/apps/counts [get]
func (h *Handler) AppCounts(c *gin.Context) {
	idents := splitIdents(c.Query(`idents`))
	data, err := h.svc.AppInstallCounts(idents)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, msgServiceUnavailable)
		return
	}
	response.Success(c, "操作成功", data)
}

// Trend 新增安装趋势。
//
// @Summary 新增安装趋势
// @Description 返回最近 N 天每天新增的安装实例数（缺失的日期补 0）
// @Tags statistics
// @Produce json
// @Param days query int false "天数（默认 30，上限 100）"
// @Success 200 {object} response.Response "操作成功"
// @Router /statistics/trend [get]
func (h *Handler) Trend(c *gin.Context) {
	data, err := h.svc.Trend(queryInt(c, `days`))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, msgServiceUnavailable)
		return
	}
	response.Success(c, "操作成功", data)
}

// splitIdents 拆分逗号分隔的应用标识（去空、去重、限 200 个）。
func splitIdents(raw string) []string {
	const maxIdents = 200
	out := make([]string, 0, 16)
	seen := make(map[string]struct{}, 16)
	for _, item := range strings.Split(raw, `,`) {
		item = strings.TrimSpace(item)
		if strings.Compare(item, ``) == 0 || len(item) > 160 {
			continue
		}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
		if len(out) >= maxIdents {
			break
		}
	}
	return out
}

// queryInt 读取整型查询参数（缺省 / 非法值返回 0，由服务层按默认值兜底）。
func queryInt(c *gin.Context, key string) int {
	value, err := strconv.Atoi(strings.TrimSpace(c.Query(key)))
	if err != nil {
		return 0
	}
	return value
}

// ipLimiter 按 IP 的固定窗口限流（进程内，够用且不引依赖）。
type ipLimiter struct {
	mu     sync.Mutex
	hits   map[string]*limitWindow
	limit  int
	window time.Duration
	lastGC time.Time
}

// limitWindow 单个 IP 的窗口计数。
type limitWindow struct {
	count int   // 窗口内计数
	start int64 // 窗口起点（Unix 秒）
}

// newIPLimiter 创建限流器。
func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{hits: make(map[string]*limitWindow), limit: limit, window: window, lastGC: time.Now()}
}

// allow 判断该 IP 本次请求是否放行（顺带清理过期窗口，避免 map 无限增长）。
func (l *ipLimiter) allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gcLocked(now)
	item := l.hits[ip]
	if item == nil || now.Sub(time.Unix(item.start, 0)) >= l.window {
		l.hits[ip] = &limitWindow{count: 1, start: now.Unix()}
		return true
	}
	if item.count >= l.limit {
		return false
	}
	item.count++
	return true
}

// gcLocked 每分钟清理一次过期窗口（持有锁时调用）。
func (l *ipLimiter) gcLocked(now time.Time) {
	if now.Sub(l.lastGC) < l.window {
		return
	}
	l.lastGC = now
	for key, item := range l.hits {
		if now.Sub(time.Unix(item.start, 0)) >= l.window {
			delete(l.hits, key)
		}
	}
}
