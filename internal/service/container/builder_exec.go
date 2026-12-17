// builder_exec.go Docker Buildx 命令执行与列表输出解析。
package container

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// builderRunner 宿主机 docker buildx 命令执行器。
type builderRunner struct{}

// run 执行 docker 命令并返回标准输出；非零退出时把 stderr 原文透传给调用方。
func (r *builderRunner) run(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	return r.runWithEnv(ctx, timeout, nil, args...)
}

// runWithEnv 执行 docker 命令并允许附加环境变量覆盖。
func (r *builderRunner) runWithEnv(ctx context.Context, timeout time.Duration, extraEnv []string, args ...string) (string, error) {
	bin, err := exec.LookPath(`docker`)
	if err != nil {
		return ``, fmt.Errorf(`未找到 docker 命令，无法使用构建器管理`)
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// #nosec G204 -- docker 路径来自 LookPath，子命令与参数均来自本包校验后的白名单，不经过 shell。
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = builderProcessEnv()
	if len(extraEnv) > 0 {
		cmd.Env = mergeEnvOverrides(cmd.Env, extraEnv)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			return ``, fmt.Errorf(`docker %s 执行超时（%s）`, builderSubcommand(args), timeout)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == `` {
			msg = err.Error()
		}
		return ``, fmt.Errorf(`docker %s 失败：%s`, builderSubcommand(args), msg)
	}
	return stdout.String(), nil
}

// builderSubcommand 取 buildx 子命令名称，用于错误提示（如 "buildx create"）。
func builderSubcommand(args []string) string {
	if len(args) == 0 {
		return `buildx`
	}
	if len(args) == 1 {
		return args[0]
	}
	return args[0] + ` ` + args[1]
}

// builderProcessEnv 继承进程环境，并把 DOCKER_HOST 对齐到面板当前选中的引擎端点，
// 避免宿主机默认 docker context 与面板设置不一致时操作到另一套守护进程。
func builderProcessEnv() []string {
	env := os.Environ()
	endpoint, err := resolveEndpointCached()
	if err != nil || strings.TrimSpace(endpoint) == `` {
		return env
	}
	out := make([]string, 0, len(env)+1)
	for _, item := range env {
		if strings.HasPrefix(item, `DOCKER_HOST=`) {
			continue
		}
		out = append(out, item)
	}
	return append(out, `DOCKER_HOST=`+endpoint)
}

type builderRaw struct {
	Name         string           `json:"Name"`
	Driver       string           `json:"Driver"`
	LastActivity string           `json:"LastActivity"`
	Dynamic      bool             `json:"Dynamic"`
	Nodes        []builderRawNode `json:"Nodes"`
}

type builderRawNode struct {
	Name       string            `json:"Name"`
	Endpoint   string            `json:"Endpoint"`
	Status     string            `json:"Status"`
	Version    string            `json:"Version"`
	Platforms  []string          `json:"Platforms"`
	Labels     map[string]string `json:"Labels"`
	Flags      []string          `json:"Flags"`
	DriverOpts map[string]string `json:"DriverOpts"`
}

// parseBuilderListJSON 解析 buildx ls --format json 的逐行 JSON 输出。
func parseBuilderListJSON(output string) ([]Builder, error) {
	out := make([]Builder, 0)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == `` {
			continue
		}
		var raw builderRaw
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return nil, fmt.Errorf(`解析构建器列表失败：%v`, err)
		}
		builder := Builder{
			Name:         raw.Name,
			Driver:       raw.Driver,
			Dynamic:      raw.Dynamic,
			LastActivity: raw.LastActivity,
			Nodes:        make([]BuilderNode, 0, len(raw.Nodes)),
		}
		for _, node := range raw.Nodes {
			builder.Nodes = append(builder.Nodes, BuilderNode{
				Name:            node.Name,
				Endpoint:        node.Endpoint,
				Status:          node.Status,
				BuildkitVersion: node.Version,
				Platforms:       node.Platforms,
				Labels:          node.Labels,
				Flags:           node.Flags,
				DriverOpts:      node.DriverOpts,
			})
		}
		builder.NodeCount = len(builder.Nodes)
		builder.Status = aggregateBuilderStatus(builder.Nodes)
		out = append(out, builder)
	}
	return out, nil
}

// aggregateBuilderStatus 汇总节点状态：任一节点运行即视为运行中，其次 inactive。
func aggregateBuilderStatus(nodes []BuilderNode) string {
	if len(nodes) == 0 {
		return `unknown`
	}
	fallback := ``
	for _, node := range nodes {
		status := strings.ToLower(strings.TrimSpace(node.Status))
		if status == `running` {
			return `running`
		}
		if status != `` && fallback == `` {
			fallback = status
		}
	}
	if fallback != `` {
		return fallback
	}
	return `unknown`
}

