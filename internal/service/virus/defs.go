// defs.go 病毒库维护：在线更新（freshclam / 容器重启）与离线库导入。
//
// 两条路径都落到「磁盘上的库文件 + clamd 重载」这一件事上：
//   - 容器形态：库目录由应用目录挂进容器，重启容器时官方入口脚本会先跑
//     freshclam；在线更新直接重启容器即可；
//   - 宿主机形态：调用发行版的 freshclam 后向 clamd 发 RELOAD；
//   - 离线导入：把 .cvd/.cld 写进库目录，再发 RELOAD（容器形态同样有效，
//     因为库目录是挂载进去的）。
package virus

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	"cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// maxDefinitionBytes 单个离线库文件上限（官方 main/daily 均在 300MB 以内）。
const maxDefinitionBytes = int64(1) << 30

// StartDefsUpdate 在线更新病毒库（异步任务）。
func (s *Service) StartDefsUpdate() (string, error) {
	settings, err := s.Settings()
	if err != nil {
		return ``, err
	}
	target, err := s.resolveEngine(settings)
	if err != nil {
		return ``, err
	}
	if strings.Compare(target.Mode, ModeRemote) == 0 {
		return ``, berrors.New(berrors.CodeInvalidInput, `远端引擎请在引擎侧执行 freshclam，面板不代为更新`)
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeVirus,
		Operate:      taskdata.OperateDefsUpdate,
		Name:         `更新病毒库`,
		ResourceUuid: `virus-defs`,
		ForceStop:    false,
	}, tasksvc.Step{Name: `更新病毒库`, Fn: s.defsUpdateStep(settings)})
}

// defsUpdateStep 更新步骤：容器重启 / 宿主 freshclam，随后等待引擎可用。
func (s *Service) defsUpdateStep(settings *virusdata.Setting) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		target, err := s.resolveEngine(settings)
		if err != nil {
			return err
		}
		switch target.Mode {
		case ModeContainer:
			id := target.ContainerID
			if strings.Compare(id, ``) == 0 {
				id = containerIDByName(StoreAppIdent)
			}
			if strings.Compare(id, ``) == 0 {
				return fmt.Errorf(`未找到 ClamAV 容器：请在应用商店确认应用已安装并启动`)
			}
			r.Logf(`重启容器 %s 触发 freshclam 更新病毒库`, target.Container)
			if err = container.Svc.ContainerAction(id, `restart`); err != nil {
				return fmt.Errorf(`重启 ClamAV 容器失败: %v`, err)
			}
		case ModeHost:
			bin := findExecutable(`freshclam`)
			if strings.Compare(bin, ``) == 0 {
				return fmt.Errorf(`宿主机未安装 freshclam；请用发行版包管理器安装 clamav，或改用应用商店的 ClamAV 应用`)
			}
			r.Command(bin + ` --stdout`)
			cmd := exec.CommandContext(ctx, bin, `--stdout`) // #nosec G204 -- bin 由固定名单探测得到，无用户输入
			out, runErr := cmd.CombinedOutput()
			for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
				if strings.Compare(strings.TrimSpace(line), ``) != 0 {
					r.Logf(`%s`, line)
				}
			}
			if runErr != nil {
				return gcsexec.ErrorWithOutput(
					fmt.Errorf(`freshclam 执行失败: %w`, runErr), string(out))
			}
		default:
			return fmt.Errorf(`不支持的引擎形态: %s`, target.Mode)
		}
		// 等待引擎重新应答（容器重启 / 新库加载都需要几秒到几十秒）
		client, err := target.Client(10 * time.Second)
		if err != nil {
			return err
		}
		deadline := time.Now().Add(3 * time.Minute)
		for {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			pingErr := client.Ping(pingCtx)
			cancel()
			if pingErr == nil {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf(`引擎在 3 分钟内未恢复应答: %v`, pingErr)
			}
			time.Sleep(3 * time.Second)
		}
		versionCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		raw, verr := client.Version(versionCtx)
		cancel()
		if verr == nil {
			r.Logf(`当前引擎: %s`, raw)
		}
		return nil
	}
}

// findExecutable 在常见路径与 PATH 中查找可执行文件。
func findExecutable(name string) string {
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	for _, candidate := range []string{`/usr/bin/` + name, `/usr/sbin/` + name, `/usr/local/bin/` + name} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ``
}

// SaveDefinitionFile 导入离线病毒库文件（.cvd / .cld），随后触发重载。
//
// 只接受单层文件名：库文件放在固定目录，文件名里的路径分隔符一律拒绝，
// 避免把上传变成任意写。
func (s *Service) SaveDefinitionFile(name string, r io.Reader, size int64) error {
	base := filepath.Base(strings.TrimSpace(name))
	if strings.Compare(base, strings.TrimSpace(name)) != 0 || strings.Compare(base, `.`) == 0 || strings.Compare(base, `..`) == 0 {
		return berrors.New(berrors.CodeInvalidInput, `文件名不合法`)
	}
	lower := strings.ToLower(base)
	if !strings.HasSuffix(lower, `.cvd`) && !strings.HasSuffix(lower, `.cld`) {
		return berrors.New(berrors.CodeInvalidInput, `只接受 .cvd / .cld 格式的 ClamAV 病毒库文件`)
	}
	if size <= 0 || size > maxDefinitionBytes {
		return berrors.New(berrors.CodeInvalidInput, `病毒库文件大小超出范围（上限 1GB）`)
	}
	settings, err := s.Settings()
	if err != nil {
		return err
	}
	dir := s.defsDir(settings)
	// #nosec G301 -- 该目录由容器内 clamav 用户读取病毒库，0750 会让引擎加载失败
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return berrors.Wrap(berrors.CodeInternal, `创建病毒库目录失败`, err)
	}
	final := filepath.Join(dir, base)
	tmp := final + `.upload`
	// #nosec G302,G304 -- 目录固定且文件名只允许单层 .cvd/.cld；病毒库必须对容器内 clamav 用户可读
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(r, maxDefinitionBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if written != size {
		_ = os.Remove(tmp)
		return berrors.New(berrors.CodeInvalidInput, `上传字节数与声明不一致`)
	}
	if err = os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	// 让 clamd 立刻加载新库；失败不回滚文件（文件已落盘，重启引擎仍会生效）
	s.reloadEngine(settings)
	return nil
}

// reloadEngine 通知 clamd 重新读取病毒库（失败只记日志，不阻断调用方）。
func (s *Service) reloadEngine(settings *virusdata.Setting) {
	target, err := s.resolveEngine(settings)
	if err != nil {
		return
	}
	client, err := target.Client(15 * time.Second)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = client.Reload(ctx)
}
