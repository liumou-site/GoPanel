// install.go 服务管理页的宿主机服务在线安装（glpm + 后台任务流式日志）。
//
// 流程：glpm 自动探测发行版可用的在线包管理器（apt / yum / dnf / apk）→
// 更新软件源索引 → 安装软件包（命令输出逐行回传任务日志，弹窗实时展示）→
// 安装后经 glpm 校验包状态。glpm 自身的 Install 输出为内部捕获不导出，
// 故安装命令与其内部实现同构（见 managerCommands），探测与校验一律走 glpm。
package servicemgr

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	glpm "cnb.cool/liuyi178/library/glpm"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// installPackages 支持在线安装的服务 → 发行版软件包名
var installPackages = map[string]string{
	`caddy`:    `caddy`,
	`nginx`:    `nginx`,
	`fail2ban`: `fail2ban`,
}

// managerCommands 各包管理器的索引更新与安装命令（与 glpm 内部实现同构）
var managerCommands = map[string]pkgCommands{
	`apt`: {update: []string{`apt`, `update`}, install: []string{`apt`, `install`, `-y`}},
	`yum`: {update: []string{`yum`, `makecache`}, install: []string{`yum`, `install`, `-y`}},
	`dnf`: {update: []string{`dnf`, `makecache`}, install: []string{`dnf`, `install`, `-y`}},
	`apk`: {update: []string{`apk`, `update`}, install: []string{`apk`, `add`, `--no-cache`}},
}

// pkgCommands 单个包管理器的命令组
type pkgCommands struct {
	update  []string // 更新软件源索引
	install []string // 安装命令前缀（软件包名追加在尾部）
}

// InstallableServices 返回支持在线安装的服务名（展示顺序固定）
func InstallableServices() []string {
	return []string{`caddy`, `nginx`, `fail2ban`}
}

// SupportsInstall 服务是否支持在线安装
func SupportsInstall(name string) bool {
	_, ok := installPackages[name]
	return ok
}

// installContext 安装任务的步骤间共享数据（闭包持有，串行执行无竞态）
type installContext struct {
	svc     *Service
	service string // 服务名
	pkg     string // 软件包名
	mgr     *glpm.OnlinePackageManager
	mgrName string // 包管理器名（glpm 探测）
}

// InstallTask 创建「宿主机安装服务」的后台任务并返回任务 ID（弹窗 / 任务中心轮询）。
// 已安装（unit / 二进制存在）或非 root 环境时拒绝；同一服务的并发安装
// 由任务中心的防重入粒度（同 type + operate + 资源名）约束。
func (s *Service) InstallTask(name string) (string, error) {
	entry := findEntry(name)
	if entry == nil {
		return ``, fmt.Errorf(`%w: 服务 %s 不在管理清单内`, ErrNotFound, name)
	}
	pkg, ok := installPackages[name]
	if !ok {
		return ``, fmt.Errorf(`%w: 服务 %s 不支持在线安装`, ErrInvalidInput, name)
	}
	if os.Geteuid() != 0 {
		return ``, fmt.Errorf(`%w: 在线安装需要以 root 运行面板`, ErrNotAvailable)
	}
	if st := s.Status(name); st != nil && st.Installed {
		return ``, fmt.Errorf(`%w: 服务 %s 已安装，无需重复安装`, ErrInvalidInput, name)
	}
	tc := &installContext{svc: s, service: name, pkg: pkg}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeService,
		Operate:      taskdata.OperateServiceInstall,
		Name:         fmt.Sprintf(`安装服务 [%s]`, entry.DisplayName),
		ResourceUuid: name, // 按服务名防重入：同服务存在运行中安装任务时拒绝
	}, tasksvc.Step{Name: `检测包管理器`, Fn: tc.stepDetectManager},
		tasksvc.Step{Name: `更新软件源索引`, Fn: tc.stepUpdateIndex},
		tasksvc.Step{Name: `安装软件包`, Fn: tc.stepInstall},
		tasksvc.Step{Name: `验证安装`, Fn: tc.stepVerify},
	)
}

// stepDetectManager glpm 自动探测可用的在线包管理器
func (tc *installContext) stepDetectManager(_ context.Context, r *tasksvc.Runner) error {
	mgr, err := glpm.NewOnlinePackageManager(&glpm.ManagerConfig{
		ManagerType: glpm.OnlineManagerType,
		OutputMode:  glpm.OutputSilent,
	})
	if err != nil {
		return fmt.Errorf(`未检测到可用的包管理器（支持 apt / yum / dnf / apk）: %w`, err)
	}
	tc.mgr = mgr
	tc.mgrName = mgr.GetManagerName()
	if _, ok := managerCommands[tc.mgrName]; !ok {
		return fmt.Errorf(`包管理器 %s 暂不支持在线安装（支持 apt / yum / dnf / apk）`, tc.mgrName)
	}
	r.Logf(`检测到包管理器：%s`, tc.mgrName)
	r.Logf(`目标软件包：%s`, tc.pkg)
	return nil
}

// stepUpdateIndex 更新软件源索引（输出逐行回传）
func (tc *installContext) stepUpdateIndex(ctx context.Context, r *tasksvc.Runner) error {
	cmds := managerCommands[tc.mgrName]
	return runStreamed(ctx, r, cmds.update...)
}

// stepInstall 安装软件包（输出逐行回传，弹窗实时展示）
func (tc *installContext) stepInstall(ctx context.Context, r *tasksvc.Runner) error {
	cmds := managerCommands[tc.mgrName]
	return runStreamed(ctx, r, append(cmds.install, tc.pkg)...)
}

// stepVerify 安装后校验：包状态（glpm）+ 服务 unit 是否落盘
func (tc *installContext) stepVerify(ctx context.Context, r *tasksvc.Runner) error {
	installed, err := tc.mgr.IsInstalled(tc.pkg)
	if err == nil && !installed {
		return fmt.Errorf(`软件包 %s 未完成安装`, tc.pkg)
	}
	entry := findEntry(tc.service)
	if entry == nil || tc.svc.resolveUnit(entry.Units) == `` {
		r.Logf(`服务 unit 尚未落盘，安装包可能需要首次配置后才会注册 systemd 服务`)
	}
	r.SetResult(`服务 %s 安装完成`, tc.service)
	return nil
}

// taskLogger 任务日志写入的最小接口（*tasksvc.Runner 天然满足，便于单测注入）。
// Command 用于把完整命令行记进任务中心（Runner 实现；测试替身可忽略）。
type taskLogger interface {
	Logf(format string, args ...any)
	Command(command string)
}

// runStreamed 执行命令并把合并输出逐行写入任务日志（安装过程弹窗实时展示）。
// 命令返回非零时报错并携带退出状态；输出行数超限不会阻塞（逐行流式读取）。
func runStreamed(ctx context.Context, r taskLogger, argv ...string) error {
	if len(argv) == 0 {
		return fmt.Errorf(`命令为空`)
	}
	r.Command(strings.Join(argv, ` `))
	r.Logf(`▶ 执行：%s`, strings.Join(argv, ` `))
	// #nosec G204 -- argv 来自本包内置的服务管理命令构造（非用户输入）
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return err
	}
	_ = pw.Close() // 写端由子进程持有，父进程读端扫完即收
	scanner := bufio.NewScanner(pr)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		r.Logf(`%s`, scanner.Text())
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	_ = pr.Close()
	if waitErr != nil {
		// 完整命令随错误一起回传：任务失败的结论里就能看到是哪条命令挂的
		return fmt.Errorf(`命令 %s 执行失败: %w`, strings.Join(argv, ` `), waitErr)
	}
	return scanErr
}