// parseCurrentBuilder 从 docker buildx ls 文本输出第一列提取带 * 的构建器名称。
func parseCurrentBuilder(output string) string {
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == `` || strings.HasPrefix(trimmed, `\_`) || strings.HasPrefix(trimmed, `\\_`) {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			continue
		}
		token := fields[0]
		if !strings.HasSuffix(token, `*`) {
			continue
		}
		name := strings.TrimSuffix(token, `*`)
		if name != `` && name != `NAME/NODE` {
			return name
		}
	}
	return ``
}

// fillBuilderCacheSizes 汇总每个构建器的 BuildKit 缓存大小；单个失败不影响列表返回。
func (r *builderRunner) fillBuilderCacheSizes(ctx context.Context, builders []Builder) {
	for i := range builders {
		args := builderDiskUsageArgs(builders[i])
		var raw string
		var err error
		if builderIsDockerContext(builders[i]) {
			raw, err = r.runContextIsolated(ctx, builderQueryTimeout, args...)
		} else {
			raw, err = r.run(ctx, builderQueryTimeout, args...)
		}
		if err != nil {
			continue
		}
		if total, err := parseBuildxDUOutlet(raw); err == nil {
			builders[i].CacheBytes = &total
		}
	}
}

// builderIsDockerContext 判断构建器是否为 Docker context 关联的构建器。
func builderIsDockerContext(b Builder) bool {
	return strings.EqualFold(b.Driver, `docker`) && b.Name != `default` &&
		len(b.Nodes) > 0 && strings.Compare(b.Nodes[0].Endpoint, b.Name) == 0
}

// builderDiskUsageArgs 构造 buildx du 参数：docker context 构建器需显式指定 context。
func builderDiskUsageArgs(b Builder) []string {
	if builderIsDockerContext(b) {
		return []string{`--context=` + b.Name, `buildx`, `du`}
	}
	return []string{`buildx`, `du`, `--builder`, b.Name}
}

// parseBuildxDUOutlet 从 buildx du 文本输出读取 Total 行的缓存总量。
func parseBuildxDUOutlet(output string) (int64, error) {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `Total:`) {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, `Total:`))
		return parseBuilderHumanBytes(value)
	}
	return 0, fmt.Errorf(`未找到 Total 缓存统计`)
}

// parseBuilderHumanBytes 解析 docker/go-units 风格的人类可读容量（十进制单位）。
func parseBuilderHumanBytes(raw string) (int64, error) {
	text := strings.TrimSpace(raw)
	if text == `` {
		return 0, fmt.Errorf(`容量为空`)
	}
	split := 0
	for split < len(text) && ((text[split] >= '0' && text[split] <= '9') || text[split] == '.') {
		split++
	}
	if split == 0 {
		return 0, fmt.Errorf(`容量格式无效: %s`, raw)
	}
	value, err := strconv.ParseFloat(text[:split], 64)
	if err != nil {
		return 0, fmt.Errorf(`容量数值无效: %s`, raw)
	}
	unit := strings.ToLower(strings.TrimSpace(text[split:]))
	multipliers := map[string]float64{
		``: 1, `b`: 1, `k`: 1e3, `kb`: 1e3, `kib`: 1024,
		`m`: 1e6, `mb`: 1e6, `mib`: 1024 * 1024,
		`g`: 1e9, `gb`: 1e9, `gib`: 1024 * 1024 * 1024,
		`t`: 1e12, `tb`: 1e12, `tib`: 1024 * 1024 * 1024 * 1024,
	}
	mult, ok := multipliers[unit]
	if !ok {
		return 0, fmt.Errorf(`未知容量单位: %s`, raw)
	}
	return int64(value * mult), nil
}

// mergeEnvOverrides 用附加环境变量覆盖同名环境变量。
func mergeEnvOverrides(env, overrides []string) []string {
	keys := make(map[string]bool, len(overrides))
	for _, item := range overrides {
		if idx := strings.IndexByte(item, '='); idx > 0 {
			keys[item[:idx]] = true
		}
	}
	out := make([]string, 0, len(env)+len(overrides))
	for _, item := range env {
		idx := strings.IndexByte(item, '=')
		if idx > 0 && keys[item[:idx]] {
			continue
		}
		out = append(out, item)
	}
	return append(out, overrides...)
}
