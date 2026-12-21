// store_task_images.go 安装任务的镜像预拉取与安装记录状态流转。
//
// 预拉取把「最耗时的一步」从 docker compose up 里单独拎出来：
//   - 进度可见：逐镜像、逐层的实时进度（同一层 ID 原地改写日志行）；
//   - 可被终止：拉取循环与单次 pull 都挂在任务上下文上，强制终止就地生效；
//   - 失败策略按场景区分：安装允许沿用本地已有镜像；**更新必须拉取成功**，
//     任一镜像失败即终止，绝不能用旧镜像重建容器。
//
// 安装记录在任务创建时就落一条「安装中」，安装成功覆盖为 installed，
// 失败或终止置为 failed：应用列表因此能在安装期间显示「安装中」，
// 而不是等安装完成才第一次出现。
package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"go.uber.org/zap"
)

// taskStepPullImages 预拉取编排引用的镜像（逐层实时进度）。
// 更新路径使用严格拉取：任一镜像拉取失败即终止任务，不允许沿用本地旧镜像
// 继续重建容器（否则「更新成功」实际仍是旧版本）。
func (s *StoreService) taskStepPullImages(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		images, err := storeImageList(ctx, tc, r)
		if err != nil {
			// 更新必须先确认镜像清单并拉取成功：清单都解析不出来时，后续
			// compose up 可能自行拉取甚至复用旧镜像，不能当作「已更新」
			if tc.req.Upgrade {
				return fmt.Errorf(`解析应用镜像清单失败，无法确认更新镜像已拉取（现有应用未做任何改动）: %w`, err)
			}
			r.Logf(`⚠ 解析镜像清单失败（%v），跳过预拉取，由启动步骤自行拉取`, err)
			return nil
		}
		if len(images) == 0 {
			return nil
		}
		if tc.req.Upgrade {
			r.Logf(`开始拉取 %d 个镜像，全部拉取成功后才会落盘配置并重建容器；失败不会改动现有应用服务`, len(images))
		} else {
			r.Logf(`开始拉取 %d 个镜像，全部拉取完成后才会启动容器`, len(images))
		}
		pull := containersvc.Svc.PullForTask
		if tc.req.Upgrade {
			pull = containersvc.Svc.PullForTaskStrict
		}
		for i, image := range images {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r.Logf(`（%d/%d）拉取镜像：%s`, i+1, len(images), image)
			if err := pull(ctx, image, r); err != nil {
				if tc.req.Upgrade {
					return fmt.Errorf(`拉取镜像 %s 失败，现有应用未做任何改动: %w`, image, err)
				}
				return fmt.Errorf(`拉取镜像 %s 失败: %w`, image, err)
			}
		}
		if tc.req.Upgrade {
			r.Logf(`镜像就绪，共 %d 个（现有应用尚未改动）`, len(images))
		} else {
			r.Logf(`镜像就绪，共 %d 个`, len(images))
		}
		return nil
	}
}

