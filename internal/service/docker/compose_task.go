// compose_task.go 编排更新的后台任务化（参考 1Panel 的任务化镜像拉取）。
//
// 勾选「强制拉取新镜像」保存编排时不再同步阻塞 docker compose up：
// YAML 校验通过后创建任务中心任务并立即返回任务 ID，前端弹窗与任务中心
// 轮询任务详情即可看到逐镜像、逐层的实时拉取进度。任务步骤：
//
//  1. 写入编排文件 —— 校验后的内容落盘
//  2. 解析镜像清单 —— docker compose config --format json（失败回退 YAML 直析）
//  3. 拉取镜像 —— Docker Engine API 逐镜像 ImagePull（可经自定义镜像站，见
//     image_pull.go），按层 ID 原地改写进度行
//  4. 重建容器 —— docker compose up -d --force-recreate
package docker

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// composeUpdatePullTimeout 拉取镜像阶段的整体超时（大镜像 + 慢网络放宽）。
const composeUpdatePullTimeout = 30 * time.Minute

// composeConfigTimeout 解析镜像清单（docker compose config）的超时。
const composeConfigTimeout = 60 * time.Second

// composeTaskContext 单次编排更新任务的步骤间共享数据（闭包持有，串行执行无竞态）
type composeTaskContext struct {
	project    string   // 项目名
	content    string   // 校验后的 compose YAML 内容
	configPath string   // 配置文件宿主机路径
	images     []string // 解析出的镜像清单
}

// SaveComposeFileTask 校验并保存编排文件，随后创建「强制拉取镜像更新服务」的
// 后台任务并立即返回任务 ID（弹窗 / 任务中心轮询进度）。
// 同一编排项目已有运行中的更新任务时返回 ErrTaskRunning（防重入）。
func (s *Service) SaveComposeFileTask(project, content string) (*ComposeFileView, string, error) {
	configPath, err := s.prepareComposeSave(project, content)
	if err != nil {
		return nil, ``, err
	}
	tc := &composeTaskContext{project: project, content: content, configPath: configPath}
	id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateComposeUpdate,
		Name:         fmt.Sprintf(`更新编排 [%s]`, project),
		ResourceUuid: project, // 编排项目按项目名唯一，直接作为防重入粒度
	},
		tasksvc.Step{Name: `写入编排文件`, Fn: taskStepWriteCompose(tc)},
		tasksvc.Step{Name: `解析镜像清单`, Fn: taskStepResolveImages(tc)},
		tasksvc.Step{Name: `拉取镜像`, Fn: taskStepPullImages(tc, s)},
		tasksvc.Step{Name: `重建容器`, Fn: taskStepRecreate(tc)},
	)
	if err != nil {
		return nil, ``, err
	}
	view := &ComposeFileView{Name: project, ConfigFile: configPath, Content: content, TaskId: id}
	return view, id, nil
}

// taskStepWriteCompose 写入编排文件（任务内落盘：防重入拒绝时不会误写文件）
func taskStepWriteCompose(tc *composeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if err := os.WriteFile(tc.configPath, []byte(tc.content), 0o600); err != nil {
			return fmt.Errorf(`写入编排文件失败: %v`, err)
		}
		r.Logf(`编排文件已写入：%s`, tc.configPath)
		return nil
	}
}

// taskStepResolveImages 解析编排引用的镜像清单：
// docker compose config --format json 优先（含 .env 插值），
// 失败时回退直接解析 YAML 文本（不插值，适用于字面量镜像名）。
func taskStepResolveImages(tc *composeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		images, err := composeConfigImages(tc.configPath)
		if err != nil {
			r.Logf(`docker compose config 解析失败（%v），回退 YAML 直析`, err)
			images, err = composeYAMLImages(tc.content)
			if err != nil {
				return fmt.Errorf(`解析镜像清单失败: %v`, err)
			}
		}
		if len(images) == 0 {
			r.Logf(`编排未引用任何镜像（可能全部为本地构建），跳过拉取`)
			return nil
		}
		tc.images = images
		r.Logf(`共 %d 个镜像：%s`, len(images), strings.Join(images, `, `))
		return nil
	}
}

// taskStepPullImages 逐镜像拉取（带逐层实时进度）。
// 拉取失败但本地已有同名镜像时沿用本地镜像继续（与 1Panel 行为一致）；
// 本地也没有才判定任务失败。
func taskStepPullImages(tc *composeTaskContext, s *Service) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if len(tc.images) == 0 {
			r.Logf(`无镜像需要拉取，跳过`)
			return nil
		}
		cli, err := s.Client()
		if err != nil {
			return err
		}
		pullCtx, cancel := context.WithTimeout(ctx, composeUpdatePullTimeout)
		defer cancel()
		for i, image := range tc.images {
			r.Logf(`（%d/%d）拉取镜像：%s`, i+1, len(tc.images), image)
			if err := pullViaMirror(pullCtx, cli, image, r); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				exists, existErr := imageExists(pullCtx, cli, image)
				if existErr == nil && exists {
					r.Logf(`⚠ 拉取失败（%v），使用本地已有镜像继续`, err)
					continue
				}
				return fmt.Errorf(`拉取镜像 %s 失败，引擎原始响应：%v`, image, err)
			}
		}
		return nil
	}
}

// taskStepRecreate 重建容器：docker compose up -d --force-recreate
// （镜像已由上一步拉好，不再带 --pull always 重复拉取）
func taskStepRecreate(tc *composeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		out, err := newComposeRunner().runInTask(ctx, composeUpTimeout, composeUpArgv(tc.configPath), r)
		for _, line := range splitLogLines(out) {
			r.Logf(`%s`, line)
		}
		if err != nil {
			return fmt.Errorf(`重建容器失败: %v`, err)
		}
		r.SetResult(`编排 [%s] 已更新：镜像拉取并重建容器完成`, tc.project)
		return nil
	}
}
