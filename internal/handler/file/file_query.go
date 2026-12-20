// file_query.go 文件管理读接口：根目录信息 / 目录浏览 / 文件内容 / 容量统计 / 定位。
package file

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// Info 文件管理根目录信息（前端用于展示「当前管理范围」与只读提示）。
//
// @Summary 文件管理根目录信息
// @Description 返回文件管理器的根目录、名称与是否只读
// @Tags file
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/info [get]
func (h *Handler) Info(c *gin.Context) {
	info, err := h.svc.Info()
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", info)
}

// List 目录浏览。
//
// @Summary 目录浏览
// @Description 列出指定相对路径下的文件与子目录，支持关键字过滤与排序
// @Tags file
// @Produce json
// @Param path query string false "相对路径（默认根目录）"
// @Param keyword query string false "名称关键字"
// @Param sort_by query string false "排序字段：name/size/mod_time"
// @Param desc query bool false "是否降序"
// @Param show_hidden query bool false "是否显示隐藏文件"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/list [get]
func (h *Handler) List(c *gin.Context) {
	view, err := h.svc.List(queryParams(c))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// ReadContent 读取文本文件内容。
//
// @Summary 读取文件内容
// @Description 读取文本文件内容（超限截断，二进制文件拒绝）
// @Tags file
// @Produce json
// @Param path query string true "相对文件路径"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/content [get]
func (h *Handler) ReadContent(c *gin.Context) {
	path := c.Query(`path`)
	if strings.Compare(path, ``) == 0 {
		response.BadRequest(c, "path 参数不能为空")
		return
	}
	view, err := h.svc.Read(readParams(c, path))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// Usage 目录容量统计。
//
// @Summary 目录容量统计
// @Description 递归统计指定路径的字节数、文件数与目录数
// @Tags file
// @Produce json
// @Param path query string false "相对路径（默认根目录）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/usage [get]
func (h *Handler) Usage(c *gin.Context) {
	usage, err := h.svc.Usage(c.Query(`path`))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", usage)
}

// Locate 把绝对路径反向定位为「相对文件管理根目录」的路径。
//
// 用途：Docker 编排管理页点「文件管理」跳转时，把编排目录绝对路径换算成文件管理路径。
//
// @Summary 定位绝对路径
// @Description 将宿主机绝对路径换算为文件管理器的相对路径，越界时返回 400
// @Tags file
// @Produce json
// @Param abs query string true "宿主机绝对路径"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/file/locate [get]
func (h *Handler) Locate(c *gin.Context) {
	abs := c.Query(`abs`)
	if strings.Compare(abs, ``) == 0 {
		response.BadRequest(c, "abs 参数不能为空")
		return
	}
	rel, err := h.svc.Locate(abs)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", filedata.FilePathResponse{Path: rel})
}
