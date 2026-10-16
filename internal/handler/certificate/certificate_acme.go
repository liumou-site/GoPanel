// 证书域 ACME 签发/续期、CA 下载与自动续签设置。
package certificate

import (
	"errors"
	"strings"

	certificatedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/certificate"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	sslsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/ssl"
	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"
)

// IssueACME 云平台签发证书（ACME DNS-01）——创建后台任务并立即返回任务 ID。
//
// @Summary ACME 自动签发证书
// @Description 创建后台签发任务并立即返回 task_id；前端轮询 /tasks/{id} 查看步骤、进度与日志。
// @Description DNS-01 需要等待 DNS 生效（可达数分钟），同步请求会被前端超时打断，故一律后台执行
// @Tags certificate
// @Accept json
// @Produce json
// @Param body body certificate.payload true "请求体"
// @Success 200 {object} response.Body "操作成功（data.task_id 为后台任务 ID）"
// @Failure 400 {object} response.Body "参数错误 / 证书名重复 / 同一证书已有任务在执行"
// @Router /certificate/acme [post]
func (h *Handler) IssueACME(c *gin.Context) {
	in := &sslsvc.ACMEInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if len(in.Domains) == 0 {
		var raw struct {
			DomainsText string `json:"domains_text"` // 换行分隔的域名列表（回读兼容旧前端）
		}
		_ = c.ShouldBindJSON(&raw)
		in.Domains = splitDomains(raw.DomainsText)
	}
	taskID, err := h.svc.IssueACMETask(in)
	if err != nil {
		switch {
		case errors.Is(err, tasksvc.ErrTaskRunning):
			response.BadRequest(c, err.Error())
		case respondCodedError(c, err):
			// 带业务错误码（DNS 账号不存在 / 已停用等）：文案由 service 层给出
		case errors.Is(err, sslsvc.ErrNotFound), errors.Is(err, sslsvc.ErrDNSAccountRequired),
			errors.Is(err, sslsvc.ErrInvalidInput), errors.Is(err, sslsvc.ErrConflict),
			errors.Is(err, sslsvc.ErrInvalidDomainsForACME):
			response.BadRequest(c, acmeCertError(err))
		default:
			response.ServerError(c, "创建签发任务失败: "+err.Error())
		}
		return
	}
	response.OK(c, gin.H{"task_id": taskID})
}

// RenewACME 续期云平台证书——创建后台任务并立即返回任务 ID。
//
// @Summary ACME 续签证书
// @Description 创建后台续期任务并立即返回 task_id；同一证书已有运行中任务时返回 400
// @Tags certificate
// @Produce json
// @Param id path int true "证书ID"
// @Success 200 {object} response.Body "操作成功（data.task_id 为后台任务 ID）"
// @Router /certificate/{id}/renew-acme [post]
func (h *Handler) RenewACME(c *gin.Context) {
	var req struct {
		Domains string `json:"domains"` // 逗号分隔的证书域名（变更覆盖域名时传入）
	}
	_ = c.ShouldBindJSON(&req)
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	taskID, err := h.svc.RenewACMETask(uuid, splitDomains(req.Domains))
	if err != nil {
		switch {
		case errors.Is(err, tasksvc.ErrTaskRunning):
			response.BadRequest(c, err.Error())
		case errors.Is(err, sslsvc.ErrNotFound):
			response.NotFound(c, certError(err))
		case respondCodedError(c, err):
			// 带业务错误码（DNS 账号被删 / 停用等）：文案由 service 层给出
		case errors.Is(err, sslsvc.ErrInvalidInput), errors.Is(err, sslsvc.ErrInvalidDomainsForACME):
			response.BadRequest(c, acmeCertError(err))
		default:
			response.ServerError(c, "创建续期任务失败: "+err.Error())
		}
		return
	}
	response.OK(c, gin.H{"task_id": taskID})
}

// CADownload 下载私有 CA 根证书。
//
// @Summary 下载私有 CA 证书
// @Description 下载面板私有 CA 根证书（PEM）
// @Tags certificate
// @Produce json
// @Success 200 {object} string "操作成功"
// @Router /certificate/ca [get]
func (h *Handler) CADownload(c *gin.Context) {
	pem, err := sslsvc.CACertPEM()
	if err != nil {
		response.ServerError(c, "读取私有 CA 根证书失败: "+err.Error())
		return
	}
	c.Header(`Content-Disposition`, `attachment; filename="gopanel-ca.crt"`)
	c.Data(200, `application/x-pem-file`, pem)
}

