// certificate_crud.go：证书详情/签发/编辑/续期/删除/下载 handler。
// 从 certificate.go 拆出以满足 checkline 单文件行数上限；注解与函数同文件迁移，
// swag 仍可正常解析。
package certificate

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	"cnb.cool/liuyi178/library/response"
)

// View 证书详情。
//
// @Summary 证书详情
// @Description 按 ID 查询证书详情（含有效期与域名列表）
// @Tags certificate
// @Produce json
// @Param id path int true "证书ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Failure 404 {object} response.Response "证书不存在"
// @Router /certificate/{id} [get]
func (h *Handler) View(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	view, err := h.svc.Get(uuid)
	if err != nil {
		if errors.Is(err, sslsvc.ErrNotFound) {
			response.NotFound(c, certError(err))
			return
		}
		respondCertFailure(c, `读取证书失败`, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// Issue 签发私有 CA 证书。
//
// @Summary 签发证书
// @Description 使用面板私有 CA 签发证书
// @Tags certificate
// @Accept json
// @Produce json
// @Param body body certificate.payload true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /certificate [post]
func (h *Handler) Issue(c *gin.Context) {
	var p payload
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if len(p.Domains) == 0 && strings.Compare(p.DomainsText, ``) != 0 {
		p.Domains = splitDomains(p.DomainsText)
	}
	view, err := h.svc.Issue(p.Input)
	if err != nil {
		if errors.Is(err, sslsvc.ErrInvalidInput) || errors.Is(err, sslsvc.ErrConflict) {
			response.BadRequest(c, certError(err))
			return
		}
		respondCertFailure(c, `签发证书失败`, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// Edit 编辑证书。
//
// @Summary 编辑证书
// @Description 按 ID 更新证书备注等信息
// @Tags certificate
// @Accept json
// @Produce json
// @Param id path int true "证书ID"
// @Param body body certificate.payload true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /certificate/{id} [put]
func (h *Handler) Edit(c *gin.Context) {
	var p payload
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if len(p.Domains) == 0 && strings.Compare(p.DomainsText, ``) != 0 {
		p.Domains = splitDomains(p.DomainsText)
	}
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	view, err := h.svc.Update(uuid, p.Input)
	if err != nil {
		switch {
		case errors.Is(err, sslsvc.ErrInvalidInput), errors.Is(err, sslsvc.ErrConflict):
			response.BadRequest(c, certError(err))
		case errors.Is(err, sslsvc.ErrNotFound):
			response.NotFound(c, certError(err))
		default:
			respondCertFailure(c, `更新证书失败`, err)
		}
		return
	}
	response.Success(c, "操作成功", view)
}

// Renew 续期私有 CA 证书。
//
// @Summary 续签证书
// @Description 按 ID 使用私有 CA 续签证书
// @Tags certificate
// @Produce json
// @Param id path int true "证书ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /certificate/{id}/renew [post]
func (h *Handler) Renew(c *gin.Context) {
	var req struct {
		Domains string `json:"domains"` // 逗号分隔的证书域名（定位待手动续期证书）
	}
	_ = c.ShouldBindJSON(&req)
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	view, err := h.svc.Renew(uuid, splitDomains(req.Domains))
	if err != nil {
		switch {
		case errors.Is(err, sslsvc.ErrNotFound):
			response.NotFound(c, certError(err))
		case errors.Is(err, sslsvc.ErrInvalidInput):
			response.BadRequest(c, certError(err))
		default:
			respondCertFailure(c, `续期证书失败`, err)
		}
		return
	}
	response.Success(c, "操作成功", view)
}

// Delete 删除证书。
//
// @Summary 删除证书
// @Description 按 ID 删除证书
// @Tags certificate
// @Produce json
// @Param id path int true "证书ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /certificate/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(uuid); err != nil {
		switch {
		case errors.Is(err, sslsvc.ErrInUse), errors.Is(err, sslsvc.ErrInvalidInput):
			response.BadRequest(c, certError(err))
		case errors.Is(err, sslsvc.ErrNotFound):
			response.NotFound(c, certError(err))
		default:
			respondCertFailure(c, `删除证书失败`, err)
		}
		return
	}
	response.Success(c, "操作成功", nil)
}

// Download 下载证书文件（PEM，不含私钥）。
//
// @Summary 下载证书
// @Description 按 ID 下载证书（zip：证书 + 私钥）
// @Tags certificate
// @Produce json
// @Param id path int true "证书ID"
// @Success 200 {object} string "操作成功"
// @Router /certificate/{id}/download [get]
func (h *Handler) Download(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	certPEM, _, err := h.svc.KeyPair(uuid)
	if err != nil {
		respondCertError(c, err)
		return
	}
	c.Header(`Content-Disposition`, `attachment; filename="gopanel-cert.crt"`)
	c.Data(200, `application/x-pem-file`, []byte(certPEM))
}
