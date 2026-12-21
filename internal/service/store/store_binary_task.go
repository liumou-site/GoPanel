// store_binary_task.go 二进制类型应用（type = binary）的后台安装步骤。
// 步骤顺序：校验并渲染计划（store_task.go 的 taskStepPlan 已按类型分派）→
// 落盘环境变量 → 下载并解压归档 → 配置可执行文件（chmod +x、可选软链接）→
// 写入 systemd 单元并重载 → 启动服务（AutoStart 时 enable + start）→
// 开放防火墙端口（复用 taskStepFirewall）→ 登记安装记录（复用 taskStepRegister）。
package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// binaryTaskSteps 二进制类型应用的安装步骤列表（docker 见 dockerTaskSteps）。
// 一键更新走专用步骤：归档只用于取可执行文件（不覆盖工作目录里的配置），
// 按原运行状态重启；防火墙端口在安装时已放行，无需重复授权。
func (s *StoreService) binaryTaskSteps(tc *storeTaskContext) []tasksvc.Step {
	if tc.req.Upgrade {
		return []tasksvc.Step{
			{Name: `校验并渲染更新计划`, Fn: s.taskStepPlan(tc)},
			// 先下载（并替换主程序），下载失败时不写 .env、不动 systemd 单元或服务
			{Name: `下载并替换主程序`, Fn: s.taskStepBinaryUpgradeReplace(tc)},
			{Name: `落盘环境变量文件`, Fn: s.taskStepBinaryEnv(tc)},
			{Name: `配置可执行文件`, Fn: s.taskStepBinaryConfigure(tc)},
			{Name: `写入 systemd 单元`, Fn: s.taskStepBinaryUnit(tc)},
			{Name: `重启服务`, Fn: s.taskStepBinaryUpgradeRestart(tc)},
			{Name: `登记安装记录`, Fn: s.taskStepRegister(tc)},
		}
	}
	steps := []tasksvc.Step{
		{Name: `校验并渲染安装计划`, Fn: s.taskStepPlan(tc)},
		{Name: `检查端口占用`, Fn: s.taskStepPortCheck(tc)},
		{Name: `落盘环境变量文件`, Fn: s.taskStepBinaryEnv(tc)},
		{Name: `下载并解压归档`, Fn: s.taskStepBinaryDownload(tc)},
		{Name: `配置可执行文件`, Fn: s.taskStepBinaryConfigure(tc)},
	}
	if tc.spec != nil && strings.Compare(tc.spec.EngineMirror, ``) != 0 {
		steps = append(steps, tasksvc.Step{Name: `初始化容器引擎`, Fn: s.taskStepEngineMirror(tc)})
	}
	return append(steps,
		tasksvc.Step{Name: `写入 systemd 单元`, Fn: s.taskStepBinaryUnit(tc)},
		tasksvc.Step{Name: `启动服务`, Fn: s.taskStepBinaryStart(tc)},
		tasksvc.Step{Name: `开放防火墙端口`, Fn: s.taskStepFirewall(tc)},
		tasksvc.Step{Name: `登记安装记录`, Fn: s.taskStepRegister(tc)},
	)
}

// taskStepBinaryEnv 创建应用工作目录并落盘 .env 与 .env.example（不写 compose）
func (s *StoreService) taskStepBinaryEnv(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		workDir := workDirOfPlan(tc.plan)
		if err := os.MkdirAll(workDir, 0o750); err != nil {
			return fmt.Errorf(`创建应用目录失败: %w`, err)
		}
		existing, err := envfile.Read(tc.plan.EnvFile)
		if err != nil {
			return fmt.Errorf(`读取变量文件失败: %w`, err)
		}
		written, err := envfile.WriteFile(tc.plan.EnvFile, existing, tc.plan.Vars)
		if err != nil {
			return fmt.Errorf(`写入变量文件失败: %w`, err)
		}
		if _, err := envfile.WriteExample(tc.plan.ExampleFile, tc.plan.Vars); err != nil {
			logger.Warn(`写入变量模板失败`, zap.String(`file`, tc.plan.ExampleFile), zap.Error(err))
		}
		r.Logf(`环境变量已落盘：%s（%d 个键）`, tc.plan.EnvFile, len(written))
		return nil
	}
}

// taskStepBinaryDownload 下载 .tar.gz 归档并解压到工作目录（含路径穿越防护）。
// 离线安装（req.Offline）时跳过联网下载：直接解压上传到本地归档目录的安装包。
func (s *StoreService) taskStepBinaryDownload(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		bin := tc.plan.Binary
		if bin == nil {
			return fmt.Errorf(`缺少二进制安装计划（[binary] 描述段）`)
		}
		if tc.req.Offline {
			archive, err := s.storeOfflineBinaryArchive(tc.app.Ident)
			if err != nil {
				return err
			}
			r.Logf(`离线安装：直接解压上传的离线安装包 %s（无需联网下载）`, archive)
			if err := storeBinaryExtract(ctx, r, bin.WorkDir, archive); err != nil {
				return err
			}
			r.Logf(`解压完成：%s`, bin.WorkDir)
			return nil
		}
		r.Logf(`下载归档：%s`, bin.URL)
		archive, err := storeBinaryDownload(ctx, r, bin.WorkDir, bin.URL)
		if err != nil {
			return err
		}
		r.Logf(`归档已下载：%s`, archive)
		if err := storeBinaryExtract(ctx, r, bin.WorkDir, archive); err != nil {
			return err
		}
		r.Logf(`解压完成：%s`, bin.WorkDir)
		return nil
	}
}

// taskStepBinaryConfigure 定位可执行文件（chmod +x），按声明软链接到 /usr/local/bin
func (s *StoreService) taskStepBinaryConfigure(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		bin := tc.plan.Binary
		abs, err := storeBinaryResolve(bin.WorkDir, bin.BinaryPath)
		if err != nil {
			return err
		}
		r.Logf(`可执行文件就绪：%s`, abs)
		if bin.Symlink {
			target, err := storeBinaryLink(abs)
			if err != nil {
				logger.Warn(`二进制应用软链接失败`, zap.String(`ident`, tc.app.Ident), zap.Error(err))
				r.Logf(`软链接失败：%v（不影响服务启动）`, err)
				return nil
			}
			r.Logf(`已软链接到 PATH：%s`, target)
		}
		return nil
	}
}

// taskStepBinaryUnit 渲染并写入 systemd 单元，daemon-reload 使配置生效
func (s *StoreService) taskStepBinaryUnit(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		bin := tc.plan.Binary
		binaryAbs := filepath.Join(bin.WorkDir, filepath.FromSlash(bin.BinaryPath))
		rendered := storeBinaryRenderUnit(bin.Unit, bin.WorkDir, binaryAbs, tc.plan.Vars)
		if err := storeBinaryWriteUnit(ctx, r, bin.UnitFile, rendered); err != nil {
			return err
		}
		r.Logf(`systemd 单元已写入：%s（daemon-reload 完成）`, bin.UnitFile)
		return nil
	}
}

// taskStepBinaryStart 勾选「安装后自动启动」时 enable + start（未勾选仅注册单元）
func (s *StoreService) taskStepBinaryStart(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		unit := safeStoreUnitName(tc.app.Ident)
		if !tc.req.AutoStart {
			r.Logf(`未勾选自动启动，服务 %s 未启动（systemctl start %s 可手动启动）`, unit, unit)
			return nil
		}
		logs, err := storeBinaryEnableStart(ctx, r, unit)
		for _, line := range splitStoreLogLines(logs) {
			r.Logf(`%s`, line)
		}
		return err
	}
}
