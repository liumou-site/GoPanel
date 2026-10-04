// certificate_import.go：证书导入 / 导出（证书 + 私钥合并 PEM）handler。
package certificate

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/handler/params"
	"cnb.cool/liumou.site/GoPanel/internal/response"
	sslsvc "cnb.cool/liumou.site/GoPanel/internal/service/ssl"
)

// payloadImport 导入请求体。
type payloadImport struct {
	Name    string `json:"name"`     // 证书名称（唯一，作为导出文件名）
	CertPEM string `json:"cert_pem"` // 证书 PEM（可含中间证书链，允许混入私钥块）
	KeyPEM  string `json:"key_pem"`  // 私钥 PEM（PKCS8 / PKCS1 / EC 明文，允许混入证书块）
	Remark  string `json:"remark"`   // 备注
}

// Import 手工导入证书。
//
// @Summary 导入证书
// @Description 手工导入第三方/商业证书（粘贴证书与私钥 PEM，自动校验二者匹配，来源记为手工导入）
// @Tags certificate
// @Accept json
// @Produce json
// @Param body body certificate.payloadImport true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误"
// @Router /certificate/import [post]
func (h *Handler) Import(c *gin.Context) {
	var p payloadImport
	if err := c.ShouldBindJSON(&p); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	view, err := h.svc.Import(&sslsvc.ImportInput{
		Name:    p.Name,
		CertPEM: p.CertPEM,
		KeyPEM:  p.KeyPEM,
		Remark:  p.Remark,
	})
	if err != nil {
		if errors.Is(err, sslsvc.ErrInvalidInput) || errors.Is(err, sslsvc.ErrConflict) {
			response.BadRequest(c, importCertError(err))
			return
		}
		response.ServerError(c, "导入证书失败: "+importCertError(err))
		return
	}
	response.OK(c, view)
}

// Export 导出证书与私钥（合并 PEM，可直接再导入本面板或 Nginx 等使用）。
//
// @Summary 导出证书
// @Description 按 ID 导出证书与私钥（合并 PEM：证书链在前、私钥在后）
// @Tags certificate
// @Produce json
// @Param id path int true "证书ID"
// @Success 200 {object} string "操作成功"
// @Failure 404 {object} response.Body "证书不存在"
// @Router /certificate/{id}/export [get]
func (h *Handler) Export(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	certPEM, keyPEM, err := h.svc.KeyPair(uuid)
	if err != nil {
		response.NotFound(c, certError(err))
		return
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(certPEM, "\n"))
	b.WriteString("\n")
	b.WriteString(keyPEM)
	c.Header(`Content-Disposition`, `attachment; filename="`+pemFileName(c)+`.pem"`)
	c.Data(200, `application/x-pem-file`, []byte(b.String()))
}

// pemFileName 由证书名称推导安全的下载文件名（非法字符替换为下划线）
func pemFileName(c *gin.Context) string {
	name := c.Query("name")
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return `gopanel-cert`
	}
	return b.String()
}

// importCertError 导入相关错误的统一提示。
func importCertError(err error) string {
	if errors.Is(err, sslsvc.ErrConflict) {
		return `证书名称已存在`
	}
	if errors.Is(err, sslsvc.ErrInvalidInput) {
		return err.Error()
	}
	return err.Error()
}
