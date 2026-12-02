package servicemgr

// exec.go 服务容器内的命令执行（供配置校验 / 重载等动作复用）。
//
// 与 database/docker.go 的容器 exec 同款 moby client 模式：
// exec create → attach → stdcopy 去多路复用 → 轮询退出码。
// 面板与 Docker 守护进程同机（servicemgr 的既有前提），不依赖 docker CLI。

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// ContainerExecTimeout 容器内单条命令的默认超时
const ContainerExecTimeout = 30 * time.Second

// ContainerExec 在指定容器内执行命令（容器名或 ID），返回合并输出与退出码。
// 用于容器模式 Web 服务的配置检查（nginx -t）与重载（nginx -s reload 等）。
func (s *Service) ContainerExec(nameOrID string, cmd []string) (string, int, error) {
	return s.ContainerExecTimeouted(nameOrID, cmd, ContainerExecTimeout)
}

// ContainerExecTimeouted 同 ContainerExec，可指定超时。
func (s *Service) ContainerExecTimeouted(nameOrID string, cmd []string, timeout time.Duration) (string, int, error) {
	if len(cmd) == 0 {
		return ``, -1, errors.New(`容器执行命令为空`)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cli, err := s.newDockerClientFor(nameOrID)
	if err != nil {
		return ``, -1, err
	}
	defer func() { _ = cli.Close() }()
	execID, err := cli.ExecCreate(ctx, nameOrID, client.ExecCreateOptions{
		AttachStdout: true,
		AttachStderr: true,
		TTY:          false,
		Cmd:          cmd,
	})
	if err != nil {
		werr := errors.New(`容器 ` + nameOrID + ` 执行创建失败: ` + err.Error())
		logger.Warn(`容器命令执行创建失败`, zap.String(`container`, nameOrID),
			zap.Strings(`cmd`, cmd), zap.Error(err))
		return ``, -1, werr
	}
	attach, err := cli.ExecAttach(ctx, execID.ID, client.ExecAttachOptions{TTY: false})
	if err != nil {
		werr := errors.New(`容器 ` + nameOrID + ` 执行启动失败: ` + err.Error())
		logger.Warn(`容器命令执行启动失败`, zap.String(`container`, nameOrID),
			zap.Strings(`cmd`, cmd), zap.Error(err))
		return ``, -1, werr
	}
	defer attach.Close()
	var out bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, &out, attach.Reader); err != nil && !errors.Is(err, io.EOF) {
		return ``, -1, err
	}
	for {
		insp, ierr := cli.ExecInspect(ctx, execID.ID, client.ExecInspectOptions{})
		if ierr == nil && !insp.Running {
			return strings.TrimSpace(out.String()), insp.ExitCode, nil
		}
		if ctx.Err() != nil {
			return strings.TrimSpace(out.String()), -1, errors.New(`容器 ` + nameOrID + ` 执行超时`)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
