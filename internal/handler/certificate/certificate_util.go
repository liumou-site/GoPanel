// certificate_util.go：证书域参数解析与错误翻译工具函数。
// 从 certificate.go 拆出以满足 checkline 单文件行数上限。
package certificate

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	"cnb.cool/liuyi178/library/response"
)

// certError 把证书服务错误翻译为统一提示。
func certError(err error) string {
	switch {
	case errors.Is(err, sslsvc.ErrNotFound):
		return `证书不存在，请刷新后重试`
	case errors.Is(err, sslsvc.ErrConflict):
		return `证书名称已存在`
	case errors.Is(err, sslsvc.ErrInUse):
		return `该证书已被反向代理站点引用，请先解除引用`
	case errors.Is(err, sslsvc.ErrInvalidInput):
		return `参数不合法（名称与至少一个域名必填，密钥位数支持 2048/3072/4096）`
	}
	return err.Error()
}

// respondCertError 导出/下载类接口的错误映射：
// 404=证书不存在；400=缺私钥等参数问题（透传服务层具体原因，如
// 「手工导入的证书缺少可用私钥，请重新导入」）；其余 500。
func respondCertError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sslsvc.ErrNotFound):
		response.NotFound(c, `证书不存在，请刷新后重试`)
	case errors.Is(err, sslsvc.ErrInvalidInput):
		response.BadRequest(c, err.Error())
	default:
		httperr.Internal(c, err)
	}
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
