// compose_exec.go 编排命令执行器：宿主机直接执行 docker compose。
//
// 部署形态：GoPanel 仅支持二进制宿主机安装，面板进程与 Docker 守护进程
// 位于同一台宿主机，docker 命令直接执行即可，无需 nsenter / 挂载点映射。
package docker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/gcsexec"
)

// composeUpTimeout 「保存并更新服务」的超时（拉取新镜像可能耗时较长）。
const composeUpTimeout = 10 * time.Minute

// composeProbeTimeout 命令可用性探测的超时。
const composeProbeTimeout = 15 * time.Second

// composeOutputCap 返回给调用方的命令输出截断上限（避免超大日志撑爆响应）。
const composeOutputCap = 1500

// errComposeUnavailable docker / docker-compose 在当前环境不可用。
var errComposeUnavailable = errors.New(`compose 命令不可用`)

// composeRunner 命令执行上下文（二进制宿主机安装：命令直接在本机执行）。
type composeRunner struct{}

// newComposeRunner 构建执行器（宿主机直接执行 docker 命令）。
func newComposeRunner() *composeRunner { return &composeRunner{} }

// up 执行 docker compose up -d --force-recreate：强制重建容器使新配置与新镜像生效。
// 镜像拉取由编排更新任务（compose_task.go）逐镜像完成并上报进度，此处不再
// 带 --pull always 重复拉取。返回合并输出（成功时也交由任务日志展示）。
func (r *composeRunner) up(configPath string) (string, error) {
	return r.upCtx(context.Background(), configPath)
}

// upCtx 可取消的 up -d --force-recreate：取消时立即结束命令（compose up 拉取
// 大镜像会长时间挂住，任务被强制终止必须能当场停下）。
func (r *composeRunner) upCtx(ctx context.Context, configPath string) (string, error) {
	bin, prefix, err := r.resolveBinary()
	if err != nil {
		return ``, fmt.Errorf(`宿主环境缺少 docker compose（docker 或 docker-compose），无法执行「更新服务」`)
	}
	args := append(append([]string{}, prefix...),
		`-f`, configPath,
		`up`, `-d`, `--force-recreate`)
	out, err := r.runCtx(ctx, composeUpTimeout, bin, args...)
	if err != nil {
		return out, composeError(ctx, err, out)
	}
	return out, nil
}

// composeError 组装 compose 执行错误：取消时如实报「已终止」，避免用户看到
// 一堆命令输出却不知道是自己点了终止。
func composeError(ctx context.Context, err error, out string) error {
	if ctx.Err() != nil {
		return fmt.Errorf(`任务已终止：%w`, ctx.Err())
	}
	return fmt.Errorf(`更新服务失败: %v%s`, err, composeDetail(out))
}

// resolveBinary 探测可用的 compose 命令：docker compose 插件优先，回退 docker-compose v1。
func (r *composeRunner) resolveBinary() (string, []string, error) {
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

// composeDetail 截取命令输出用于错误提示（去除首尾空白并限制长度）。
func composeDetail(out string) string {
	trimmed := strings.TrimSpace(out)
	if trimmed == `` {
		return ``
	}
	if len(trimmed) > composeOutputCap {
		trimmed = trimmed[:composeOutputCap] + `…`
	}
	return "\n" + trimmed
}
