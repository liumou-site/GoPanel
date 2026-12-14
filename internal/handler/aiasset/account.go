package aiasset

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liuyi178/library/response"
)

// AccountList 账户列表（含最近一次连接状态与余额）。
//
// @Summary AI 平台账户列表
// @Description 密钥仅脱敏展示；状态与余额来自最近一次检测/查询
// @Tags aiasset
// @Produce json
// @Param keyword query string false "名称/模型/备注关键字"
// @Param platform_uuid query string false "平台 UUID"
// @Param verified_only query bool false "仅已验证账户"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/accounts [get]
func (h *Handler) AccountList(c *gin.Context) {
	query := &aiassetdata.AccountQuery{
		Keyword: c.Query(`keyword`), PlatformUuid: c.Query(`platform_uuid`),
	}
	if strings.Compare(c.Query(`verified_only`), ``) != 0 {
		query.VerifiedOnly, _ = strconv.ParseBool(c.Query(`verified_only`))
	}
	views, err := h.svc.ListAccounts(query)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", views)
}

// AccountSave 新增或编辑账户。
//
// @Summary 保存 AI 平台账户
// @Description API Key 加密落库，留空沿用已保存密钥；关键字段变更后需重新验证
// @Tags aiasset
// @Accept json
// @Produce json
// @Param body body aiassetdata.SaveAccountRequest true "账户信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/accounts [post]
func (h *Handler) AccountSave(c *gin.Context) {
	req := &aiassetdata.SaveAccountRequest{}
	if !bindJSON(c, req) {
		return
	}
	view, err := h.svc.SaveAccount(req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// AccountDelete 删除账户。
//
// @Summary 删除 AI 平台账户
// @Description 被运维助手或已安装应用绑定时拒绝删除
// @Tags aiasset
// @Produce json
// @Param uuid path string true "账户 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/accounts/{uuid} [delete]
func (h *Handler) AccountDelete(c *gin.Context) {
	if err := h.svc.DeleteAccount(c.Param(`uuid`)); err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// AccountVerify 检测连接并标记账户已验证。
//
// @Summary 验证 AI 平台账户
// @Description 调用平台模型清单接口检测连通性与密钥有效性，通过后可被应用安装绑定
// @Tags aiasset
// @Produce json
// @Param uuid path string true "账户 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/accounts/{uuid}/verify [post]
func (h *Handler) AccountVerify(c *gin.Context) {
	view, err := h.svc.VerifyAccount(c.Param(`uuid`))
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}
