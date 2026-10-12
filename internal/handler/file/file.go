// Package file 文件管理域 gin 路由处理。
//
// 契约对齐前端 frontend/management/src/api/file.ts：
//
//	GET  /manager/file/info            文件管理根目录信息
//	GET  /manager/file/list            目录浏览
//	GET  /manager/file/content         读取文本文件
//	PUT  /manager/file/content         保存文本文件
//	GET  /manager/file/download        下载文件（单文件）
//	GET  /manager/file/archive         下载目录 / 多选（打包 ZIP）
//	POST /manager/file/upload          上传文件（支持分片追加）
//	GET  /manager/file/locate          把绝对路径反向定位为相对路径（编排页跳转用）
//	GET  /manager/file/usage           目录容量统计
//	POST /manager/file/mkdir           新建目录
//	POST /manager/file/create          新建空文件
//	POST /manager/file/rename          重命名
//	POST /manager/file/delete          批量删除
//	POST /manager/file/copy            批量复制
//	POST /manager/file/move            批量移动
//	POST /manager/file/compress        压缩
//	POST /manager/file/extract         解压
//	POST /manager/file/chmod           修改权限
//
// 分层约定（见 internal/handler/doc.go）：handler 只解析参数、调 service、输出响应。
// 文件上传 / 下载涉及流式 IO，按职责拆到 file_transfer.go。
package file

import (
	"github.com/gin-gonic/gin"

	filesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/file"
)

// Handler 文件管理域路由处理器。
type Handler struct {
	svc *filesvc.Service // 文件管理业务服务（目录浏览/读写/上传下载/压缩解压）
}

// New 创建文件管理处理器（不传时使用共享实例）。
func New(svc *filesvc.Service) *Handler {
	if svc == nil {
		svc = filesvc.Svc
	}
	return &Handler{svc: svc}
}

// Register 注册路由（需登录 + 安全入口校验）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`info`, h.Info)
	g.GET(`list`, h.List)
	g.GET(`content`, h.ReadContent)
	g.PUT(`content`, h.SaveContent)
	g.GET(`usage`, h.Usage)
	g.GET(`locate`, h.Locate)

	g.GET(`download`, h.Download)
	g.GET(`archive`, h.DownloadArchive)
	g.POST(`upload`, h.Upload)

	g.POST(`mkdir`, h.Mkdir)
	g.POST(`create`, h.Create)
	g.POST(`rename`, h.Rename)
	g.POST(`delete`, h.Delete)
	g.POST(`copy`, h.Copy)
	g.POST(`move`, h.Move)
	g.POST(`compress`, h.Compress)
	g.POST(`extract`, h.Extract)
	g.POST(`chmod`, h.Chmod)
}
