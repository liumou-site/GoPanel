// 镜像导入：上传归档落临时文件后创建后台导入任务。
package container

import (
	"errors"
	"io"
	"os"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// maxImageArchiveBytes 镜像归档上传上限（2 GiB）。
const maxImageArchiveBytes = 2 << 30

// ImageImport 上传镜像归档并创建后台导入任务。
//
// 为什么不再同步导：归档可达 2GiB、引擎侧解包常见数分钟，而前端请求超时
// 只有 15 秒 —— 同步接口只会「前端报超时、引擎还在 load」，用户重复上传。
// 现在上传流先落临时文件（不进内存），随后返回 task_id：
// 加载进度由任务日志文件（<task_id>_docker.task）实时提供。
//
// @Summary 导入镜像（后台任务）
// @Description 上传镜像 tar 包（落临时文件）后创建后台导入任务并返回 task_id，
// @Description 引擎加载输出逐行写任务日志，前端读日志文件即可看到实时进度
// @Tags container
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "镜像归档（.tar / .tar.gz / .tgz / .tar.zst）"
// @Param endpoint formData string false "目标引擎端点；留空使用当前默认引擎"
// @Success 200 {object} response.Response "操作成功（返回 task_id）"
// @Failure 409 {object} response.Response "已有导入任务进行中"
// @Router /manager/container/image_import [post]
func (h *Handler) ImageImport(c *gin.Context) {
	file, err := c.FormFile(`file`)
	if err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "请选择要导入的镜像归档文件")
		return
	}
	if file.Size > maxImageArchiveBytes {
		response.BadRequest(c, "镜像归档超过 2GiB 上限")
		return
	}
	src, err := file.Open()
	if err != nil {
		response.ServerError(c, "读取上传文件失败")
		return
	}
	defer func() { _ = src.Close() }()

	// 归档先落临时文件：后台任务按需流式读给引擎，不把上 GB 的包放进内存
	tmp, tmpPath, err := containersvc.NewStagedArchive(file.Filename)
	if err != nil {
		response.ServerError(c, "创建临时文件失败: "+err.Error())
		return
	}
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		response.ServerError(c, "保存上传文件失败: "+err.Error())
		return
	}
	_ = tmp.Close()

	staged := containersvc.StagedArchive{Path: tmpPath, Name: file.Filename}
	taskID, err := h.svc.ImportImageTask(staged, c.PostForm(`endpoint`))
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskFileStartResponse{TaskID: taskID, File: file.Filename})
	case errors.Is(err, containersvc.ErrUnsupportedArchive):
		response.BadRequest(c, "仅支持 .tar / .tar.gz / .tgz / .tar.zst 归档")
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "已有镜像导入任务进行中，请等待其完成")
	default:
		response.ServerError(c, "创建导入任务失败: "+err.Error())
	}
}
