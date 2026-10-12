// Package assetpack 资产包（JSON）导入导出 gin 路由。
package assetpack

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/model/assetpack"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	assetpacksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/assetpack"
)

// 资产包上传大小上限（8MB）。
const maxPackageSize = 8 << 20

// Handler 资产包路由处理器。
type Handler struct {
	svc *assetpacksvc.Service
}

// New 创建资产包处理器。
func New(svc *assetpacksvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`export`, h.Export)
	g.POST(`validate`, h.Validate)
	g.POST(`import`, h.Import)
}

// Export 导出全部资产为 JSON 资产包。
//
// @Summary 导出资产包
// @Description 导出全部资产（含 uuid 引用）为 JSON 资产包，默认下载文件
// @Tags assetpack
// @Produce json
// @Success 200 {object} assetpack.Package "操作成功"
// @Router /assetpack/export [get]
func (h *Handler) Export(c *gin.Context) {
	pkg, err := h.svc.Export()
	if err != nil {
		response.ServerError(c, "导出资产包失败: "+err.Error())
		return
	}
	if c.Query("download") == `true` || c.Query("download") == `` {
		name := fmt.Sprintf(`gopanel-assets-%s.json`, time.Now().Format(`20060102-150405`))
		c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
		c.Header("Content-Type", `application/json; charset=utf-8`)
		raw, _ := json.MarshalIndent(pkg, ``, `  `)
		c.String(200, string(raw))
		return
	}
	response.OK(c, pkg)
}

// Validate 校验资产包引用完整性（不落库）。
//
// @Summary 校验资产包
// @Description 校验被引用 uuid 是否在包内或库内
// @Tags assetpack
// @Accept json
// @Produce json
// @Param body body assetpack.Package true "资产包"
// @Success 200 {object} assetpack.Report "操作成功"
// @Router /assetpack/validate [post]
func (h *Handler) Validate(c *gin.Context) {
	pkg, err := h.readPackage(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	report, err := h.svc.Validate(pkg)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, report)
}

// Import 校验并按 uuid 幂等导入资产包。
//
// @Summary 导入资产包
// @Description 引用校验通过后按 uuid 幂等 upsert；overwrite=true 时更新已存在记录
// @Tags assetpack
// @Accept json
// @Produce json
// @Param overwrite query bool false "uuid 冲突时更新"
// @Param dry_run query bool false "仅校验不落库"
// @Param body body assetpack.Package true "资产包"
// @Success 200 {object} assetpack.Report "操作成功"
// @Router /assetpack/import [post]
func (h *Handler) Import(c *gin.Context) {
	pkg, err := h.readPackage(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	opts := &assetpack.ImportOptions{
		DryRun:    c.Query("dry_run") == `true`,
		Overwrite: c.Query("overwrite") == `true`,
	}
	report, err := h.svc.Import(pkg, opts)
	if err != nil {
		response.ServerError(c, "导入资产包失败: "+err.Error())
		return
	}
	response.OK(c, report)
}

// readPackage 从请求体（JSON）或上传文件（字段 file）读取资产包。
func (h *Handler) readPackage(c *gin.Context) (*assetpack.Package, error) {
	raw, err := h.readRaw(c)
	if err != nil {
		return nil, err
	}
	pkg := &assetpack.Package{}
	if err := json.Unmarshal(raw, pkg); err != nil {
		return nil, fmt.Errorf(`资产包不是合法 JSON：%v`, err)
	}
	if pkg.Kind != assetpack.PackageKind {
		return nil, fmt.Errorf(`非法的资产包：kind 应为 %q`, assetpack.PackageKind)
	}
	return pkg, nil
}

// readRaw 读取请求原始字节，支持上传文件字段 file 与原生 JSON 请求体。
func (h *Handler) readRaw(c *gin.Context) ([]byte, error) {
	if file, _, err := c.Request.FormFile(`file`); err == nil {
		defer func() { _ = file.Close() }()
		return io.ReadAll(io.LimitReader(file, maxPackageSize))
	}
	body := io.LimitReader(c.Request.Body, maxPackageSize)
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf(`读取资产包失败`)
	}
	if strings.TrimSpace(string(raw)) == `` {
		return nil, fmt.Errorf(`资产包内容为空`)
	}
	return raw, err
}
