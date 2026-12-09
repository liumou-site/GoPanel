// container_more.go 容器「更多」操作：重命名 / 提交为镜像（对齐 1Panel
// 容器列表的更多菜单主干能力）。
package container

import (
	"fmt"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// containerCommitTimeout 提交镜像可能涉及大量层数据落盘，单独放宽超时。
const containerCommitTimeout = 300 * time.Second

// RenameContainer 重命名容器：新名称合法性与占用校验后执行引擎改名。
func (s *Service) RenameContainer(id, newName string) error {
	newName = strings.TrimSpace(newName)
	if strings.Compare(id, ``) == 0 || strings.Compare(newName, ``) == 0 {
		return fmt.Errorf(`容器 ID 与新名称不能为空`)
	}
	if len(newName) > containerNameMaxLen || !containerNamePattern.MatchString(newName) {
		return fmt.Errorf(`容器名不合法（字母数字开头，仅含字母数字 _ . -，最长 %d 字符）`, containerNameMaxLen)
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := s.clientForRef(id)
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	// 重名提前拦截：引擎的报错信息不直观
	if _, err := cli.ContainerInspect(ctx, newName, client.ContainerInspectOptions{}); err == nil {
		return fmt.Errorf(`容器名 %s 已被占用`, newName)
	}
	if _, err := cli.ContainerRename(ctx, id, client.ContainerRenameOptions{NewName: newName}); err != nil {
		logger.Error(`重命名容器失败`, zap.String(`id`, id), zap.String(`name`, newName), zap.Error(err))
		return err
	}
	logger.Info(`重命名容器成功`, zap.String(`id`, id), zap.String(`name`, newName))
	s.InvalidateInfo()
	return nil
}

// CommitContainerRequest 提交容器为镜像的入参。
type CommitContainerRequest struct {
	ID      string `json:"id"`      // 容器 ID 或名称
	Repo    string `json:"repo"`    // 镜像仓库名（必填，可含 registry 前缀）
	Tag     string `json:"tag"`     // 标签（缺省 latest）
	Author  string `json:"author"`  // 作者（可选）
	Comment string `json:"comment"` // 提交说明（可选）
}

// CommitContainer 把容器的当前文件系统状态提交为新镜像（等效 docker commit）。
func (s *Service) CommitContainer(req *CommitContainerRequest) (string, error) {
	req.ID = strings.TrimSpace(req.ID)
	req.Repo = strings.TrimSpace(req.Repo)
	req.Tag = strings.TrimSpace(req.Tag)
	if strings.Compare(req.ID, ``) == 0 || strings.Compare(req.Repo, ``) == 0 {
		return ``, fmt.Errorf(`容器 ID 与镜像仓库名不能为空`)
	}
	if strings.Compare(req.Tag, ``) == 0 {
		req.Tag = `latest`
	}
	ctx, cancel := withTimeout(containerCommitTimeout)
	defer cancel()
	cli, err := s.clientForRef(req.ID)
	if err != nil {
		return ``, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.ContainerCommit(ctx, req.ID, client.ContainerCommitOptions{
		Reference: fmt.Sprintf(`%s:%s`, req.Repo, req.Tag),
		Author:    req.Author,
		Comment:   req.Comment,
	})
	if err != nil {
		logger.Error(`提交容器为镜像失败`, zap.String(`id`, req.ID), zap.Error(err))
		return ``, err
	}
	logger.Info(`提交容器为镜像成功`, zap.String(`id`, req.ID), zap.String(`image`, req.Repo+`:`+req.Tag))
	s.InvalidateInfo()
	return res.ID, nil
}
