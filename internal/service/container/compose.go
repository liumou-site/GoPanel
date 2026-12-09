// compose.go Docker Compose 编排项目列表与操作。
package container

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// maxComposeFileSize 允许读取的 compose YAML 最大字节数（256KB）。
const maxComposeFileSize = 256 * 1024

// ComposeItem 编排项目概览。
type ComposeItem struct {
	Name           string   `json:"name"`            // 项目名称
	Status         string   `json:"status"`          // running / stopped / partial
	ContainerCount int      `json:"container_count"` // 容器总数
	RunningCount   int      `json:"running_count"`   // 运行中容器数
	ConfigFiles    []string `json:"config_files"`    // compose 配置文件路径列表
	Services       []string `json:"services"`        // 包含的服务名列表
	CreatedAt      int64    `json:"created_at"`      // 项目内最新容器的创建时间（Unix 秒；列表按此倒序）
	// Engine / Owner / Endpoint 项目所属引擎（多引擎聚合时返回）：
	// 同名项目可能同时存在于 Docker 与某个用户的 Podman，操作需带回 Endpoint。
	Engine   string `json:"engine,omitempty"`   // 引擎类型（docker / kiri / podman / nerdctl）
	Owner    string `json:"owner,omitempty"`    // 端点所属宿主用户（rootless 引擎）
	Endpoint string `json:"endpoint,omitempty"` // 引擎端点地址
	// IsManaged 是否面板管理的编排（配置文件位于面板工作目录内，如商店应用
	// 安装目录）：删除时允许勾选一并删除编排目录；外部编排只清理容器与配置文件
	IsManaged bool `json:"is_managed"`
}

// ListComposeProjects 按 compose label 分组列出所有编排项目（全部引擎）。
// 自定义编排（面板 data/compose 目录内）即使当前没有容器（启动失败 /
// 容器已删除）也一并列出，保证可见可编辑。
func (s *Service) ListComposeProjects() ([]ComposeItem, error) {
	return s.ListComposeProjectsFiltered(``)
}

