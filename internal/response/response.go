// Package response 标准统一 API 响应封装（gin 版）。
//
// 响应结构参照 NNIPMS 项目（pkg/response/base.go）的标准信封对齐：
//
//		{code, message, data, timestamp, request_id}
//
//	  - code 与 HTTP 状态码一致（200 成功，4xx/5xx 业务失败）；
//	  - timestamp 为服务器毫秒时间戳，便于前后端时钟对账；
//	  - request_id 来自 middleware.RequestID()（透传或生成），
//	    前端把接口报错与后端结构化日志按同一 id 关联排查；
//	  - 错误响应按 NNIPMS 口径分级记录日志：4xx WARN（正常业务场景）、
//	    5xx ERROR（需要调查的问题），并附 method / path / request_id。
//
// 列表响应为 {list, total, page, size}（经 data 字段输出，ListEnvelope 为
// swagger 文档模型）。
package response

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
)

// Body 标准统一响应体（对齐 NNIPMS pkg/response 的 Response 结构）。
type Body struct {
	Code      int         `json:"code" example:"200"`   // 状态码（与 HTTP 状态码一致）
	Message   string      `json:"message"`              // 消息
	Data      interface{} `json:"data,omitempty"`       // 数据
	Timestamp int64       `json:"timestamp"`            // 服务器时间戳（毫秒）
	RequestID string      `json:"request_id,omitempty"` // 请求追踪 ID
}

// ListData 列表响应数据。
type ListData struct {
	// List 当前页记录列表
	List interface{} `json:"list"`
	// Total 符合条件的总记录数
	Total int64 `json:"total"`
	// Page 当前页码（从 1 起）
	Page int `json:"page"`
	// Size 每页条数
	Size int `json:"size"`
}

// ListEnvelope 分页列表响应（Swagger 文档模型）。
//
// 仅用于接口注解：实际返回结构与 ListData 一致
// （List() 以 Body{data: ListData{...}} 输出，见 ListParams）。
type ListEnvelope struct {
	// Code 业务状态码（与 HTTP 状态码一致）
	Code int `json:"code"`
	// Message 提示消息
	Message string `json:"message"`
	// Data 分页列表数据
	Data ListData `json:"data"`
}

// newBody 构造标准信封：填充毫秒时间戳与请求追踪 ID。
func newBody(c *gin.Context, code int, message string, data interface{}) Body {
	return Body{
		Code:      code,
		Message:   message,
		Data:      data,
		Timestamp: time.Now().UnixMilli(),
		RequestID: requestid.FromContext(c),
	}
}

// logError 错误响应分级日志（对齐 NNIPMS ErrorResponse 口径）：
// 5xx ERROR（需要调查）、4xx WARN（正常业务场景）、其余 INFO。
//
// 日志除 method / path / request_id 外，还附带 client_ip、user_agent 与
// detail（gin 错误链中最深一条错误的真实原因）：handler 在返回
// 「参数错误」等对外统一文案前用 c.Error(err) 挂载根因，这里统一带出，
// 避免出现只有「参数错误」四个字无从排障的日志。
func logError(c *gin.Context, code int, message string) {
	fields := []zap.Field{
		zap.Int(`code`, code),
		zap.String(`message`, message),
		zap.String(`request_id`, requestid.FromContext(c)),
	}
	if c != nil && c.Request != nil {
		fields = append(fields, zap.String(`method`, c.Request.Method))
		if c.Request.URL != nil {
			fields = append(fields, zap.String(`path`, c.Request.URL.Path))
		}
		fields = append(fields, zap.String(`client_ip`, c.ClientIP()))
		if ua := c.Request.UserAgent(); strings.Compare(ua, "") != 0 {
			if len(ua) > 200 {
				ua = ua[:200]
			}
			fields = append(fields, zap.String(`user_agent`, ua))
		}
		if detail := ginErrorDetail(c); strings.Compare(detail, "") != 0 {
			fields = append(fields, zap.String(`detail`, detail))
		}
	}
	switch {
	case code >= 500:
		logger.Error(`API错误`, fields...)
	case code >= 400:
		logger.Warn(`API错误`, fields...)
	default:
		logger.Info(`API响应`, fields...)
	}
}

// ginErrorDetail 取 gin 错误链中最后一条（最深一层根因）的错误文本。
func ginErrorDetail(c *gin.Context) string {
	if c == nil || len(c.Errors) == 0 {
		return ""
	}
	return c.Errors[len(c.Errors)-1].Err.Error()
}

// OK 成功响应（HTTP 200，code=200）。
func OK(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, newBody(c, http.StatusOK, "ok", data))
}

// List 分页列表响应。
func List(c *gin.Context, params *ListParams) {
	OK(c, ListData{List: params.List, Total: params.Total, Page: params.Page, Size: params.Size})
}

// BadRequest 参数错误（HTTP 400）。
func BadRequest(c *gin.Context, message string) {
	Error(c, http.StatusBadRequest, message)
}

// NotFound 资源不存在（HTTP 404）。
func NotFound(c *gin.Context, message string) {
	Error(c, http.StatusNotFound, message)
}

// Conflict 资源冲突（HTTP 409）。
func Conflict(c *gin.Context, message string) {
	Error(c, http.StatusConflict, message)
}

// ServerError 服务器内部错误（HTTP 500）。
func ServerError(c *gin.Context, message string) {
	Error(c, http.StatusInternalServerError, message)
}

// Error 自定义状态码错误响应（HTTP 状态码 = code，
// 并按状态码分级记录 API 错误日志，见 logError）。
func Error(c *gin.Context, status int, message string) {
	logError(c, status, message)
	c.JSON(status, newBody(c, status, message, nil))
}

// ListParams 分页列表响应参数。
type ListParams struct {
	// List 当前页记录列表
	List interface{} `json:"list"`
	// Total 符合条件的总记录数
	Total int64 `json:"total"`
	// Page 当前页码（从 1 起）
	Page int `json:"page"`
	// Size 每页条数
	Size int `json:"size"`
}
