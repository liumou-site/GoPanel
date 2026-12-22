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
//
// 「快捷重建」复用同一任务链但不写 YAML：勾选拉取时执行步骤 2~4，
// 不勾选时仅执行步骤 4（见 RecreateComposeTask）。
package container

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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
	project    string            // 项目名
	content    string            // 校验后的 compose YAML 内容
	configPath string            // 配置文件宿主机路径
	target     EngineTarget      // 目标引擎（compose CLI 与镜像拉取都落到该端点）
	images     []string          // 解析出的镜像清单
	variables  map[string]string // 创建时配置的变量（写入项目目录 .env）
	// strictPull 更新路径为 true：拉取失败不得回退本地旧镜像，必须先拉取成功
	// 才能重建容器。创建编排仍允许安装语义的本地兜底。
	strictPull bool
}

// composeTaskKey 任务防重入粒度：同名项目在不同引擎上互不阻塞。
func composeTaskKey(endpoint, project string) string {
	if endpoint == `` {
		return project
	}
	return endpoint + `::` + project
}

// startUpdateTask 创建「编排更新」后台任务并立即返回任务 ID。
// 保存并更新 / 快捷重建两条链路共用：任务类型、项目名防重入粒度保持一致。
func (s *Service) startUpdateTask(project, name string, steps ...tasksvc.Step) (string, error) {
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateComposeUpdate,
		Name:         name,
		ResourceUuid: project, // 编排项目按项目名唯一，直接作为防重入粒度
		OnFinish: func(*taskdata.Task) {
			Svc.InvalidateInfo()
		},
	}, steps...)
}

// SaveComposeFileTask 校验并保存编排文件，随后创建「强制拉取镜像更新服务」的
// 后台任务并立即返回任务 ID（弹窗 / 任务中心轮询进度）。
// 同一编排项目已有运行中的更新任务时返回 ErrTaskRunning（防重入）。
func (s *Service) SaveComposeFileTask(project, content string) (*ComposeFileView, string, error) {
	return s.SaveComposeFileTaskAt(project, content, ``)
}

