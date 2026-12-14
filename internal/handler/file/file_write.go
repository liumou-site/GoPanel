// file_write.go 文件管理写接口：新建 / 重命名 / 删除 / 复制 / 移动 / 压缩 / 解压 / 权限 / 保存内容。
package file

import (
	"github.com/gin-gonic/gin"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
	"cnb.cool/liuyi178/library/response"
)

// SaveContent 保存文本文件内容。
//
// @Summary 保存文件内容
// @Description 将文本内容写回文件（文件不存在时创建）
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.WriteRequest true "路径与内容"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/content [put]
func (h *Handler) SaveContent(c *gin.Context) {
	var req filedata.WriteRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: path 不能为空")
		return
	}
	view, err := h.svc.Write(filedata.WriteParams{Path: req.Path, Content: req.Content, Encoding: `utf-8`})
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}

// Mkdir 新建目录。
//
// @Summary 新建目录
// @Description 在指定相对路径创建目录（父目录必须已存在）
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.MkdirRequest true "目录路径"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/mkdir [post]
func (h *Handler) Mkdir(c *gin.Context) {
	var req filedata.MkdirRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: path 不能为空")
		return
	}
	result, err := h.svc.Mkdir(req.Path)
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}

// Create 新建空文件。
//
// @Summary 新建文件
// @Description 在指定相对路径创建空文件
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.CreateRequest true "文件路径"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/create [post]
func (h *Handler) Create(c *gin.Context) {
	var req filedata.CreateRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: path 不能为空")
		return
	}
	result, err := h.svc.Create(req.Path)
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}

// Rename 重命名。
//
// @Summary 重命名
// @Description 重命名文件或目录（仅允许同级改名）
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.RenameRequest true "原路径与新名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/rename [post]
func (h *Handler) Rename(c *gin.Context) {
	var req filedata.RenameRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: path 与 name 不能为空")
		return
	}
	result, err := h.svc.Rename(filedata.TargetParams(req))
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}

// Delete 批量删除。
//
// @Summary 批量删除
// @Description 删除文件或目录（目录递归），逐项返回成功与失败清单
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.DeleteRequest true "路径列表"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/delete [post]
func (h *Handler) Delete(c *gin.Context) {
	var req filedata.DeleteRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: paths 不能为空")
		return
	}
	result, err := h.svc.Delete(req.Paths)
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}

// Copy 批量复制。
//
// @Summary 批量复制
// @Description 把若干路径复制到目标目录（overwrite=false 时重名跳过）
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.TransferRequest true "源列表与目标目录"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/copy [post]
func (h *Handler) Copy(c *gin.Context) {
	var req filedata.TransferRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: paths 不能为空")
		return
	}
	result, err := h.svc.Copy(filedata.TransferParams(req))
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}

// Move 批量移动。
//
// @Summary 批量移动
// @Description 把若干路径移动到目标目录（跨设备自动回退为复制 + 删除）
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.TransferRequest true "源列表与目标目录"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/move [post]
func (h *Handler) Move(c *gin.Context) {
	var req filedata.TransferRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: paths 不能为空")
		return
	}
	result, err := h.svc.Move(filedata.TransferParams(req))
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}

// Chmod 修改权限。
//
// @Summary 修改权限
// @Description 批量修改权限（八进制，如 755；recursive 时目录递归）
// @Tags file
// @Accept json
// @Produce json
// @Param body body filedata.ChmodRequest true "路径列表与权限值"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/chmod [post]
func (h *Handler) Chmod(c *gin.Context) {
	var req filedata.ChmodRequest
	if !bind(c, &req) {
		response.BadRequest(c, "参数错误: paths 与 mode 不能为空")
		return
	}
	result, err := h.svc.Chmod(filedata.ChmodParams(req))
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}