// CAs 支持的 CA（签发通道）列表。
//
// provider 参数用于按厂商过滤：选阿里云账号时只回阿里云自有证书服务 + 官方 CA，
// 别家云厂商的通道不会出现在候选里 —— 从源头杜绝「选 A 家接口、用 B 家凭据」。
//
// @Summary CA 列表（可按厂商过滤）
// @Description 返回可选的证书签发通道；provider 非空时只返回该厂商自有证书服务与官方 CA
// @Tags certificate
// @Produce json
// @Param provider query string false "DNS 账号厂商（alidns/dnspod/cloudflare/huaweicloud/namesilo）"
// @Success 200 {object} response.Body "操作成功"
// @Router /certificate/cas [get]
func (h *Handler) CAs(c *gin.Context) {
	if provider := strings.TrimSpace(c.Query(`provider`)); provider != `` {
		list := certificatedata.CAsForProvider(provider)
		response.OK(c, certificatedata.CAListResult{List: list, Total: len(list)})
		return
	}
	response.OK(c, certificatedata.CAListResult{List: certificatedata.CAs, Total: len(certificatedata.CAs)})
}

// RenewSettings 读取自动续签设置。
//
// @Summary 续签设置查询
// @Description 查询证书自动续签设置
// @Tags certificate
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /certificate/renew-settings [get]
func (h *Handler) RenewSettings(c *gin.Context) {
	response.OK(c, sslsvc.NewRenewSettingsView(sslsvc.RenewSettingsGet(), sslsvc.RenewNodeLabel()))
}

// RenewSettingsSave 保存自动续签设置（以当前值为基线，仅覆盖显式传入字段）。
//
// @Summary 保存续签设置
// @Description 保存证书自动续签设置（开关与提前天数）
// @Tags certificate
// @Accept json
// @Produce json
// @Param body body sslsvc.RenewSettings true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /certificate/renew-settings [post]
func (h *Handler) RenewSettingsSave(c *gin.Context) {
	current := sslsvc.RenewSettingsGet()
	settings := &sslsvc.RenewSettings{
		Enabled:         current.Enabled,
		BeforeDays:      current.BeforeDays,
		RetryEnabled:    current.RetryEnabled,
		IntervalMinutes: current.IntervalMinutes,
	}
	var req struct {
		Enabled         *string `json:"enabled"`          // 自动续期总开关（on/off）
		RetryEnabled    *string `json:"retry_enabled"`    // 失败自动重试开关（on/off）
		BeforeDays      int     `json:"before_days"`      // 到期前多少天触发续期
		IntervalMinutes int     `json:"interval_minutes"` // 重试间隔（分钟）
	}
	_ = c.ShouldBindJSON(&req)
	if req.Enabled != nil {
		settings.Enabled = parseSwitch(*req.Enabled)
	}
	if req.RetryEnabled != nil {
		settings.RetryEnabled = parseSwitch(*req.RetryEnabled)
	}
	if req.BeforeDays != 0 {
		settings.BeforeDays = req.BeforeDays
	}
	if req.IntervalMinutes > 0 {
		settings.IntervalMinutes = req.IntervalMinutes
	}
	if settings.BeforeDays != sslsvc.RenewBefore3Days && settings.BeforeDays != sslsvc.RenewBefore7Days {
		response.BadRequest(c, "续签节点仅支持到期前 3 天或 7 天")
		return
	}
	saved, err := sslsvc.RenewSettingsUpdate(settings)
	if err != nil {
		response.ServerError(c, "保存自动续签设置失败: "+err.Error())
		return
	}
	response.OK(c, sslsvc.NewRenewSettingsView(saved, sslsvc.RenewNodeLabel()))
}

// RenewCheck 立即执行一轮到期检查与续签。
//
// @Summary 手动触发续签检查
// @Description 立即执行一次证书续签检查并返回结果
// @Tags certificate
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /certificate/renew-check [post]
func (h *Handler) RenewCheck(c *gin.Context) {
	renewed := sslsvc.GlobalRenewer.RunOnce()
	response.OK(c, certificatedata.RenewResult{Renewed: renewed, Label: sslsvc.RenewNodeLabel()})
}

// respondCodedError 处理带业务错误码的失败：写日志详情 + 400 回码文案。
//
// 返回 true 表示已响应。与 respondCertError 的分工：后者按哨兵错误分状态码
// （404 vs 400），本函数只管「有码就用码的文案」—— 码是给用户看的
// 「为什么 + 怎么办」，不该再被拼上「创建签发任务失败: 」这类前缀。
func respondCodedError(c *gin.Context, err error) bool {
	var coded *berrors.Error
	if !errors.As(err, &coded) {
		return false
	}
	_ = c.Error(errors.New(coded.Detail()))
	response.BadRequest(c, coded.Error())
	return true
}

// acmeCertError 云平台签发相关错误的统一提示。
func acmeCertError(err error) string {
	switch {
	case errors.Is(err, sslsvc.ErrDNSAccountRequired):
		return `请先在 DNS 页配置云平台 DNS 账号，并在证书上选择用于 DNS-01 验证的账号`
	case errors.Is(err, sslsvc.ErrInvalidDomainsForACME):
		return `云平台签发仅支持域名（不支持 IP），请调整覆盖域名`
	}
	return err.Error()
}

// parseSwitch 解析开关值：兼容 on/off、true/false、1/0。
func parseSwitch(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case `on`, `true`, `1`, `yes`:
		return true
	default:
		return false
	}
}
