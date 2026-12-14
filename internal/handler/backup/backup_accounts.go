// backup_accounts.go 备份账号接口：CRUD 与连通性测试。
package backup

import (
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liuyi178/library/response"

	"github.com/gin-gonic/gin"
)

// Accounts 账号列表。
//
// @Summary 备份账号列表
// @Description 返回全部备份账号（凭据脱敏）
// @Tags backup
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/accounts [get]
func (h *Handler) Accounts(c *gin.Context) {
	rows, err := h.svc.ListAccounts(nil)
	if err != nil {
		fail(c, `查询备份账号`, err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// AccountCreate 新增账号。
//
// @Summary 新增备份账号
// @Description 新增 S3 兼容对象存储账号（凭证加密入库）
// @Tags backup
// @Accept json
// @Produce json
// @Param body body backupdata.AccountCreate true "账号信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/accounts [post]
func (h *Handler) AccountCreate(c *gin.Context) {
	var req backupdata.AccountCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	view, err := h.svc.CreateAccount(&req)
	if err != nil {
		fail(c, `新增备份账号`, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// AccountUpdate 修改账号。
//
// @Summary 修改备份账号
// @Description 修改账号配置（凭据传空表示保持不变）
// @Tags backup
// @Accept json
// @Produce json
// @Param id path int true "账号 ID"
// @Param body body backupdata.AccountUpdate true "账号信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/accounts/{id} [put]
func (h *Handler) AccountUpdate(c *gin.Context) {
	var req backupdata.AccountUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	req.Id = pathID(c)
	if err := h.svc.UpdateAccount(&req); err != nil {
		fail(c, `修改备份账号`, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// AccountDelete 删除账号。
//
// @Summary 删除备份账号
// @Description 删除账号（内置本地账号不可删除）
// @Tags backup
// @Produce json
// @Param id path int true "账号 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/accounts/{id} [delete]
func (h *Handler) AccountDelete(c *gin.Context) {
	if err := h.svc.DeleteAccount(pathID(c)); err != nil {
		fail(c, `删除备份账号`, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// AccountTest 测试已保存账号连通性。
//
// @Summary 测试账号连通性
// @Description 对已保存账号执行连通性测试并回写状态
// @Tags backup
// @Produce json
// @Param id path int true "账号 ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/accounts/{id}/test [post]
func (h *Handler) AccountTest(c *gin.Context) {
	result, err := h.svc.TestAccount(pathID(c))
	if err != nil {
		fail(c, `测试连通性`, err)
		return
	}
	response.Success(c, "操作成功", result)
}

// AccountTestForm 测试表单中的账号（未保存）。
//
// @Summary 测试表单账号连通性
// @Description 保存前先测试表单中的连接参数
// @Tags backup
// @Accept json
// @Produce json
// @Param body body backupdata.AccountCreate true "账号信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /backup/accounts/test [post]
func (h *Handler) AccountTestForm(c *gin.Context) {
	var req backupdata.AccountCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	result, err := h.svc.TestAccountForm(&req)
	if err != nil {
		fail(c, `测试连通性`, err)
		return
	}
	response.Success(c, "操作成功", result)
}
