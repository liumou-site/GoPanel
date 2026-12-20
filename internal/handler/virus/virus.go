// Package virus 病毒扫描域 gin 路由：引擎状态 / 设置 / 扫描 / 命中 / 隔离区 / 病毒库。
package virus

import (
	"errors"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	virussvc "cnb.cool/liumou178/GoPanel/internal/service/virus"
	"cnb.cool/liuyi178/library/response"
)

// Handler 病毒扫描路由处理器。
type Handler struct {
	svc *virussvc.Service
}

// New 创建处理器。
func New(svc *virussvc.Service) *Handler { return &Handler{svc: svc} }

// Register 注册路由。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/status`, h.Status)
	g.GET(`/settings`, h.GetSettings)
	g.PUT(`/settings`, h.SaveSettings)
	g.POST(`/scan`, h.StartScan)
	g.GET(`/scans`, h.Scans)
	g.GET(`/scans/:id`, h.ScanDetail)
	g.GET(`/findings`, h.Findings)
	g.GET(`/quarantine`, h.Quarantine)
	g.POST(`/quarantine/:id/restore`, h.Restore)
	g.DELETE(`/quarantine/:id`, h.DeleteQuarantine)
	g.POST(`/defs/update`, h.UpdateDefs)
	g.POST(`/defs/upload`, h.UploadDefs)
}

// Status 引擎状态与概览。
//
// @Summary 病毒扫描状态
// @Description ClamAV 引擎探测结果、扫描设置与计数概览
// @Tags virus
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/status [get]
func (h *Handler) Status(c *gin.Context) {
	result, err := h.svc.Status()
	if err != nil {
		httperr.Failure(c, "读取病毒扫描状态失败", err)
		return
	}
	response.Success(c, "操作成功", result)
}

// GetSettings 读取扫描设置。
//
// @Summary 读取扫描设置
// @Tags virus
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/settings [get]
func (h *Handler) GetSettings(c *gin.Context) {
	settings, err := h.svc.Settings()
	if err != nil {
		httperr.Failure(c, "读取病毒扫描设置失败", err)
		return
	}
	response.Success(c, "操作成功", settings)
}

// SaveSettings 保存扫描设置。
//
// @Summary 保存扫描设置
// @Tags virus
// @Accept json
// @Produce json
// @Param body body virus.Setting true "设置项（未提供的字段保持原值）"
// @Success 200 {object} response.Response "操作成功"
// @Router /virus/settings [put]
func (h *Handler) SaveSettings(c *gin.Context) {
	req := &virusdata.SettingsSave{}
	if err := c.ShouldBindJSON(req); err != nil {
		response.BadRequest(c, `参数格式不正确`)
		return
	}
	settings, err := h.svc.SaveSettings(req)
	if err != nil {
		virusError(c, err, `保存病毒扫描设置失败`)
		return
	}
	response.Success(c, "操作成功", settings)
}

// virusError 按业务错误码映射 HTTP 状态。
func virusError(c *gin.Context, err error, fallback string) {
	var coded *berrors.Error
	if errors.As(err, &coded) {
		_ = c.Error(errors.New(coded.Detail()))
		switch coded.Code {
		case berrors.CodeVirusEngineUnavailable:
			response.ErrorResponse(c, 503, coded.Error())
		case berrors.CodeVirusUploadInfected, berrors.CodeVirusUploadOversize, berrors.CodeInvalidInput:
			response.BadRequest(c, coded.Error())
		default:
			httperr.Internal(c, coded)
		}
		return
	}
	httperr.Failure(c, fallback, err)
}
