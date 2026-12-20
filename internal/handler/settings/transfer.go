// transfer.go 系统配置（面板设置）导入导出接口。
//
// 三个端点，对应「先看差异、再决定应用」的两阶段流程：
//   - GET  /transfer/export   导出配置包（JSON 附件，可直接保存/传阅）
//   - POST /transfer/preview  上传配置包 → 逐项差异（只读，不写库、不改系统）
//   - POST /transfer/import   上传配置包 + 选中项 → 应用（逐项如实报成功/失败）
//
// 导入只覆盖面板设置；config.toml 的白名单类配置与凭据类设置刻意不在包内，
// 原因随包回显（见 service/settings 的 Excluded）。
package settings

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liuyi178/library/response"
)

// registerTransfer 注册配置导入导出路由（需登录）。
func (h *Handler) registerTransfer(g *gin.RouterGroup) {
	g.GET(`/transfer/export`, h.TransferExport)
	g.POST(`/transfer/preview`, h.TransferPreview)
	g.POST(`/transfer/import`, h.TransferImport)
}

// TransferExport 导出当前面板设置。
//
// @Summary 导出系统配置
// @Description 导出可迁移的面板设置（访问地址 / 自定义 DNS / 登录背景 / 时间同步 / 镜像站）为 JSON 附件；不含业务数据、凭据类设置与 config.toml 白名单
// @Tags settings
// @Produce json
// @Success 200 {object} settingsdata.TransferDoc "配置包（附件下载）"
// @Router /manager/settings/transfer/export [get]
func (h *Handler) TransferExport(c *gin.Context) {
	doc := settingssvc.TransferExport()
	c.Header(`Content-Disposition`, fmt.Sprintf(`attachment; filename="%s%s.json"`,
		settingsdata.TransferFileNamePrefix, time.Now().Format(`20060102-150405`)))
	c.JSON(http.StatusOK, doc)
}

// TransferPreview 预览配置包与本机的差异（只读）。
//
// @Summary 预览导入差异
// @Description 上传配置包后逐项比对本机当前值，给出「可导入 / 与本机一致 / 跳过（含原因）」，不写库、不改系统
// @Tags settings
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "此前导出的 gopanel-settings-*.json"
// @Success 200 {object} response.Response "操作成功（返回逐项差异）"
// @Failure 400 {object} response.Response "配置包非法或版本不匹配"
// @Router /manager/settings/transfer/preview [post]
func (h *Handler) TransferPreview(c *gin.Context) {
	raw, ok := readTransferUpload(c)
	if !ok {
		return
	}
	plan, err := settingssvc.TransferPreview(raw)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", plan)
}

// TransferImport 应用配置包中选中的配置项。
//
// @Summary 导入系统配置
// @Description 应用选中的配置项（复用各设置组自身的校验与保存；失败的项逐条返回原因，不影响其它项）
// @Tags settings
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "此前导出的 gopanel-settings-*.json"
// @Param keys formData string false "要应用的配置项（逗号分隔；留空表示全部）"
// @Success 200 {object} response.Response "操作成功（返回已应用 / 未应用明细）"
// @Failure 400 {object} response.Response "配置包非法或配置项未知"
// @Router /manager/settings/transfer/import [post]
func (h *Handler) TransferImport(c *gin.Context) {
	raw, ok := readTransferUpload(c)
	if !ok {
		return
	}
	result, err := settingssvc.TransferApply(raw, splitTransferKeys(c.PostForm(`keys`)))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}

// readTransferUpload 读取上传的配置包：优先 multipart 文件，其次 JSON 请求体。
//
// 同时支持两种形态的原因：网页端走 multipart（与其它上传一致），
// 自动化 / 脚本直接 POST JSON 更省事。
func readTransferUpload(c *gin.Context) ([]byte, bool) {
	if strings.HasPrefix(c.GetHeader(`Content-Type`), `application/json`) {
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, settingsdata.TransferMaxBytes+1))
		if err != nil {
			_ = c.Error(err)
			response.BadRequest(c, `读取请求体失败`)
			return nil, false
		}
		if len(raw) > settingsdata.TransferMaxBytes {
			response.BadRequest(c, `配置文件过大`)
			return nil, false
		}
		return raw, true
	}
	fh, err := c.FormFile(`file`)
	if err != nil {
		response.BadRequest(c, `请选择要导入的配置包（gopanel-settings-*.json）`)
		return nil, false
	}
	if fh.Size > settingsdata.TransferMaxBytes {
		response.BadRequest(c, fmt.Sprintf(`配置包过大（上限 %d 字节）`, settingsdata.TransferMaxBytes))
		return nil, false
	}
	src, err := fh.Open()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "读取上传文件失败", err)
		return nil, false
	}
	defer func() { _ = src.Close() }()
	raw, err := io.ReadAll(io.LimitReader(src, settingsdata.TransferMaxBytes+1))
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "读取上传文件失败", err)
		return nil, false
	}
	if len(raw) > settingsdata.TransferMaxBytes {
		response.BadRequest(c, `配置文件过大`)
		return nil, false
	}
	return raw, true
}

// splitTransferKeys 拆分「要应用的配置项」表单字段（逗号分隔，允许空白）。
func splitTransferKeys(raw string) []string {
	out := []string{}
	for _, item := range strings.Split(raw, `,`) {
		if key := strings.TrimSpace(item); strings.Compare(key, ``) != 0 {
			out = append(out, key)
		}
	}
	return out
}
