// docker.go 本机容器交互：容器内命令执行与数据库容器探测（local 模式）。
//
// 直接使用 Docker Engine API（与 internal/service/docker 同款 moby client），
// 不依赖 docker CLI 是否安装。命令执行走 exec create→attach（自动 start），
// 非 TTY 输出按 stdcopy 去多路复用。
package database

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// newDockerClient 建立 Docker 客户端（默认 /var/run/docker.sock，DOCKER_HOST 可覆盖）。
func newDockerClient() (*client.Client, error) {
	cli, err := client.New(client.WithHostFromEnv(), client.WithTLSClientConfigFromEnv())
	if err != nil {
		logger.Error(`连接 Docker 引擎失败`, zap.Error(err))
		return nil, err
	}
	return cli, nil
}

// containerExecConfig 构造 exec 配置（非 TTY，收集 stdout/stderr，可选环境变量）。
func containerExecConfig(cmd []string, env []string) client.ExecCreateOptions {
	return client.ExecCreateOptions{
		AttachStdin:  false,
		AttachStdout: true,
		AttachStderr: true,
		TTY:          false,
		Cmd:          cmd,
		Env:          env,
	}
}

// containerExecAttachConfig 构造 attach 配置（非 TTY）。
func containerExecAttachConfig() client.ExecAttachOptions {
	return client.ExecAttachOptions{TTY: false}
}

// execParams 容器内命令执行的入参。
//
// 聚成结构体而非散参数：gvt 门禁限制单函数最多 4 个参数，而执行一次命令
// 天然需要「连哪儿 + 跑什么 + 环境变量 + 喂什么」四要素再加 ctx，
// 且 container/cmd/env/stdin 类型各异却语义相邻，拆散更易在调用点接错。
type execParams struct {
	Container string    // 目标容器名或 ID
	Cmd       []string  // 容器内执行的 argv（不经 shell 拼接）
	Env       []string  // 可选环境变量（如 MYSQL_PWD，避免密码出现在进程命令行）
	Stdin     io.Reader // 可选标准输入（备份恢复的 SQL/归档流；nil 表示不喂入）
}

// execInContainer 在本机容器内执行命令并返回合并输出与退出码。
// 用于 local 模式数据库的 SQL/命令执行与备份恢复。
func execInContainer(ctx context.Context, p *execParams) (string, int, error) {
	return execInContainerStdin(ctx, p)
}