// taskStepLoadOfflineImages 离线安装的镜像步骤：docker load 上传的镜像归档，
// 并核对 compose 引用的镜像是否都已就绪（缺少即报错，附缺失清单便于重新打包）。
// 数据来源是本地归档，全程不访问镜像仓库。
func (s *StoreService) taskStepLoadOfflineImages(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		archive, err := s.storeOfflineDockerArchive(tc.app.Ident)
		if err != nil {
			if tc.req.Upgrade {
				return fmt.Errorf(`读取离线镜像归档失败（现有应用未做任何改动）: %w`, err)
			}
			return err
		}
		r.Logf(`离线安装：从本地归档加载镜像 %s（不连接镜像仓库）`, archive)
		res := r.Exec(ctx, storeOfflineImageLoadTimeout, `docker`, storeDockerArgs(`load`, `-i`, archive)...)
		if res.Err != nil {
			reason := firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error())
			if tc.req.Upgrade {
				return fmt.Errorf(`加载镜像归档失败（现有应用未做任何改动）: %s`, reason)
			}
			return fmt.Errorf(`加载镜像归档失败: %s`, reason)
		}
		if out := strings.TrimSpace(res.Output); strings.Compare(out, ``) != 0 {
			for _, line := range splitStoreLogLines(out) {
				r.Logf(`%s`, line)
			}
		}
		// 镜像就绪核对：compose 引用的镜像必须都在本地（已加载或原本就有）
		var refs []string
		if tc.req.Upgrade && tc.plan != nil && strings.Compare(tc.plan.Compose, ``) != 0 {
			// 更新尚未落盘新编排，按计划渲染内容临时解析，不能读旧 compose
			refs, err = storePlanImageList(ctx, tc.plan, r)
		} else {
			refs, err = storeComposeImagesInTask(ctx, r, workDirOfPlan(tc.plan))
		}
		if err != nil {
			r.Logf(`⚠ 解析 compose 镜像清单失败（%v），跳过就绪核对，由启动步骤自行校验`, err)
			return nil
		}
		missing := make([]string, 0, len(refs))
		for _, ref := range refs {
			if probe := r.Exec(ctx, storeOfflineImageInspectTimeout, `docker`, storeDockerArgs(`image`, `inspect`, ref)...); probe.Err != nil {
				missing = append(missing, ref)
			}
		}
		if len(missing) > 0 {
			if tc.req.Upgrade {
				return fmt.Errorf(`离线安装包缺少应用所需的镜像（现有应用未做任何改动）：%s。请把以下镜像用 docker save 一并导出后重新上传：%s`,
					strings.Join(missing, `、`), strings.Join(missing, ` `))
			}
			return fmt.Errorf(`离线安装包缺少应用所需的镜像：%s。请把以下镜像用 docker save 一并导出后重新上传：%s`,
				strings.Join(missing, `、`), strings.Join(missing, ` `))
		}
		r.Logf(`镜像就绪，共 %d 个：%s`, len(refs), strings.Join(refs, `, `))
		return nil
	}
}

// storeImageList 解析编排引用的镜像清单；无编排或清单为空时记一条日志便于排查。
// 更新路径用计划渲染的 compose/.env 在临时目录解析，避免拉取前落盘现有应用目录。
// 解析失败返回错误，由调用方按安装 / 更新场景决定是否阻断。
func storeImageList(ctx context.Context, tc *storeTaskContext, r *tasksvc.Runner) ([]string, error) {
	plan := tc.plan
	if plan == nil || strings.Compare(plan.Compose, ``) == 0 {
		r.Logf(`该应用未提供编排文件，跳过镜像预拉取`)
		return nil, nil
	}
	var (
		images []string
		err    error
	)
	if tc.req.Upgrade {
		images, err = storePlanImageList(ctx, plan, r)
	} else {
		r.Logf(`读取编排引用的镜像清单（仅解析 compose 配置，不会启动容器）`)
		images, err = storeComposeImagesInTask(ctx, r, workDirOfPlan(plan))
	}
	if err != nil {
		return nil, err
	}
	if len(images) == 0 {
		r.Logf(`编排未引用任何镜像（可能全部为本地构建），跳过预拉取`)
		return nil, nil
	}
	r.Logf(`编排共引用 %d 个镜像：%s`, len(images), strings.Join(images, `, `))
	return images, nil
}

