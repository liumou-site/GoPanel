// 堡垒机主机导入导出：清单解析导入 / ssh_config 或清单导出（zip 打包）。
package bastion

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// maxBastionImportSize 导入清单文件大小上限（256KB）
const maxBastionImportSize = 256 << 10

// bastionImportExtensions 允许上传的清单文件扩展名
var bastionImportExtensions = []string{`.ssh_config`, `.conf`, `.txt`, `.csv`}

// Export 导出受管主机清单（含凭据时需安全码校验）。
//
// @Summary 导出主机清单
// @Description 把筛选范围内的主机导出为 ssh_config 或逐行清单（默认不含凭据；含凭据或私钥时需先通过安全码校验）
// @Tags bastion
// @Produce json
// @Success 200 {object} string "操作成功"
// @Router /bastion/export [get]
func (h *Handler) Export(c *gin.Context) {
	opts := &bastion.ExportOptions{
		Format:            bastion.ExportFormat(strings.ToLower(c.Query("format"))),
		Keyword:           c.Query("keyword"),
		GroupUuid:         c.Query("group_uuid"),
		Status:            c.Query("status"),
		IncludePassword:   formBool(c, "include_password"),
		IncludePrivateKey: formBool(c, "include_private_key"),
		IncludePassphrase: formBool(c, "include_passphrase"),
		SecurityCode:      c.Query("security_code"),
	}
	opts.Normalize()
	if !bastion.ValidExportFormat(opts.Format) {
		response.BadRequest(c, "导出格式不合法（支持 ssh_config 与 inventory）")
		return
	}
	if !h.exportGateCheck(c, opts) {
		return
	}
	result, err := bastion.BastionHostExport(opts)
	if err != nil {
		response.ServerError(c, "导出主机清单失败: "+bastionError(err))
		return
	}
	if strings.Compare(c.Query("download"), ``) != 0 && len(result.Files) <= 1 {
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, result.Name))
		c.Header("Content-Type", `text/plain; charset=utf-8`)
		c.String(200, result.Content)
		return
	}
	if len(result.Files) > 1 {
		payload, zerr := exportZip(result)
		if zerr != nil {
			httperr.Failure(c, "打包导出文件失败", err)
			return
		}
		result.Files = nil
		result.Content = payload
		result.Encoding = `base64`
		result.Name = zipName(result.Name)
	}
	response.Success(c, "操作成功", result)
}

// Import 上传清单并批量导入主机（支持文件上传与直接粘贴两种方式）。
//
// @Summary 导入主机清单
// @Description 上传 ssh_config / txt / csv 清单批量导入主机，可统一指定登录用户与凭据
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/import [post]
func (h *Handler) Import(c *gin.Context) {
	opts, err := importOptions(c)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "导入参数不合法（格式或认证方式不受支持）")
		return
	}
	content, err := importContentFromRequest(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	result, err := bastion.BastionHostImport(content, opts)
	if err != nil {
		if strings.Contains(err.Error(), `解析`) {
			response.BadRequest(c, "未能从清单中解析出主机，请检查文件内容（支持 ssh_config 与逐行清单）")
			return
		}
		httperr.Failure(c, "导入主机失败", err)
		return
	}
	response.Success(c, "操作成功", result)
}

// exportGateCheck 导出凭据前的安全码校验。
func (h *Handler) exportGateCheck(c *gin.Context, opts *bastion.ExportOptions) bool {
	if opts.CredentialFree() || !bastion.SecurityEnabled() {
		return true
	}
	if strings.Compare(opts.SecurityCode, ``) == 0 {
		return h.requireGate(c)
	}
	if !bastion.BastionCheckSecurityCode(opts.SecurityCode) {
		response.ErrorResponse(c, 403, bastionError(bastion.ErrSecurityCodeWrong))
		return false
	}
	bastion.BastionMarkGatePassed(gateSession(c))
	return true
}