// execInContainerStdin 执行命令并把 p.Stdin（非 nil 时）送入容器内进程。
// 备份恢复用它把解压后的 SQL/归档直接喂给 mysql/psql/mongorestore，
// 无需落盘临时文件、也不经 sh -c 拼接命令（无 shell 注入面）。
func execInContainerStdin(ctx context.Context, p *execParams) (string, int, error) {
	container, stdin := p.Container, p.Stdin
	dcli, err := newDockerClient()
	if err != nil {
		return ``, -1, err
	}
	defer func() { _ = dcli.Close() }()
	opts := containerExecConfig(p.Cmd, p.Env)
	opts.AttachStdin = stdin != nil
	execID, err := dcli.ExecCreate(ctx, container, opts)
	if err != nil {
		return ``, -1, errors.New(`容器 ` + container + ` 执行创建失败: ` + err.Error())
	}
	attach, err := dcli.ExecAttach(ctx, execID.ID, containerExecAttachConfig())
	if err != nil {
		return ``, -1, errors.New(`容器 ` + container + ` 执行启动失败: ` + err.Error())
	}
	defer attach.Close()
	if stdin != nil {
		go func() {
			_, _ = io.Copy(attach.Conn, stdin)
			// 半关闭写入端，通知容器内进程 stdin 结束（TCP 连接支持；失败无碍）
			if cw, ok := attach.Conn.(interface{ CloseWrite() error }); ok {
				_ = cw.CloseWrite()
			}
		}()
	}
	var out bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, &out, attach.Reader); err != nil && !errors.Is(err, io.EOF) {
		return ``, -1, err
	}
	// 等待 exec 结束并读取退出码：以 500ms 为间隔轮询，最长 60s。
	// 超时必须**明确报错**（此前返回 (out, 0, nil)，会把失败当成功静默吞掉，ISSUE #213）。
	const execWaitTimeout = 60 * time.Second
	deadline := time.Now().Add(execWaitTimeout)
	for {
		insp, ierr := dcli.ExecInspect(ctx, execID.ID, client.ExecInspectOptions{})
		if ierr == nil && !insp.Running {
			return out.String(), insp.ExitCode, nil
		}
		if time.Now().After(deadline) {
			return out.String(), -1, errors.New(`容器 ` + container + ` 执行超时（` + execWaitTimeout.String() + `）`)
		}
		select {
		case <-ctx.Done():
			return out.String(), -1, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// listDatabaseContainers 探测本机运行中的数据库容器。
// 返回与 dbType 匹配（按镜像名识别）的容器信息，并逐个从容器详情
// （环境变量 / 启动参数 / 1Panel .env）解析管理凭据；
// 容器详情读取失败不阻塞列表，仅凭据为空。
func listDatabaseContainers(dbType string) ([]ContainerProbe, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dcli, err := newDockerClient()
	if err != nil {
		return nil, err
	}
	defer func() { _ = dcli.Close() }()
	containers, err := dcli.ContainerList(ctx, client.ContainerListOptions{All: false})
	if err != nil {
		return nil, errors.New(`容器列表获取失败: ` + err.Error())
	}
	probes := make([]ContainerProbe, 0, len(containers.Items))
	// Valkey 与 Redis 协议兼容：镜像识别与凭据解析统一按 redis 口径，
	// 否则以 valkey 类型探测时匹配不到容器、也解析不出 requirepass
	credType := dbType
	if strings.EqualFold(credType, `valkey`) {
		credType = `redis`
	}
	for _, c := range containers.Items {
		image := strings.ToLower(c.Image)
		matched := false
		switch credType {
		case `mysql`, `mariadb`:
			matched = strings.Contains(image, `mysql`) || strings.Contains(image, `mariadb`)
		case `postgresql`:
			matched = strings.Contains(image, `postgres`)
		case `redis`:
			// Valkey 与 Redis 协议兼容，镜像名含 redis / valkey 均可匹配
			matched = strings.Contains(image, `redis`) || strings.Contains(image, `valkey`)
		case `mongodb`:
			matched = strings.Contains(image, `mongo`)
		}
		if !matched {
			continue
		}
		port := uint(0)
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				port = uint(p.PublicPort)
				break
			}
		}
		names := ""
		if len(c.Names) > 0 {
			names = strings.TrimPrefix(c.Names[0], `/`)
		}
		probe := ContainerProbe{
			ContainerName: names,
			Image:         c.Image,
			Port:          port,
			State:         string(c.State),
		}
		// 从容器详情解析管理凭据（inspect 失败仅记录，不影响列表）
		if info, ierr := dcli.ContainerInspect(ctx, c.ID, client.ContainerInspectOptions{}); ierr == nil {
			cred := credentialsFromContainer(credType, info.Container)
			probe.Username, probe.Password, probe.InitialDB = cred.Username, cred.Password, cred.InitialDB
		} else {
			logger.Debug(`容器详情读取失败，跳过凭据填充`,
				zap.String(`container`, names), zap.Error(ierr))
		}
		probes = append(probes, probe)
	}
	return probes, nil
}

// ContainerProbe 容器探测结果。
type ContainerProbe struct {
	ContainerName string // 容器名
	Image         string // 镜像名
	Port          uint   // 对外端口
	State         string // 运行状态
	Username      string // 解析出的管理账号
	Password      string // 解析出的管理密码
	InitialDB     string // 初始/默认库
}

// extractTarFile 从单文件 tar 归档中提取文件内容。
func extractTarFile(reader io.Reader) ([]byte, error) {
	tr := tar.NewReader(reader)
	for {
		hdr, err := tr.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errors.New(`备份归档为空`)
			}
			return nil, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		return data, nil
	}
}

// copyToContainer 将字节流以 tar 归档方式复制进容器指定路径。
func copyToContainer(container, dstPath string, data []byte) error {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	name := dstPath
	if idx := strings.LastIndex(dstPath, `/`); idx >= 0 {
		name = dstPath[idx+1:]
	}
	if err := tw.WriteHeader(&tar.Header{
		Name: name, Mode: 0o600, Size: int64(len(data)), Typeflag: tar.TypeReg,
	}); err != nil {
		return err
	}
	if _, err := tw.Write(data); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	dcli, err := newDockerClient()
	if err != nil {
		return err
	}
	defer func() { _ = dcli.Close() }()
	dir := dstPath
	if idx := strings.LastIndex(dstPath, `/`); idx >= 0 {
		dir = dstPath[:idx]
	}
	_, err = dcli.CopyToContainer(context.Background(), container, client.CopyToContainerOptions{
		DestinationPath: dir,
		Content:         &buf,
	})
	return err
}

// copyFromContainer 从容器复制文件（Docker API CopyFromContainer，返回单文件内容）。
func copyFromContainer(container, path string) ([]byte, error) {
	dcli, err := newDockerClient()
	if err != nil {
		return nil, err
	}
	defer func() { _ = dcli.Close() }()
	result, err := dcli.CopyFromContainer(context.Background(), container, client.CopyFromContainerOptions{SourcePath: path})
	if err != nil {
		return nil, err
	}
	defer func() { _ = result.Content.Close() }()
	// CopyFromContainer 返回 tar 归档，解析出单一文件内容
	return extractTarFile(result.Content)
}