// accumulateComposeProjects 按 compose label 把容器聚合成编排项目概览：
// 项目 CreatedAt 取组内容器创建时间的最大值，输出按其倒序（最近更新 /
// 重建过容器的项目排前面），时间相同的按项目名稳定排序。纯函数便于单测。
func accumulateComposeProjects(items []container.Summary) []ComposeItem {
	type accum struct {
		item     ComposeItem         // 聚合中的项目概览
		configs  map[string]struct{} // 配置文件去重集合
		services map[string]struct{} // 服务名去重集合（重建容器可能同名多实例）
	}
	groups := map[string]*accum{}
	for _, c := range items {
		project, ok := c.Labels[composeLabelProject]
		if !ok || strings.Compare(project, ``) == 0 {
			continue
		}
		g, exists := groups[project]
		if !exists {
			g = &accum{item: ComposeItem{Name: project}, configs: map[string]struct{}{}, services: map[string]struct{}{}}
			groups[project] = g
		}
		g.item.ContainerCount++
		if c.Created > g.item.CreatedAt {
			g.item.CreatedAt = c.Created
		}
		if strings.EqualFold(string(c.State), `running`) {
			g.item.RunningCount++
		}
		if cfg := c.Labels[composeLabelConfigFiles]; strings.Compare(cfg, ``) != 0 {
			for _, f := range strings.Split(cfg, `,`) {
				f = strings.TrimSpace(f)
				if strings.Compare(f, ``) != 0 {
					g.configs[f] = struct{}{}
				}
			}
		}
		if svc := c.Labels[composeLabelService]; strings.Compare(svc, ``) != 0 {
			if _, dup := g.services[svc]; !dup {
				g.services[svc] = struct{}{}
				g.item.Services = append(g.item.Services, svc)
			}
		}
	}

	out := make([]ComposeItem, 0, len(groups))
	for _, g := range groups {
		// 状态判定
		switch g.item.RunningCount {
		case 0:
			g.item.Status = `stopped`
		case g.item.ContainerCount:
			g.item.Status = `running`
		default:
			g.item.Status = `partial`
		}
		for f := range g.configs {
			g.item.ConfigFiles = append(g.item.ConfigFiles, f)
		}
		sort.Strings(g.item.ConfigFiles)
		sort.Strings(g.item.Services)
		out = append(out, g.item)
	}
	// 按项目内最新容器的创建时间倒序：最近更新（创建/重建过容器）的项目排在
	// 前面；时间相同的按项目名稳定排序
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ComposeProjectContainers 编排项目下的容器摘要。
type ComposeProjectContainers struct {
	Name    string `json:"name"`    // 容器名
	ID      string `json:"id"`      // 容器 ID
	Image   string `json:"image"`   // 镜像
	State   string `json:"state"`   // 容器状态（running/exited 等）
	Status  string `json:"status"`  // 人类可读状态描述
	Service string `json:"service"` // 所属 compose 服务名
}

// ComposeFileView 编排项目的 YAML 文件内容。
type ComposeFileView struct {
	Name       string `json:"name"`        // 项目名
	ConfigFile string `json:"config_file"` // compose 配置文件路径
	Content    string `json:"content"`     // YAML 文件内容
	// TaskId 强制拉取镜像更新服务时创建的后台任务 ID（前端轮询进度弹窗用）
	TaskId string `json:"task_id,omitempty"`
}

// GetComposeContainers 按 project label 过滤默认引擎上的容器列表。
func (s *Service) GetComposeContainers(project string) ([]ComposeProjectContainers, error) {
	return s.GetComposeContainersAt(project, ``)
}

// GetComposeContainersAt 按 project label 过滤指定引擎上的容器列表。
func (s *Service) GetComposeContainersAt(project, endpoint string) ([]ComposeProjectContainers, error) {
	target, err := composeTarget(endpoint)
	if err != nil {
		return nil, err
	}
	return listComposeContainersAt(target, project)
}

// listComposeContainersAt 查询单个引擎端点下某编排项目的容器。
func listComposeContainersAt(target EngineTarget, project string) ([]ComposeProjectContainers, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := target.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}
	out := make([]ComposeProjectContainers, 0)
	for _, c := range containers.Items {
		if strings.Compare(c.Labels[composeLabelProject], project) != 0 {
			continue
		}
		name := ``
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], `/`)
		}
		out = append(out, ComposeProjectContainers{
			Name:    name,
			ID:      c.ID,
			Image:   c.Image,
			State:   string(c.State),
			Status:  c.Status,
			Service: c.Labels[`com.docker.compose.service`],
		})
	}
	return out, nil
}

// GetComposeFile 读取默认引擎上编排项目的 compose YAML 文件内容。
func (s *Service) GetComposeFile(project string) (*ComposeFileView, error) {
	return s.GetComposeFileAt(project, ``)
}

// GetComposeFileAt 读取指定引擎上编排项目的 compose YAML 文件内容。
func (s *Service) GetComposeFileAt(project, endpoint string) (*ComposeFileView, error) {
	configPath, err := s.composeConfigPathAt(project, endpoint)
	if err != nil {
		return nil, err
	}
	if strings.Compare(configPath, ``) == 0 {
		return &ComposeFileView{Name: project, Content: ``}, nil
	}
	// 二进制宿主机安装：label 中的路径即宿主机路径，直接读取
	data, err := readFileLimit(configPath, maxComposeFileSize)
	if err != nil {
		return &ComposeFileView{Name: project, ConfigFile: configPath, Content: ``}, nil
	}
	return &ComposeFileView{Name: project, ConfigFile: configPath, Content: string(data)}, nil
}

// readFileLimit 读取文件并限制最大大小。
func readFileLimit(path string, max int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > max {
		return nil, fmt.Errorf("文件过大: %d 字节", info.Size())
	}
	// #nosec G304 -- 路径为编排项目目录内的固定 compose 文件名
	return os.ReadFile(path)
}
