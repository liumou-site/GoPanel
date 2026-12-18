// builder.go Docker Buildx 构建器管理：列表 / 创建 / 切换 / 启动 / 停止 / 清理缓存 / 删除。
//
// 构建器实例由 Docker Buildx CLI 管理（BuildKit 实例并非 Docker Engine API 对象），
// 因此统一通过宿主机 docker buildx 子命令操作；所有参数在此做白名单与格式校验，
// 底层报错原文透传给前端展示。
package container

import (
	"context"
	"fmt"
	"strings"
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
	CacheBytes   *int64        `json:"cache_bytes,omitempty"`
	Nodes        []BuilderNode `json:"nodes"`
}

// BuilderCreateInput 创建构建器入参。
type BuilderCreateInput struct {
	Name            string   `json:"name"`
	Driver          string   `json:"driver"`
	Endpoint        string   `json:"endpoint"`
	Node            string   `json:"node"`
	Platforms       []string `json:"platforms"`
	DriverOpts      []string `json:"driver_opts"`
	BuildkitdFlags  string   `json:"buildkitd_flags"`
	RegistryMirrors []string `json:"registry_mirrors"`
	Use             bool     `json:"use"`
	Bootstrap       bool     `json:"bootstrap"`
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
	r.fillBuilderCacheSizes(context.Background(), builders)
	return builders, nil
}

// CreateBuilder 创建构建器实例。
func (s *Service) CreateBuilder(input *BuilderCreateInput) (string, error) {
	if input == nil {
		return ``, fmt.Errorf(`构建器参数不能为空`)
	}
	spec, err := buildBuilderCreateArgs(input)
	if err != nil {
		return ``, err
	}
	s.builderMu.Lock()
	defer s.builderMu.Unlock()
	timeout := builderActionTimeout
	if input.Bootstrap {
		timeout = builderBootstrapTimeout
	}
	args := spec.Args
	if spec.ConfigText != `` {
		configPath, cleanup, cerr := writeBuilderBuildkitConfig(spec.ConfigText)
		if cerr != nil {
			return ``, cerr
		}
		defer cleanup()
		args = append(args, `--buildkitd-config`, configPath)
	}
	if spec.Endpoint != `` {
		args = append(args, spec.Endpoint)
	}
	r := &builderRunner{}
	if _, err := r.run(context.Background(), timeout, args...); err != nil {
		return ``, err
	}
	return spec.Name, nil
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
	if err == nil {
		return nil
	}
	// docker context 关联的构建器依赖 Docker 当前上下文，无法作为 buildx 构建器设为当前。
	if strings.Contains(err.Error(), `docker context use `+name) {
		return fmt.Errorf(`Docker context 构建器 %s 不支持设为当前`, name)
	}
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
	if err == nil {
		return nil
	}
	// docker context 关联的构建器不能直接 buildx rm，需要删除对应 context。
	if strings.Contains(err.Error(), `context builder cannot be removed`) {
		if _, cerr := r.run(context.Background(), builderActionTimeout, `context`, `rm`, name); cerr != nil {
			return cerr
		}
		return nil
	}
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
	out, err := r.run(context.Background(), builderPruneTimeout, `buildx`, `prune`, `--builder`, name, `--force`)
	if err == nil {
		return out, nil
	}
	// docker context 关联的构建器需要通过 --context 指定上下文后再清理缓存；
	// 使用隔离 Docker 配置避免修改面板当前选中的构建器。
	if strings.Contains(err.Error(), `--context=`+name) {
		return r.runContextIsolated(context.Background(), builderPruneTimeout, `--context=`+name, `buildx`, `prune`, `--force`)
	}
	return out, err
}
