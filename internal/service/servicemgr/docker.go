package servicemgr

// docker.go 服务以 Docker 容器运行时的探测能力。
//
// 直接使用 Docker Engine API（与 internal/service/container、database/docker.go 同款
// moby client），不依赖 docker CLI。能力：
//   - 按镜像关键字定位服务容器（运行中优先，其次已停止）；
//   - 读取容器挂载（bind / volume），将容器内路径映射为宿主机路径；
//   - 宿主机路径不可读时，经 Docker API CopyFromContainer 直接从容器复制文件/列目录。

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// dockerAPITimeout Docker API 调用超时
const dockerAPITimeout = 20 * time.Second

// newDockerClient 连接统一配置的容器引擎（Docker / Kiri）。
func (s *Service) newDockerClient() (*client.Client, error) {
	cli, _, err := containersvc.NewRuntimeClient()
	return cli, err
}

// dockerHost 返回当前生效端点，仅用于降级日志，不参与客户端构造。
func (s *Service) dockerHost() string {
	endpoint, _, err := containersvc.ResolveEndpoint()
	if err != nil || strings.Compare(strings.TrimSpace(endpoint), ``) == 0 {
		return `unix:///var/run/docker.sock`
	}
	return endpoint
}

// containerEndpointIndex 容器 → 引擎端点。服务探测会把多引擎聚合列表中的
// 容器记在这里，后续配置校验 / 重载 / 容器内读文件按容器归属端路由。
var (
	containerEndpointMu sync.RWMutex
	containerEndpoint   = map[string]string{}
)

// rememberContainerEndpoint 记住容器 ID / 名称所属的引擎端点。
func rememberContainerEndpoint(c *container.Summary, endpoint string) {
	if c == nil || strings.Compare(strings.TrimSpace(endpoint), ``) == 0 {
		return
	}
	containerEndpointMu.Lock()
	defer containerEndpointMu.Unlock()
	if strings.Compare(c.ID, ``) != 0 {
		containerEndpoint[c.ID] = endpoint
	}
	if name := containerNameOf(c); strings.Compare(name, ``) != 0 {
		// 名称可能在不同引擎重名；默认引擎排在聚合结果前面，先到先得。
		if _, ok := containerEndpoint[name]; !ok {
			containerEndpoint[name] = endpoint
		}
	}
}

// endpointForContainer 查容器所属引擎端点（找不到返回空，调用方回退默认引擎）。
func endpointForContainer(nameOrID string) string {
	containerEndpointMu.RLock()
	defer containerEndpointMu.RUnlock()
	return containerEndpoint[nameOrID]
}

// ContainerIsRemote 判定容器是否运行在远程引擎（tcp:// 端点）。
// 远程引擎的挂载 Source 是远端主机路径，面板本机无法直接写盘，
// 站点落盘目标据此标记不可写并给出明确提示，避免写到本机错误路径。
func (s *Service) ContainerIsRemote(id string) bool {
	endpoint := strings.ToLower(strings.TrimSpace(endpointForContainer(id)))
	return strings.Compare(endpoint, ``) != 0 && !strings.HasPrefix(endpoint, `unix://`)
}

// newDockerClientFor 按容器归属端点创建客户端；容器未登记时回退默认引擎。
func (s *Service) newDockerClientFor(nameOrID string) (*client.Client, error) {
	if endpoint := endpointForContainer(nameOrID); strings.Compare(endpoint, ``) != 0 {
		return containersvc.NewClientAt(endpoint)
	}
	return s.newDockerClient()
}

// listAllContainers 列出全部容器（含已停止）；失败返回 nil（降级为原生探测）。
//
// 默认引擎未确定（本机多引擎并存且用户还没选择）时，容器列表按全部可连引擎
// 聚合，避免「容器跑在 Docker、面板默认引擎是 Kiri/Podman」被误判为未安装。
// 每个容器都登记所属端点，后续 exec / 读配置按容器真正归属路由。
func (s *Service) listAllContainers() []container.Summary {
	if s.listFn != nil {
		return s.listFn()
	}
	targets, err := containersvc.ListRuntimeTargets()
	if err != nil {
		logger.Warn(`容器引擎列表解析失败，服务容器探测降级为原生模式`,
			zap.String(`docker_host`, s.dockerHost()), zap.Error(err))
		return nil
	}
	out := make([]container.Summary, 0, 32)
	type listResult struct {
		endpoint string
		items    []container.Summary
		err      error
	}
	results := make([]listResult, len(targets))
	var wg sync.WaitGroup
	for i := range targets {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), dockerAPITimeout)
			defer cancel()
			cli, cerr := containersvc.NewClientAt(targets[i].Endpoint)
			if cerr != nil {
				results[i] = listResult{endpoint: targets[i].Endpoint, err: cerr}
				return
			}
			res, lerr := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
			_ = cli.Close()
			if lerr != nil {
				results[i] = listResult{endpoint: targets[i].Endpoint, err: lerr}
				return
			}
			results[i] = listResult{endpoint: targets[i].Endpoint, items: res.Items}
		}(i)
	}
	wg.Wait()
	for _, result := range results {
		if result.err != nil {
			logger.Warn(`容器列表查询失败，跳过该端点`,
				zap.String(`endpoint`, result.endpoint), zap.Error(result.err))
			continue
		}
		for i := range result.items {
			c := result.items[i]
			rememberContainerEndpoint(&c, result.endpoint)
			out = append(out, c)
		}
	}
	return out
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
		NetworkMode: string(c.HostConfig.NetworkMode),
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
func mapToHostPath(logicalPath string, mounts []container.MountPoint) (hostPath string, via servicemgrdata.ReadVia) {
	var best *container.MountPoint
	for i := range mounts {
		m := &mounts[i]
		if strings.Compare(string(m.Type), `bind`) != 0 && strings.Compare(string(m.Type), `volume`) != 0 {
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
	if strings.Compare(rel, ``) == 0 {
		return strings.TrimSuffix(best.Source, `/`), servicemgrdata.ReadVia(best.Type)
	}
	return strings.TrimSuffix(best.Source, `/`) + `/` + rel, servicemgrdata.ReadVia(best.Type)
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
	cli, err := s.newDockerClientFor(containerID)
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
	cli, err := s.newDockerClientFor(containerID)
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