// storePlanImageList 用更新计划里的 compose 与 .env 在临时目录解析镜像清单：
// 此时现有应用目录尚未改动，拉取失败也不会污染现有编排/变量或影响运行中的服务。
func storePlanImageList(ctx context.Context, plan *StoreInstallPlan, r *tasksvc.Runner) ([]string, error) {
	r.Logf(`读取更新计划引用的镜像清单（仅解析 compose 配置，不会改动现有应用）`)
	tmpDir, err := os.MkdirTemp(``, `gopanel-store-plan-`)
	if err != nil {
		return nil, fmt.Errorf(`创建临时计划目录失败: %w`, err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	composePath := filepath.Join(tmpDir, `compose.yaml`)
	if err := os.WriteFile(composePath, []byte(plan.Compose), 0o600); err != nil {
		return nil, fmt.Errorf(`写入临时编排文件失败: %w`, err)
	}
	envFile := ``
	envContent := plan.EnvContent
	if strings.Compare(strings.TrimSpace(envContent), ``) == 0 && len(plan.Vars) > 0 {
		envContent = strings.Join(formatStoreVars(storeVariablesOf(plan.Vars)), "\n") + "\n"
	}
	if strings.Compare(strings.TrimSpace(envContent), ``) != 0 {
		envFile = filepath.Join(tmpDir, `.env`)
		if err := os.WriteFile(envFile, []byte(envContent), 0o600); err != nil {
			return nil, fmt.Errorf(`写入临时变量文件失败: %w`, err)
		}
	}
	out, err := runStoreComposeFileInTask(ctx, r, storeComposeFileParams{ComposePath: composePath, EnvFile: envFile}, `config`, `--format`, `json`)
	if err != nil {
		return nil, err
	}
	return parseStoreComposeImages(out)
}

// workDirOfPlan 应用工作目录（.env 所在目录）
func workDirOfPlan(plan *StoreInstallPlan) string {
	return filepath.Dir(plan.EnvFile)
}

// splitStoreLogLines 把命令输出按行拆开（去空行，最多保留 40 行防刷屏）
func splitStoreLogLines(out string) []string {
	lines := make([]string, 0, 8)
	for _, line := range strings.Split(strings.ReplaceAll(out, `\r\n`, `\n`), `\n`) {
		if line = strings.TrimRight(line, ` \t`); strings.Compare(line, ``) != 0 {
			lines = append(lines, line)
		}
	}
	if len(lines) > 40 {
		lines = append([]string{fmt.Sprintf(`（前 %d 行已省略）`, len(lines)-40)}, lines[len(lines)-40:]...)
	}
	return lines
}

// markInstallPending 安装任务创建时先把安装记录置为「安装中」（状态可见），
// 失败不阻断安装本身（记录最终由登记步骤覆盖）。WorkDir / EnvFile 与安装
// 计划同源，由 store_path.go 的应用记录换算得到。
func (s *StoreService) markInstallPending(app *storedata.App, req *StoreApplyRequest) {
	if app == nil {
		return
	}
	// 一键更新不动安装记录：状态保持 installed，更新失败时旧版本仍可用，
	// 由任务终态回调判定（markInstallInterrupted 只处理「安装中」记录）。
	// 占位记录会把 Vars / 安装时间 / AI 绑定写成空值，更新中途失败就再也
	// 恢复不了用户参数，因此这里直接跳过。
	if req.Upgrade {
		return
	}
	if err := repositorySetStoreInstalled(app.Id, &StoreInstallResult{
		Ident: app.Ident,
		// 版本取用户在向导里选定的 tag（开发版取滚动标签），不是描述文件的兜底版本
		Version: storePendingVersion(app, req),
		// 类型在任务创建时就固化：卸载分派按记录 Type 判断（binary 走 systemd
		// 链路），留空会落到应用主类型 / 单元文件推断，多类型应用可能判错
		Type:        req.Type,
		WorkDir:     storeAppWorkDirOf(s.storeWorkRoot(), app),
		EnvFile:     storeAppEnvFileOf(s.storeWorkRoot(), app),
		Logs:        `安装任务已创建，正在后台执行`,
		AppliedAt:   util.ToUint(time.Now().Unix()),
		InstallTask: true,
	}, req.InstalledBy); err != nil {
		logger.Warn(`写入安装中状态失败`, zap.String(`ident`, app.Ident), zap.Error(err))
	}
}

// markInstallInterrupted 任务失败 / 被终止时把「安装中」记录改成 failed，
// 否则应用会永远停在「安装中」。已是 installed 的记录不动（升级失败时旧版本
// 仍可用，状态由登记步骤负责）。
func (s *StoreService) markInstallInterrupted(ident string) {
	repo := storeinstalledrepo.New()
	record, err := repo.GetBy(&storedata.InstalledQueryRequest{Ident: &ident})
	if err != nil || record == nil || strings.Compare(record.Status, taskdata.InstallTaskRunning) != 0 {
		return
	}
	if err := repo.UpdateStatus(record.Id, `failed`, `安装未完成（任务失败或被终止），可重新安装`); err != nil {
		logger.Warn(`回写安装失败状态失败`, zap.String(`ident`, ident), zap.Error(err))
	}
}

// markInstallInterruptedByTask 任务终态回调：安装任务非成功结束时修正安装记录。
func (s *StoreService) markInstallInterruptedByTask(task *taskdata.Task) {
	if task == nil || strings.Compare(task.ResourceUuid, ``) == 0 || strings.Compare(task.Status, taskdata.StatusSuccess) == 0 {
		return
	}
	s.markInstallInterrupted(task.ResourceUuid)
}
