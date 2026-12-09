// compose_exec.go 编排命令执行器：宿主机直接执行 docker compose。
//
// 部署形态：GoPanel 仅支持二进制宿主机安装，面板进程与 Docker 守护进程
// 位于同一台宿主机，docker 命令直接执行即可，无需 nsenter / 挂载点映射。
package container

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// composeUpTimeout 「保存并更新服务」的超时（拉取新镜像可能耗时较长）。
const composeUpTimeout = 10 * time.Minute

// composeProbeTimeout 命令可用性探测的超时。
const composeProbeTimeout = 15 * time.Second

// errComposeUnavailable docker / docker-compose 在当前环境不可用。
var errComposeUnavailable = errors.New(`compose 命令不可用`)

// composeRunner 命令执行上下文（二进制宿主机安装：命令直接在本机执行）。
type composeRunner struct{}

// newComposeRunner 构建执行器（宿主机直接执行 docker 命令）。
func newComposeRunner() *composeRunner { return &composeRunner{} }

// composeUpArgv 重建已存在编排的 compose 命令（docker compose -f <file> up -d
// --force-recreate）。configPath 只是「要对哪个编排动手」，属于执行上下文而非
// 步骤间数据，因此不进 composeTaskContext，而是由各步骤按需拼装。
func composeUpArgv(configPath string) *RunArgv {
	return &RunArgv{sub: []string{`-f`, configPath, `up`, `-d`, `--force-recreate`}}
}

// RunArgv 待执行的 compose 命令（可执行文件由 resolveBinary 现场探测）。
// 只描述子命令，不预渲染：docker / docker-compose 的差异留给探测结果决定，
// 任务中心记下的命令行才和真正跑的完全一致。
type RunArgv struct {
	sub []string // compose 子命令与参数
}

// runInTask 在任务里执行 compose 命令：完整命令行记进任务记录、输出逐行进任务日志。
// 命令不可用 / 超时 / 非零退出统一翻译成业务可读的错误，且错误文案里带上
// 完整命令行；任务被终止时立即结束命令并如实报「已终止」（compose up 拉取
// 大镜像会长时间挂住，强制终止必须当场停下）。
func (r *composeRunner) runInTask(ctx context.Context, timeout time.Duration, argv *RunArgv, rt *tasksvc.Runner) error {
	bin, prefix, err := r.resolveBinary()
	if err != nil {
		return fmt.Errorf(`宿主环境缺少可用的 compose 命令，无法执行该编排命令`)
	}
	args := append(append([]string{}, prefix...), argv.sub...)
	res := rt.Exec(ctx, int(timeout/time.Second), bin, args...)
	if ctx.Err() != nil {
		return fmt.Errorf(`任务已终止：%w`, ctx.Err())
	}
	if res.Err != nil {
		if gcsexec.IsNotFound(res) {
			return fmt.Errorf(`宿主环境缺少可用的 compose 命令: %w`, res.Err)
		}
		if gcsexec.IsTimeout(res) {
			return fmt.Errorf(`命令 %s 执行超时（%s）`, tasksvc.CommandLine(bin, args...), timeout)
		}
		return fmt.Errorf(`命令 %s 执行失败: %w`, tasksvc.CommandLine(bin, args...), res.Err)
	}
	return nil
}

// resolveBinary 探测可用的 compose 命令。
// nerdctl 引擎必须使用 `nerdctl compose`，不能回退到 docker compose：
// 否则编排容器会落到 Docker daemon，而不是当前纳管的 containerd。
func (r *composeRunner) resolveBinary() (string, []string, error) {
	if _, kind, err := ResolveEndpoint(); err == nil && strings.EqualFold(kind, settingsdata.KindLXC) {
		return ``, nil, fmt.Errorf(`当前为 LXC 引擎，LXC 没有 docker compose 等价语义`)
	}
	if _, kind, err := ResolveEndpoint(); err == nil && strings.EqualFold(kind, settingsdata.KindNerdctl) {
		if _, err := r.run(composeProbeTimeout, `nerdctl`, `compose`, `version`); err == nil {
			return `nerdctl`, []string{`compose`}, nil
		}
		return ``, nil, fmt.Errorf(`当前为 nerdctl 引擎，但 nerdctl compose 不可用`)
	}
	if _, err := r.run(composeProbeTimeout, `docker`, `compose`, `version`); err == nil {
		return `docker`, []string{`compose`}, nil
	}
	if _, err := r.run(composeProbeTimeout, `docker-compose`, `version`); err == nil {
		return `docker-compose`, nil, nil
	}
	return ``, nil, errComposeUnavailable
}

// run 执行命令并返回合并输出；命令不可用返回 errComposeUnavailable。
func (r *composeRunner) run(timeout time.Duration, name string, args ...string) (string, error) {
	return r.runCtx(context.Background(), timeout, name, args...)
}

// runCtx 可取消执行：任务被强制终止时立即结束 compose 命令并返回取消错误。
func (r *composeRunner) runCtx(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	res := gcsexec.RunCtx(ctx, int(timeout/time.Second), name, args...)
	out := res.Output
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	if res.Err != nil {
		if gcsexec.IsNotFound(res) {
			return out, errComposeUnavailable
		}
		if gcsexec.IsTimeout(res) {
			return out, fmt.Errorf(`命令执行超时（%s）`, timeout)
		}
		return out, res.Err
	}
	return out, nil
}
