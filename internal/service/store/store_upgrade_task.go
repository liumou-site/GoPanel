// store_upgrade_task.go 一键更新的任务步骤。
//
// docker 的更新复用安装步骤中的「计划 / 落盘 / 拉镜像 / 启动 / 登记」，
// binary 则需要专用步骤：安装步骤会把归档整体解压到工作目录（可能覆盖用户
// 改过的配置），更新只替换可执行文件本身，并按原运行状态决定是否重启。
package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// taskStepDockerUpgradeStart 重建容器以切到新镜像：`up -d` 会让 compose 按新
// 镜像 tag 重建服务；更新前应用是停止状态时，重建后立即 stop 保持原有状态
// —— 容器与安装记录的版本必须一致，否则下次启动才发现镜像其实没换。
func (s *StoreService) taskStepDockerUpgradeStart(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if strings.Compare(tc.plan.Compose, ``) == 0 {
			r.Logf(`该应用未提供编排文件，跳过容器重建`)
			return nil
		}
		workDir := workDirOfPlan(tc.plan)
		out, err := runStoreComposeInTask(ctx, r, workDir, `up`, `-d`)
		for _, line := range splitStoreLogLines(out) {
			r.Logf(`%s`, line)
		}
		if err != nil {
			return composeErrWithOutput(err, out)
		}
		if tc.req.AutoStart {
			r.Logf(`容器已按新版本重建并保持运行`)
			return nil
		}
		out, err = runStoreComposeInTask(ctx, r, workDir, `stop`)
		for _, line := range splitStoreLogLines(out) {
			r.Logf(`%s`, line)
		}
		if err != nil {
			return composeErrWithOutput(err, out)
		}
		r.Logf(`应用更新前未运行，容器已按新版本重建并保持停止`)
		return nil
	}
}

// taskStepBinaryUpgradeReplace 下载归档到临时目录，只把可执行文件替换到工作目录。
// 先写同目录临时文件再 rename：直接截断正在运行的二进制会得到 ETXTBSY，
// rename 是原子替换，运行中的进程继续用旧 inode，重启后生效。
func (s *StoreService) taskStepBinaryUpgradeReplace(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		bin := tc.plan.Binary
		if bin == nil {
			return fmt.Errorf(`缺少二进制更新计划（[binary] 描述段）`)
		}
		if err := os.MkdirAll(bin.WorkDir, 0o750); err != nil {
			return fmt.Errorf(`创建应用目录失败: %w`, err)
		}
		tmpDir, err := os.MkdirTemp(bin.WorkDir, `.upgrade-`)
		if err != nil {
			return fmt.Errorf(`创建临时解压目录失败: %w`, err)
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()
		archive, err := s.storeUpgradeArchive(ctx, r, storeUpgradeArchiveParams{
			Tc: tc, TmpDir: tmpDir, URL: bin.URL,
		})
		if err != nil {
			return fmt.Errorf(`获取新版归档失败（现有应用未做任何改动）: %w`, err)
		}
		if err := storeBinaryExtract(ctx, r, tmpDir, archive); err != nil {
			return fmt.Errorf(`解压新版归档失败（现有应用未做任何改动）: %w`, err)
		}
		src := filepath.Join(tmpDir, filepath.FromSlash(bin.BinaryPath))
		dst := filepath.Join(bin.WorkDir, filepath.FromSlash(bin.BinaryPath))
		if err := storeBinaryReplaceFile(src, dst); err != nil {
			return fmt.Errorf(`替换主程序失败（现有应用未做任何改动）: %w`, err)
		}
		r.Logf(`主程序已替换：%s（.env 与配置文件原地保留）`, dst)
		return nil
	}
}

// storeUpgradeArchiveParams 一次取归档的业务输入（ctx / runner 之外的参数）。
// 收成结构体是因为 tc / tmpDir / url 总是一起出现，且位置参数超过 4 个
// （见 param_count 规范）。
type storeUpgradeArchiveParams struct {
	Tc     *storeTaskContext // 任务上下文（离线标记与应用标识）
	TmpDir string            // 在线模式的下载 / 解压临时目录
	URL    string            // 在线模式的归档地址
}

// storeUpgradeArchive 取本次更新用的归档：在线模式下载到临时目录，
// 离线模式直接用上传的安装包（不联网）。
func (s *StoreService) storeUpgradeArchive(
	ctx context.Context, r *tasksvc.Runner, p storeUpgradeArchiveParams,
) (string, error) {
	if p.Tc.req.Offline {
		archive, err := s.storeOfflineBinaryArchive(p.Tc.app.Ident)
		if err != nil {
			return ``, err
		}
		r.Logf(`离线更新：直接使用上传的离线安装包 %s（无需联网下载）`, archive)
		return archive, nil
	}
	r.Logf(`下载归档：%s`, p.URL)
	archive, err := storeBinaryDownload(ctx, r, p.TmpDir, p.URL)
	if err != nil {
		return ``, err
	}
	r.Logf(`归档已下载：%s`, archive)
	return archive, nil
}

// storeBinaryReplaceFile 原子替换可执行文件：同目录临时文件 → chmod 0755 → rename。
// 目标目录缺失时按 0750 补建（与安装步骤的目录权限一致）。
func storeBinaryReplaceFile(src, dst string) error {
	// #nosec G304 -- 路径由应用描述的安全相对路径 + 面板工作目录拼接
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf(`读取新版本主程序失败（归档内未找到声明的可执行文件）: %w`, err)
	}
	defer func() { _ = in.Close() }()
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf(`创建可执行文件目录失败: %w`, err)
	}
	// #nosec G304 -- 临时文件落在目标目录内，名字由 CreateTemp 生成
	out, err := os.CreateTemp(dir, `.upgrade-bin-*`)
	if err != nil {
		return fmt.Errorf(`创建临时可执行文件失败: %w`, err)
	}
	tmp := out.Name()
	cleanup := func() { _ = os.Remove(tmp) }
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		cleanup()
		return fmt.Errorf(`写入新版本主程序失败: %w`, err)
	}
	if err := out.Close(); err != nil {
		cleanup()
		return fmt.Errorf(`写入新版本主程序失败: %w`, err)
	}
	if err := os.Chmod(tmp, 0o755); err != nil { // #nosec G302 -- 主程序必须可执行
		cleanup()
		return fmt.Errorf(`设置可执行权限失败: %w`, err)
	}
	// Windows 开发环境下 rename 不覆盖已存在文件：先移除目标再重命名
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(dst)
		if err = os.Rename(tmp, dst); err != nil {
			cleanup()
			return fmt.Errorf(`替换主程序失败（旧文件可能正被占用）: %w`, err)
		}
	}
	return nil
}

// taskStepBinaryUpgradeRestart 按更新前的运行状态收尾：原本在跑的重启使新主程序
// 生效，原本停止的保持停止（不替用户拉起未运行的服务）。
func (s *StoreService) taskStepBinaryUpgradeRestart(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		unit := safeStoreUnitName(tc.app.Ident)
		if !tc.req.AutoStart {
			r.Logf(`服务 %s 更新前未运行，主程序已替换并保持停止（systemctl start %s 可手动启动）`, unit, unit)
			return nil
		}
		out, err := storeSystemctlInTask(ctx, r, `restart`, unit)
		if line := strings.TrimSpace(out); strings.Compare(line, ``) != 0 {
			r.Logf(`%s`, line)
		}
		if err != nil {
			return fmt.Errorf(`重启服务失败（主程序已替换）: %w`, err)
		}
		r.Logf(`服务 %s 已重启，新版本生效`, unit)
		return nil
	}
}
