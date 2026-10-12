package servicemgr

// docker.go 服务以 Docker 容器运行时的探测能力。
//
// 直接使用 Docker Engine API（与 internal/service/docker、database/docker.go 同款
// moby client），不依赖 docker CLI。能力：
//   - 按镜像关键字定位服务容器（运行中优先，其次已停止）；
//   - 读取容器挂载（bind / volume），将容器内路径映射为宿主机路径；
//   - 宿主机路径不可读时，经 Docker API CopyFromContainer 直接从容器复制文件/列目录。

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	servicemgrdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"go.uber.org/zap"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
)

// dockerAPITimeout Docker API 调用超时
const dockerAPITimeout = 20 * time.Second

// newDockerClient 连接 Docker：DOCKER_HOST 优先，其次本机 /var/run/docker.sock。
func (s *Service) newDockerClient() (*client.Client, error) {
	cli, err := client.New(
		client.WithHost(s.dockerHost()),
		client.WithTLSClientConfigFromEnv(),
	)
	if err != nil {
		return nil, err
	}
	return cli, nil
}

// dockerHost 解析 Docker API 地址。
func (s *Service) dockerHost() string {
	if host := strings.TrimSpace(os.Getenv(`DOCKER_HOST`)); host != `` {
		return host
	}
	const sockRel = `var/run/docker.sock`
	return `unix:///` + sockRel
}

// listAllContainers 列出全部容器（含已停止）；失败返回 nil（降级为原生探测）。
// 降级时打 Warn 留痕——否则 Docker 不可达会表现为「服务无容器实例」而无从排查。
func (s *Service) listAllContainers() []container.Summary {
	if s.listFn != nil {
		return s.listFn()
	}
	ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
	defer cancel()
	cli, err := s.newDockerClient()
	if err != nil {
		logger.Warn(`Docker 客户端创建失败，服务容器探测降级为原生模式`,
			zap.String(`docker_host`, s.dockerHost()), zap.Error(err))
		return nil
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Warn(`Docker 容器列表查询失败，服务容器探测降级为原生模式`,
			zap.String(`docker_host`, s.dockerHost()), zap.Error(err))
		return nil
	}
	return res.Items
}

// containerInfoOf 组装容器信息（含挂载映射列表）。
func containerInfoOf(c *container.Summary) *servicemgrdata.ContainerInfo {
	info := &servicemgrdata.ContainerInfo{
		ID:          c.ID,
		Name:        containerNameOf(c),
		Image:       c.Image,
		State:       string(c.State),
		Status:      c.Status,
		HostNetwork: isHostNetwork(c),
		Mounts:      make([]servicemgrdata.MountInfo, 0, len(c.Mounts)),
	}
	for _, m := range c.Mounts {
		info.Mounts = append(info.Mounts, servicemgrdata.MountInfo{
			Type:        string(m.Type),
			Source:      m.Source,
			Destination: m.Destination,
			RW:          m.RW,
		})
	}
	return info
}

// containerNameOf 取容器名（Names 首项去掉 / 前缀）。
func containerNameOf(c *container.Summary) string {
	if len(c.Names) == 0 {
		return ``
	}
	return strings.TrimPrefix(c.Names[0], `/`)
}

// pathWithinMount path 是否等于 base 或位于 base 目录内。
// 统一走 model 层实现（服务白名单与挂载映射共用同一目录判定）。
func pathWithinMount(path, base string) bool {
	return servicemgrdata.PathWithinMount(path, base)
}

// mapToHostPath 将容器内逻辑路径按挂载映射为宿主机路径。
// 返回宿主机路径与挂载类型（bind / volume）；无挂载覆盖时返回空。
func mapToHostPath(logicalPath string, mounts []container.MountPoint) (hostPath, via string) {
	var best *container.MountPoint
	for i := range mounts {
		m := &mounts[i]
		if m.Type != `bind` && m.Type != `volume` {
			continue
		}
		if pathWithinMount(logicalPath, m.Destination) &&
			(best == nil || len(m.Destination) > len(best.Destination)) {
			best = m
		}
	}
	if best == nil {
		return ``, ``
	}
	rel := strings.TrimPrefix(logicalPath, best.Destination)
	rel = strings.TrimPrefix(rel, `/`)
	if rel == `` {
		return strings.TrimSuffix(best.Source, `/`), string(best.Type)
	}
	return strings.TrimSuffix(best.Source, `/`) + `/` + rel, string(best.Type)
}

// hostReadablePath 宿主机路径在面板文件系统中的实际访问路径
// （二进制宿主机安装：本机路径原样返回）
func (s *Service) hostReadablePath(hostPath string) string {
	return hostPath
}

// readViaDockerAPI 经 Docker API 从容器复制单个文件内容。
func (s *Service) readViaDockerAPI(containerID, logicalPath string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
	defer cancel()
	cli, err := s.newDockerClient()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.CopyFromContainer(ctx, containerID,
		client.CopyFromContainerOptions{SourcePath: logicalPath})
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Content.Close() }()
	return extractRegularFile(res.Content)
}

// listViaDockerAPI 经 Docker API 列出容器内目录中的 .conf 文件名。
func (s *Service) listViaDockerAPI(containerID, dir string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
	defer cancel()
	cli, err := s.newDockerClient()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.CopyFromContainer(ctx, containerID,
		client.CopyFromContainerOptions{SourcePath: dir})
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Content.Close() }()
	return listTarConfNames(res.Content)
}

// extractRegularFile 从 tar 归档中提取首个普通文件内容。
func extractRegularFile(r io.Reader) ([]byte, error) {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New(`归档中没有普通文件`)
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
}

// listTarConfNames 列出 tar 归档内根目录下的 .conf 文件名。
func listTarConfNames(r io.Reader) ([]string, error) {
	tr := tar.NewReader(r)
	out := []string{}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		name := strings.TrimPrefix(hdr.Name, `./`)
		if hdr.Typeflag == tar.TypeReg &&
			!strings.Contains(name, `/`) && strings.HasSuffix(name, `.conf`) {
			out = append(out, name)
		}
	}
}