// SaveComposeFileTaskAt 在指定引擎上保存编排文件并创建更新任务。
func (s *Service) SaveComposeFileTaskAt(project, content, endpoint string) (*ComposeFileView, string, error) {
	target, err := composeTarget(endpoint)
	if err != nil {
		return nil, ``, err
	}
	configPath, err := s.prepareComposeSave(project, content, endpoint)
	if err != nil {
		return nil, ``, err
	}
	tc := &composeTaskContext{project: project, content: content, configPath: configPath,
		target: target, strictPull: true}
	id, err := s.startUpdateTask(composeTaskKey(target.Endpoint, project), fmt.Sprintf(`更新编排 [%s]`, project),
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

// RecreateComposeTask 快捷重建编排：不修改编排 YAML，创建后台任务并立即返回任务 ID。
// pull=true 时先解析镜像清单并逐镜像拉取，再 docker compose up -d --force-recreate；
// pull=false 时仅执行强制重建。配置路径复用 composeConfigPath（容器 label 优先、
// 回退 data/compose/<name> 约定目录），故「已创建未启动」的自定义编排同样可重建。
// 读取的现有内容只供解析镜像清单的 YAML 回退分支使用，任务内不含写文件步骤。
func (s *Service) RecreateComposeTask(project string, pull bool) (string, error) {
	return s.RecreateComposeTaskAt(project, pull, ``)
}

// RecreateComposeTaskAt 在指定引擎上快捷重建编排。
func (s *Service) RecreateComposeTaskAt(project string, pull bool, endpoint string) (string, error) {
	if strings.Compare(strings.TrimSpace(project), ``) == 0 {
		return ``, fmt.Errorf(`项目名不能为空`)
	}
	target, err := composeTarget(endpoint)
	if err != nil {
		return ``, err
	}
	configPath, err := s.composeConfigPathAt(project, endpoint)
	if err != nil {
		return ``, err
	}
	if strings.Compare(configPath, ``) == 0 {
		return ``, fmt.Errorf(`未找到编排项目 %s 的配置文件`, project)
	}
	// #nosec G304 -- 路径为容器 compose label 或面板约定目录内的编排文件
	data, err := os.ReadFile(configPath)
	if err != nil {
		return ``, fmt.Errorf(`读取编排文件失败: %v`, err)
	}
	if len(data) > composeSaveMaxBytes {
		return ``, fmt.Errorf(`编排文件过大（上限 %d 字节）`, composeSaveMaxBytes)
	}
	tc := &composeTaskContext{project: project, content: string(data), configPath: configPath,
		target: target, strictPull: pull}
	steps := make([]tasksvc.Step, 0, 3)
	if pull {
		steps = append(steps,
			tasksvc.Step{Name: `解析镜像清单`, Fn: taskStepResolveImages(tc)},
			tasksvc.Step{Name: `拉取镜像`, Fn: taskStepPullImages(tc, s)},
		)
	}
	steps = append(steps, tasksvc.Step{Name: `重建容器`, Fn: taskStepRecreate(tc)})
	name := fmt.Sprintf(`重建编排 [%s]`, project)
	if pull {
		name = fmt.Sprintf(`重建编排 [%s]（拉取最新镜像）`, project)
	}
	return s.startUpdateTask(composeTaskKey(target.Endpoint, project), name, steps...)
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
// 失败时回退直接解析 YAML 文本 —— 先按 compose 语义用同目录 .env 插值
// （商店应用的编排模板按规范保留 ${VAR} 占位，实际取值在 .env），
// 仍未解析的占位逐条提示；镜像清单为空且存在未解析占位时判定失败，
// 不再静默跳过（把「没拉镜像」伪装成「本地构建」会毁掉强制更新的意义）。
func taskStepResolveImages(tc *composeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		images, err := composeConfigImages(tc.configPath, tc.target)
		if err != nil {
			r.Logf(`compose config 解析失败（%v），回退 YAML 直析`, err)
			var unresolved []string
			env, envErr := loadEnvFile(filepath.Join(filepath.Dir(tc.configPath), `.env`))
			if envErr != nil {
				r.Logf(`⚠ 读取 .env 失败（%v），按未插值文本解析`, envErr)
			}
			images, unresolved, err = composeYAMLImagesWithEnv(tc.content, env)
			if err != nil {
				return fmt.Errorf(`解析镜像清单失败: %v`, err)
			}
			for _, name := range unresolved {
				r.Logf(`⚠ 变量 %s 未在 .env 定义，其引用保持原样（对应镜像不会参与拉取）`, name)
			}
			if len(images) == 0 && len(unresolved) > 0 {
				return fmt.Errorf(`编排引用的镜像全部依赖未定义变量（%s），拒绝在镜像未更新的情况下重建容器；请补全 .env 后重试`,
					strings.Join(unresolved, `、`))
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
// 更新路径（strictPull=true）拉取失败即判定任务失败，不得进入「重建容器」；
// 创建路径允许拉取失败但本地已有同名镜像时沿用本地镜像。
func taskStepPullImages(tc *composeTaskContext, s *Service) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if len(tc.images) == 0 {
			r.Logf(`无镜像需要拉取，跳过`)
			return nil
		}
		cli, err := tc.target.client()
		if err != nil {
			return err
		}
		defer func() { _ = cli.Close() }()
		pullCtx, cancel := context.WithTimeout(ctx, composeUpdatePullTimeout)
		defer cancel()
		for i, image := range tc.images {
			r.Logf(`（%d/%d）拉取镜像：%s`, i+1, len(tc.images), image)
			if err := s.pullViaMirror(pullCtx, cli, image, r); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if !tc.strictPull {
					exists, existErr := imageExists(pullCtx, cli, image)
					if existErr == nil && exists {
						r.Logf(`⚠ 拉取失败（%v），使用本地已有镜像继续`, err)
						continue
					}
				}
				return fmt.Errorf(`拉取镜像 %s 失败，引擎原始响应：%v`, image, err)
			}
		}
		return nil
	}
}

// taskStepRecreate 重建容器：docker compose up -d --force-recreate
// （镜像已由上一步拉好，不再带 --pull always 重复拉取）
//
// ⚠️ 不再手动回放命令输出：runInTask → rt.Exec 已把输出逐行写进任务日志，
// 这里再 splitLogLines 回放一遍会让每一行都出现两次（用户现场：Recreate /
// Started 各出现两遍，看起来像容器被建了两次）。
func taskStepRecreate(tc *composeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if err := newComposeRunnerAt(tc.target).runInTask(ctx, composeUpTimeout, composeUpArgv(tc.configPath), r); err != nil {
			return fmt.Errorf(`重建容器失败: %v`, err)
		}
		r.SetResult(`编排 [%s] 已重建完成`, tc.project)
		return nil
	}
}
