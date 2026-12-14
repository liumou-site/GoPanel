// Package ssh 宿主机 SSH 管理域 gin 路由处理。
//
// 迁移自 backend/handler/ssh.go：REST 风格，
// 语义与旧接口一一对应（状态/重载/公钥 CRUD/生成/私钥 CRUD/守护/root 登录/白名单/登录日志）。
package ssh

import (
	"errors"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"

	"github.com/gin-gonic/gin"

	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
	"cnb.cool/liumou178/GoPanel/internal/service/sshmanager"
	"cnb.cool/liuyi178/library/response"
)

// PrivateKeyIndex 列出目标用户 ~/.ssh 下的私钥。
//
// @Summary SSH 私钥列表
// @Description 返回目标用户 ~/.ssh 目录下的私钥档案（算法、SHA256 指纹、是否加密、是否存在同名公钥）
// @Tags ssh
// @Produce json
// @Param user query string false "目标用户（默认 root）"
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/private-keys [get]
func (h *Handler) PrivateKeyIndex(c *gin.Context) {
	userName := strings.TrimSpace(c.Query("user"))
	list, home, err := sshs.SSHListPrivateKeys(userName)
	if err != nil {
		response.ServerError(c, "读取 SSH 私钥失败: "+sshError(err))
		return
	}
	if list == nil {
		list = []*sshdata.PrivateKey{}
	}
	response.Success(c, "操作成功", sshdata.PrivateKeyListResult{
		List:        list,
		Total:       len(list),
		User:        firstNonEmpty(userName, `root`),
		Home:        home,
		Environment: sshs.SSHEnvironment(),
	})
}

// PrivateKeyCreate 生成密钥对并把私钥落盘到目标用户 ~/.ssh/<name>。
//
// @Summary 创建 SSH 私钥
// @Description 在线生成密钥对并保存私钥（目录 700、文件 600、属主与目标用户一致）。可选设置口令（OpenSSH 加密格式落盘）、同时把公钥写入 authorized_keys；私钥内容仅在本次响应中完整返回
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.CreatePrivateKeyRequest true "私钥参数"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误或私钥名已存在"
// @Router /ssh/private-keys [post]
func (h *Handler) PrivateKeyCreate(c *gin.Context) {
	var req sshdata.CreatePrivateKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	kind := sshdata.KeyType(strings.ToLower(strings.TrimSpace(firstNonEmpty(req.Type, `ed25519`))))
	if !kind.Valid() {
		response.BadRequest(c, "不支持的密钥类型，仅支持 ed25519 / rsa / ecdsa")
		return
	}
	item, key, err := sshs.SSHCreatePrivateKey(sshs.SSHCreatePrivateKeyParams{
		User:       strings.TrimSpace(req.User),
		Name:       strings.TrimSpace(req.Name),
		Kind:       kind,
		Bits:       req.Bits,
		Comment:    strings.TrimSpace(req.Comment),
		Passphrase: req.Passphrase,
		InstallPub: req.ShouldInstallPublicKey(),
	})
	if err != nil {
		if errors.Is(err, sshmanager.ErrInvalidInput) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "创建私钥失败: "+sshError(err))
		return
	}
	response.Success(c, "操作成功", sshdata.PrivateKeyCreateResult{Key: key, Item: item})
}

// PrivateKeyImport 导入已有私钥（手动粘贴 / 文件上传共用入口）。
//
// @Summary 导入 SSH 私钥
// @Description 把用户提供的 PEM 私钥保存到目标用户 ~/.ssh/<name>。未加密私钥自动派生公钥与指纹（也可手动提供公钥）；带口令私钥无法离线解析，仅做 PEM 结构检查后原样保存。可选同步把公钥写入 authorized_keys
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.ImportPrivateKeyRequest true "导入参数"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误、私钥内容无法识别或名称冲突"
// @Router /ssh/private-keys/import [post]
func (h *Handler) PrivateKeyImport(c *gin.Context) {
	var req sshdata.ImportPrivateKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	item, key, err := sshs.SSHImportPrivateKey(sshs.SSHImportPrivateKeyParams{
		User:       strings.TrimSpace(req.User),
		Name:       strings.TrimSpace(req.Name),
		PrivateKey: req.PrivateKey,
		PublicKey:  req.PublicKey,
		Comment:    strings.TrimSpace(req.Comment),
		Passphrase: req.Passphrase,
		InstallPub: req.ShouldInstallPublicKey(),
	})
	if err != nil {
		if errors.Is(err, sshmanager.ErrInvalidInput) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "导入私钥失败: "+sshError(err))
		return
	}
	response.Success(c, "操作成功", sshdata.PrivateKeyCreateResult{Key: key, Item: item})
}

// PrivateKeyDetail 读取私钥详情（含 PEM 私钥内容、同名公钥与托管口令）。
//
// @Summary SSH 私钥详情
// @Description 按名称返回私钥的完整内容（口令已在面板托管时一并解密返回），供复制/下载到客户端使用
// @Tags ssh
// @Produce json
// @Param name path string true "私钥文件名"
// @Param user query string false "目标用户（默认 root）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 404 {object} response.Response "私钥不存在"
// @Router /ssh/private-keys/{name} [get]
func (h *Handler) PrivateKeyDetail(c *gin.Context) {
	item, priv, pub, pass, passSaved, err := sshs.SSHGetPrivateKey(strings.TrimSpace(c.Query("user")), c.Param("name"))
	switch {
	case err == nil:
		response.Success(c, "操作成功", sshdata.PrivateKeyDetailResult{
			Item: item, PrivateKey: priv, PublicKey: pub,
			Passphrase: pass, PassphraseSaved: passSaved,
		})
	case errors.Is(err, sshmanager.ErrNotFound):
		response.NotFound(c, sshError(err))
	case errors.Is(err, sshmanager.ErrInvalidInput):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, "读取私钥失败: "+sshError(err))
	}
}

// PrivateKeyDelete 删除私钥（同名 .pub 一并删除）。
//
// @Summary 删除 SSH 私钥
// @Description 删除目标用户 ~/.ssh 下的指定私钥文件及其同名公钥；authorized_keys 等功能性文件不可通过本接口删除
// @Tags ssh
// @Produce json
// @Param name path string true "私钥文件名"
// @Param user query string false "目标用户（默认 root）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 404 {object} response.Response "私钥不存在"
// @Router /ssh/private-keys/{name} [delete]
func (h *Handler) PrivateKeyDelete(c *gin.Context) {
	err := sshs.SSHDeletePrivateKey(strings.TrimSpace(c.Query("user")), c.Param("name"))
	switch {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case errors.Is(err, sshmanager.ErrNotFound):
		response.NotFound(c, sshError(err))
	case errors.Is(err, sshmanager.ErrInvalidInput):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, "删除私钥失败: "+sshError(err))
	}
}
