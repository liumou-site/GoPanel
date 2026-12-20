// artifact.go 任务的导出产物下载：按任务记录中的服务端路径流式返回。
package task

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/imageexport"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liumou178/GoPanel/internal/service/taskartifact"
	"cnb.cool/liuyi178/library/response"
)

// artifactManageable 任务产物路径是否可下载：镜像导出归档（imageexport 目录）
// 或任务产物目录（taskartifact）里的文件。
func artifactManageable(path string) bool {
	return imageexport.Contains(path) || taskartifact.Contains(path)
}

// DownloadTicket 为已完成任务签发短时效下载票据。
//
// @Summary 签发任务产物下载票据
// @Description 登录态调用，返回 2 分钟有效的下载票据；前端再用票据走浏览器原生下载
// @Tags task
// @Produce json
// @Param id path string true "任务ID"
// @Success 200 {object} response.Response "操作成功（data.ticket / data.expires_at）"
// @Failure 404 {object} response.Response "任务不存在或产物已过期"
// @Router /tasks/{id}/download_ticket [post]
func (h *Handler) DownloadTicket(c *gin.Context) {
	id, ok := taskParam(c)
	if !ok {
		return
	}
	m, err := h.svc.Get(id)
	if err != nil {
		response.NotFound(c, "任务不存在")
		return
	}
	if strings.Compare(m.Status, taskdata.StatusSuccess) != 0 || strings.Compare(m.ArtifactPath, ``) == 0 || !artifactManageable(m.ArtifactPath) {
		response.NotFound(c, "该任务没有可下载的产物")
		return
	}
	if info, statErr := os.Stat(m.ArtifactPath); statErr != nil || !info.Mode().IsRegular() {
		response.NotFound(c, "导出文件已过期或不存在（默认保留 24 小时）")
		return
	}
	ticket, expires, err := tasksvc.IssueDownloadTicket(id)
	if err != nil {
		httperr.Failure(c, "签发下载票据失败", err)
		return
	}
	response.Success(c, "操作成功", taskdata.DownloadTicketResponse{Ticket: ticket, ExpiresAt: expires})
}

// Download 凭票据下载任务产物（公开路由，票据由登录态接口签发）。
//
// @Summary 下载任务产物
// @Description 凭 task_id + ticket 下载任务产物（镜像 tar / LXC rootfs 归档 /
// @Description 离线安装组合包 / 备份包等）；产物默认保留 24 小时，过期或任务删除后返回 404
// @Tags task
// @Produce octet-stream
// @Param id path string true "任务ID"
// @Param ticket query string true "下载票据（POST /tasks/{id}/download_ticket 获取）"
// @Success 200 {object} string "文件下载"
// @Failure 401 {object} response.Response "票据无效或过期"
// @Failure 404 {object} response.Response "产物已过期或任务不存在"
// @Router /tasks/{id}/download [get]
func (h *Handler) Download(c *gin.Context) {
	id, ok := taskParam(c)
	if !ok {
		return
	}
	taskID, valid := tasksvc.ResolveDownloadTicket(c.Query(`ticket`))
	if !valid || strings.Compare(taskID, id) != 0 {
		response.ErrorResponse(c, http.StatusUnauthorized, "下载票据无效或已过期，请重新发起下载")
		return
	}
	m, err := h.svc.Get(id)
	if err != nil {
		response.NotFound(c, "任务不存在")
		return
	}
	if strings.Compare(m.Status, taskdata.StatusSuccess) != 0 {
		response.BadRequest(c, "任务尚未成功完成，无法下载")
		return
	}
	if strings.Compare(m.ArtifactPath, ``) == 0 || !artifactManageable(m.ArtifactPath) {
		response.NotFound(c, "该任务没有可下载的产物")
		return
	}
	info, err := os.Stat(m.ArtifactPath)
	if err != nil || !info.Mode().IsRegular() {
		response.NotFound(c, "导出文件已过期或不存在（默认保留 24 小时）")
		return
	}
	name, contentType := artifactDownloadMeta(m.ArtifactPath)
	c.Header(`Content-Disposition`,
		`attachment; filename="`+name+"\"; filename*=UTF-8''"+url.PathEscape(name))
	c.Header(`Content-Type`, contentType)
	c.File(m.ArtifactPath) // 大文件交给 net/http 流式发送
}

// artifactDownloadMeta 由产物路径决定下载文件名与 Content-Type：
// 任务产物目录里的友好命名产物直接还原磁盘上的规范文件名；
// 旧镜像导出归档（imageexport 目录的 UUID.tar）沿用时间戳命名兜底。
func artifactDownloadMeta(path string) (string, string) {
	base := filepath.Base(filepath.Clean(path))
	name := taskartifact.DownloadName(path)
	if !taskartifact.Contains(path) && imageexport.Contains(path) {
		name = fmt.Sprintf(`gopanel-image-%s.tar`, time.Now().Format(`20060102-150405`))
	}
	switch {
	case strings.HasSuffix(base, `.tar.gz`), strings.HasSuffix(base, `.tgz`):
		return name, `application/gzip`
	case strings.HasSuffix(base, `.zip`):
		return name, `application/zip`
	case strings.HasSuffix(base, `.tar`):
		return name, `application/x-tar`
	default:
		return name, `application/octet-stream`
	}
}
