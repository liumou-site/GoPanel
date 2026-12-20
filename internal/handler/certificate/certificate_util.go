// certificate_util.go：证书域参数解析与错误翻译工具函数。
// 从 certificate.go 拆出以满足 checkline 单文件行数上限。
package certificate

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	"cnb.cool/liuyi178/library/response"
)

// certError 把证书服务错误翻译为统一提示。
// 哨兵错误只有在没有附带具体原因时才使用默认文案；包装错误保留服务层给出的实际原因。
func certError(err error) string {
	switch {
	case errors.Is(err, sslsvc.ErrNotFound):
		return `证书不存在，请刷新后重试`
	case errors.Is(err, sslsvc.ErrConflict):
		return `证书名称已存在`
	case errors.Is(err, sslsvc.ErrInUse):
		return `该证书已被反向代理站点引用，请先解除引用`
	case errors.Is(err, sslsvc.ErrInvalidInput):
		return detailedCertError(err, sslsvc.ErrInvalidInput, `参数不合法（名称与至少一个域名必填，密钥位数支持 2048/3072/4096）`)
	}
	return httperr.Reason(err)
}

// detailedCertError 错误文案优先透传实际原因；仅裸哨兵错误回退到默认提示。
func detailedCertError(err, sentinel error, fallback string) string {
	if err == nil {
		return fallback
	}
	msg := strings.TrimSpace(httperr.Reason(err))
	if msg == "" || (sentinel != nil && msg == sentinel.Error()) {
		return fallback
	}
	return msg
}

// respondCertError 导出/下载类接口的错误映射：
// 404=证书不存在；400=缺私钥等参数问题（透传服务层具体原因）；其余 500 同样透传实际原因。
func respondCertError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sslsvc.ErrNotFound):
		response.NotFound(c, certError(err))
	case errors.Is(err, sslsvc.ErrInvalidInput):
		response.BadRequest(c, certError(err))
	default:
		respondCertFailure(c, `读取证书失败`, err)
	}
}

// respondCertFailure 记录完整错误并向前端透传后端实际失败原因。
// 证书域返回给管理员的失败原因需要能直接定位问题（权限、磁盘、CA、厂商配置等），
// 不能统一吞成「服务内部错误」。
func respondCertFailure(c *gin.Context, action string, err error) {
	// 统一经 httperr 脱敏：保留权限不足/磁盘空间不足/CA 配置错误等原因，但不暴露实际磁盘路径。
	httperr.Failure(c, action, err)
}

// splitDomains 拆分逗号/空白分隔的域名输入。
func splitDomains(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == ';' || r == '\n'
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if field = strings.TrimSpace(field); strings.Compare(field, ``) != 0 {
			out = append(out, field)
		}
	}
	return out
}

// atoi 解析分页查询参数（非法输入回退 0，由 QueryRequest.Normalize 兜默认值）。
// ID 解析统一走 internal/handler/params（严格 ParseUint，非法即 400）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}
