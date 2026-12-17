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
	"strings"
	"time"
)

// builderRunner 宿主机 docker buildx 命令执行器。
type builderRunner struct{}

// run 执行 docker 命令并返回标准输出；非零退出时把 stderr 原文透传给调用方。
func (r *builderRunner) run(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	bin, err := exec.LookPath(`docker`)
	if err != nil {
		return ``, fmt.Errorf(`未找到 docker 命令，无法使用构建器管理`)
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// #nosec G204 -- docker 路径来自 LookPath，子命令与参数均来自本包校验后的白名单，不经过 shell。
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = builderProcessEnv()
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
	endpoint, _, err := resolveEndpointCached()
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
