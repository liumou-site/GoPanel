// container_more.go 容器「更多」操作接口：重命名 / 提交为镜像。
package container

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/response"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// ContainerRename 容器重命名（新名称重复或非法时拒绝）。
//
// @Summary 重命名容器
// @Description 校验新名称合法性与占用后执行引擎改名；运行中的容器同样支持
// @Tags container
// @Produce json
// @Param id query string true "容器 ID 或名称"
// @Param name query string true "新容器名（字母数字开头，仅含字母数字 _ . -）"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "名称为空 / 不合法 / 已被占用"
// @Router /manager/container/container_rename [post]
func (h *Handler) ContainerRename(c *gin.Context) {
	id, name := c.Query(`id`), c.Query(`name`)
	if err := h.svc.RenameContainer(id, name); err != nil {
		response.BadRequest(c, "重命名容器失败: "+err.Error())
		return
	}
	h.svc.RenameContainerEgress(id, name)
	response.OK(c, gin.H{"name": name})
}

// ContainerCommitRequest 提交容器为镜像请求体。
type ContainerCommitRequest struct {
	ID      string `json:"id"`      // 容器 ID 或名称
	Repo    string `json:"repo"`    // 镜像仓库名（可含 registry 前缀）
	Tag     string `json:"tag"`     // 标签（缺省 latest）
	Author  string `json:"author"`  // 作者（可选）
	Comment string `json:"comment"` // 提交说明（可选）
}

// ContainerCommit 提交容器为镜像（等效 docker commit，可能较耗时）。
//
// @Summary 提交容器为镜像
// @Description 把容器当前文件系统状态提交为新镜像，返回镜像 ID；大容器耗时较长
// @Tags container
// @Accept json
// @Produce json
// @Param body body ContainerCommitRequest true "容器 ID 与目标镜像名"
// @Success 200 {object} response.Body "返回 {image_id}"
// @Failure 400 {object} response.Body "参数缺失"
// @Router /manager/container/container_commit [post]
func (h *Handler) ContainerCommit(c *gin.Context) {
	var req ContainerCommitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	imageID, err := h.svc.CommitContainer(&containersvc.CommitContainerRequest{
		ID:      req.ID,
		Repo:    req.Repo,
		Tag:     req.Tag,
		Author:  req.Author,
		Comment: req.Comment,
	})
	if err != nil {
		response.BadRequest(c, "提交容器为镜像失败: "+err.Error())
		return
	}
	response.OK(c, gin.H{"image_id": imageID})
}