// exportZip 把导出结果打包为 zip（base64 文本，前端解码为 .zip 下载）。
func exportZip(result *bastion.BastionExportResult) (string, error) {
	if len(result.Files) == 0 {
		return ``, nil
	}
	buf := &bytes.Buffer{}
	w := zip.NewWriter(buf)
	for _, item := range result.Files {
		entry, cerr := w.Create(item.Name)
		if cerr != nil {
			return ``, cerr
		}
		if _, cerr = entry.Write(item.Content); cerr != nil {
			return ``, cerr
		}
	}
	if err := w.Close(); err != nil {
		return ``, err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// zipName 把建议文件名换算为 zip 文件名。
func zipName(name string) string {
	if strings.Compare(name, ``) == 0 {
		return `bastion-hosts.zip`
	}
	base := name
	if idx := strings.LastIndex(base, `.`); idx > 0 {
		base = base[:idx]
	}
	return base + `.zip`
}

// importOptions 由表单/查询参数构建导入选项。
func importOptions(c *gin.Context) (*bastion.ImportOptions, error) {
	opts := &bastion.ImportOptions{
		Format:        bastion.ImportFormat(strings.ToLower(formValue(c, `format`))),
		GroupMode:     bastion.ImportGroupMode(strings.ToLower(formValue(c, `group_mode`))),
		GroupUuid:     formValue(c, `group_uuid`),
		Username:      formValue(c, `username`),
		AuthType:      strings.ToLower(formValue(c, `auth_type`)),
		Password:      formValue(c, `password`),
		PrivateKey:    formValue(c, `private_key`),
		Passphrase:    formValue(c, `passphrase`),
		Remark:        formValue(c, `remark`),
		OverwriteFlag: formBool(c, `overwrite`),
	}
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	opts.Normalize()
	return opts, nil
}

// importContentFromRequest 支持文件上传（字段 file）与直接粘贴文本（字段 content）。
func importContentFromRequest(c *gin.Context) (string, error) {
	if content := formValue(c, `content`); strings.Compare(content, ``) != 0 {
		return content, nil
	}
	fileSrc, fileHdr, err := c.Request.FormFile(`file`)
	if err != nil {
		return ``, fmt.Errorf(`请选择要导入的清单文件`)
	}
	defer func() { _ = fileSrc.Close() }()
	name := strings.ToLower(fileHdr.Filename)
	if ext := importExtension(name); strings.Compare(ext, ``) != 0 && !isImportExtension(ext) {
		return ``, fmt.Errorf(`不支持的文件类型 %s，请上传 ssh_config 或 txt/csv 清单`, ext)
	}
	if fileHdr.Size > maxBastionImportSize {
		return ``, fmt.Errorf(`清单文件超出大小限制（最大 %d KB）`, maxBastionImportSize>>10)
	}
	raw, err := io.ReadAll(io.LimitReader(fileSrc, maxBastionImportSize))
	if err != nil {
		return ``, fmt.Errorf(`读取清单文件失败`)
	}
	content := strings.TrimSpace(string(raw))
	if strings.Compare(content, ``) == 0 {
		return ``, fmt.Errorf(`清单文件内容为空`)
	}
	return content, nil
}

// importExtension 取文件名扩展名（无扩展名返回空）。
func importExtension(name string) string {
	idx := strings.LastIndex(name, `.`)
	if idx < 0 {
		return ``
	}
	return name[idx:]
}

// isImportExtension 判断扩展名是否在允许清单内。
func isImportExtension(ext string) bool {
	for _, allowed := range bastionImportExtensions {
		if strings.Compare(ext, allowed) == 0 {
			return true
		}
	}
	return false
}

// formValue 读取表单/查询参数（multipart 表单需显式解析）。
func formValue(c *gin.Context, key string) string {
	if form, err := c.MultipartForm(); err == nil && form != nil {
		if values, ok := form.Value[key]; ok && len(values) > 0 {
			return strings.TrimSpace(values[0])
		}
	}
	if v := c.Request.FormValue(key); strings.Compare(v, ``) != 0 {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(c.Query(key))
}

// formBool 解析 Y/N/true 布尔表单值。
func formBool(c *gin.Context, key string) bool {
	v := formValue(c, key)
	return strings.EqualFold(v, `Y`) || strings.EqualFold(v, `TRUE`)
}
