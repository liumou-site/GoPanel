// builder.go Docker Buildx 构建器管理：列表 / 创建 / 切换 / 启动 / 停止 / 清理缓存 / 删除。
//
// 构建器实例由 Docker Buildx CLI 管理（BuildKit 实例并非 Docker Engine API 对象），
// 因此统一通过宿主机 docker buildx 子命令操作；所有参数在此做白名单与格式校验，
// 底层报错原文透传给前端展示。
package container

import (
	"context"
	"fmt"
	"time"
)

const (
	builderQueryTimeout     = 30 * time.Second
	builderActionTimeout    = 2 * time.Minute
	builderBootstrapTimeout = 5 * time.Minute
	builderPruneTimeout     = 5 * time.Minute
)

// BuilderNode 构建器节点信息（Buildx 节点）。
type BuilderNode struct {
	Name            string            `json:"name"`
	Endpoint        string            `json:"endpoint"`
	Status          string            `json:"status"`
	BuildkitVersion string            `json:"buildkit_version,omitempty"`
	Platforms       []string          `json:"platforms,omitempty"`
	Labels          map[string]string `json:"labels,omitempty"`
	Flags           []string          `json:"flags,omitempty"`
	DriverOpts      map[string]string `json:"driver_opts,omitempty"`
}

// Builder 构建器实例信息。
type Builder struct {
	Name         string        `json:"name"`
	Driver       string        `json:"driver"`
	Current      bool          `json:"current"`
	Dynamic      bool          `json:"dynamic"`
	Status       string        `json:"status"`
	NodeCount    int           `json:"node_count"`
	LastActivity string        `json:"last_activity,omitempty"`
	Nodes        []BuilderNode `json:"nodes"`
}

// BuilderCreateInput 创建构建器入参。
type BuilderCreateInput struct {
	Name           string   `json:"name"`
	Driver         string   `json:"driver"`
	Endpoint       string   `json:"endpoint"`
	Node           string   `json:"node"`
	Platforms      []string `json:"platforms"`
	DriverOpts     []string `json:"driver_opts"`
	BuildkitdFlags string   `json:"buildkitd_flags"`
	Use            bool     `json:"use"`
	Bootstrap      bool     `json:"bootstrap"`
}

// ListBuilders 查询全部构建器（含节点状态与当前选中标记）。
func (s *Service) ListBuilders() ([]Builder, error) {
	s.builderMu.Lock()
	defer s.builderMu.Unlock()
	return s.listBuildersLocked()
}

// listBuildersLocked 调用 buildx ls 并合并当前构建器标记，调用方需持有 builderMu。
func (s *Service) listBuildersLocked() ([]Builder, error) {
	r := &builderRunner{}
	raw, err := r.run(context.Background(), builderQueryTimeout, `buildx`, `ls`, `--format`, `json`)
	if err != nil {
		return nil, err
	}
	builders, err := parseBuilderListJSON(raw)
	if err != nil {
		return nil, err
	}
	// 文本列表仅用于提取带 * 的当前构建器：JSON 输出不包含 Current 字段。
	if plain, perr := r.run(context.Background(), builderQueryTimeout, `buildx`, `ls`); perr == nil {
		current := parseCurrentBuilder(plain)
		for i := range builders {
			builders[i].Current = builders[i].Name == current
		}
	}
	return builders, nil
}

// CreateBuilder 创建构建器实例。
func (s *Service) CreateBuilder(input *BuilderCreateInput) (string, error) {
	if input == nil {
		return ``, fmt.Errorf(`构建器参数不能为空`)
	}
	name, args, err := buildBuilderCreateArgs(input)
	if err != nil {
		return ``, err
	}
	s.builderMu.Lock()
	defer s.builderMu.Unlock()
	timeout := builderActionTimeout
	if input.Bootstrap {
		timeout = builderBootstrapTimeout
	}
	r := &builderRunner{}
	if _, err := r.run(context.Background(), timeout, args...); err != nil {
		return ``, err
	}
	return name, nil
}

// UseBuilder 将指定构建器设为当前默认构建器。
func (s *Service) UseBuilder(rawName string) error {
	name, err := validateBuilderName(rawName)
	if err != nil {
		return err
	}
	s.builderMu.Lock()
	defer s.builderMu.Unlock()
	r := &builderRunner{}
	_, err = r.run(context.Background(), builderActionTimeout, `buildx`, `use`, name)
	return err
}

// BootstrapBuilder 启动构建器（确保 BuildKit 节点已就绪）。
func (s *Service) BootstrapBuilder(rawName string) error {
	name, err := validateBuilderName(rawName)
	if err != nil {
		return err
	}
	s.builderMu.Lock()
	defer s.builderMu.Unlock()
	r := &builderRunner{}
	_, err = r.run(context.Background(), builderBootstrapTimeout, `buildx`, `inspect`, `--bootstrap`, name)
	return err
}

// StopBuilder 停止构建器实例。
func (s *Service) StopBuilder(rawName string) error {
	name, err := validateBuilderName(rawName)
	if err != nil {
		return err
	}
	s.builderMu.Lock()
	defer s.builderMu.Unlock()
	r := &builderRunner{}
	_, err = r.run(context.Background(), builderActionTimeout, `buildx`, `stop`, name)
	return err
}

// RemoveBuilder 删除构建器实例（强制确认由前端二次确认承担）。
func (s *Service) RemoveBuilder(rawName string) error {
	name, err := validateBuilderName(rawName)
	if err != nil {
		return err
	}
	s.builderMu.Lock()
	defer s.builderMu.Unlock()
	r := &builderRunner{}
	_, err = r.run(context.Background(), builderActionTimeout, `buildx`, `rm`, `--force`, name)
	return err
}

// PruneBuilder 清理指定构建器的构建缓存，返回 CLI 原始输出。
func (s *Service) PruneBuilder(rawName string) (string, error) {
	name, err := validateBuilderName(rawName)
	if err != nil {
		return ``, err
	}
	s.builderMu.Lock()
	defer s.builderMu.Unlock()
	r := &builderRunner{}
	return r.run(context.Background(), builderPruneTimeout, `buildx`, `prune`, `--builder`, name, `--force`)
}
