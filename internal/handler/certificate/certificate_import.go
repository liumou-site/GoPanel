// certificate_import.go：证书导入 / 导出（证书 + 私钥合并 PEM）handler。
package certificate

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liuyi178/library/response"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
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
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /certificate/import [post]
func (h *Handler) Import(c *gin.Context) {
	var p payloadImport
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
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
	response.Success(c, "操作成功", view)
}

// Export 导出证书（format=pem 合并 PEM（默认）/ zip 分离文件压缩包 / pfx PKCS#12）。
//
// @Summary 导出证书
// @Description 按 ID 导出证书与私钥：pem=证书链+私钥合并（默认）；zip=cert.pem+key.pem 压缩包；
// @Description pfx=PKCS#12（需 password 参数设置打开密码）。缺少可用私钥时返回 400 并透传原因。
// @Tags certificate
// @Produce json
// @Param id path int true "证书ID"
// @Param format query string false "导出格式：pem（默认）/ zip / pfx"
// @Param password query string false "PFX 打开密码（format=pfx 时必填）"
// @Success 200 {object} string "操作成功"
// @Failure 400 {object} response.Response "参数错误（缺私钥 / 缺密码 / 格式不支持）"
// @Failure 404 {object} response.Response "证书不存在"
// @Router /certificate/{id}/export [get]
func (h *Handler) Export(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	format := strings.TrimSpace(c.Query(`format`))
	if strings.Compare(format, ``) == 0 {
		format = sslsvc.ExportPEM
	}
	data, ext, err := h.svc.Export(uuid, format, c.Query(`password`))
	if err != nil {
		respondCertError(c, err)
		return
	}
	mime := `application/x-pem-file`
	switch ext {
	case `zip`:
		mime = `application/zip`
	case `pfx`:
		mime = `application/x-pkcs12`
	}
	c.Header(`Content-Disposition`, `attachment; filename="`+pemFileName(c)+`.`+ext+`"`)
	c.Data(200, mime, data)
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
