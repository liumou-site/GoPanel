// container_commit_task.go 容器提交为镜像的后台任务化。
//
// 为什么任务化：docker commit 要把容器可写层打平成新的镜像层，大容器
// （数据库、构建产物常驻）耗时可达分钟级，同步 HTTP 请求容易被前端 15 秒
// 超时打断且没有进度。改为后台任务后立即返回任务 ID，过程日志实时可见。
package container

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// CommitContainerTask 创建「提交容器为镜像」后台任务，立即返回任务 ID。
// 入参校验在创建任务前同步执行，参数缺失直接报错不进任务中心。
func (s *Service) CommitContainerTask(req *CommitContainerRequest) (string, error) {
	req.ID = strings.TrimSpace(req.ID)
	req.Repo = strings.TrimSpace(req.Repo)
	if strings.Compare(req.ID, ``) == 0 || strings.Compare(req.Repo, ``) == 0 {
		return ``, fmt.Errorf(`容器 ID 与镜像仓库名不能为空`)
	}
	if strings.Compare(req.Tag, ``) == 0 {
		req.Tag = `latest`
	}
	ref := fmt.Sprintf(`%s:%s`, req.Repo, req.Tag)
	display := fmt.Sprintf(`提交镜像 [%s → %s]`, req.ID, ref)
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateContainerCommit,
		Name:         display,
		ResourceUuid: commitTaskResource(req.ID, ref),
		// 中途取消只意味着引擎端提交中断，不会留下半成品镜像
		ForceStop: true,
	}, tasksvc.Step{Name: `提交容器文件系统为新镜像`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		imageID, err := s.CommitContainer(&CommitContainerRequest{
			ID: req.ID, Repo: req.Repo, Tag: req.Tag, Author: req.Author, Comment: req.Comment,
		})
		if err != nil {
			return err
		}
		r.SetResult(`已提交为镜像 %s（ID: %s）`, ref, imageID)
		return nil
	}})
}

// commitTaskResource 防重入资源键（同容器同目标镜像同时只允许一个提交任务）。
func commitTaskResource(id, ref string) string {
	sum := sha256.Sum256([]byte("commit\x00" + id + "\x00" + ref))
	return `container-commit-` + hex.EncodeToString(sum[:8])
}
