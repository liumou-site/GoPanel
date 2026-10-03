// compose_extra.go 编排项目文件编辑 / 日志聚合 / 环境变量解析。
package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou.site/GoPanel/internal/service/envfile"

	"github.com/moby/moby/client"
	"gopkg.in/yaml.v3"
)

// composeSaveMaxBytes 允许保存的 compose YAML 最大字节数（1MB）。
const composeSaveMaxBytes = 1 << 20

// ComposeEnvView 编排项目 .env 环境变量视图（项目级，不分服务）。
// 直接读写 compose 文件同目录下的 .env 文件（KEY=VALUE 文本）。
type ComposeEnvView struct {
	Name    string `json:"name"`     // 项目名
	Dir     string `json:"dir"`      // 编排目录（宿主机路径）
	EnvPath string `json:"env_path"` // .env 文件（宿主机路径）
	Exists  bool   `json:"exists"`   // .env 是否存在
	Content string `json:"content"`  // .env 文件内容（不存在时为空串）
	// Example 脱敏模板文件名（.env.example，固定放项目根目录 = 编排文件同目录）
	Example string `json:"example"`
}

// ComposeLogsView 编排项目日志聚合视图。
type ComposeLogsView struct {
	Logs string `json:"logs"` // 聚合后的日志文本（按容器分节）
}

// composeConfigPath 定位编排项目的 compose 配置文件路径（容器路径形式），
// 未找到返回空串。
func (s *Service) composeConfigPath(project string) (string, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return ``, err
	}
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return ``, err
	}
	for _, c := range containers.Items {
		if c.Labels[composeLabelProject] != project {
			continue
		}
		if cfg := c.Labels[`com.docker.compose.project.config_files`]; cfg != `` {
			return strings.TrimSpace(strings.Split(cfg, `,`)[0]), nil
		}
	}
	return ``, nil
}

// prepareComposeSave 校验编排内容并定位配置文件宿主机路径（写盘由调用方决定时机）。
// 共用于同步保存（SaveComposeFile）与任务化强制更新（SaveComposeFileTask）。
func (s *Service) prepareComposeSave(project, content string) (string, error) {
	if strings.TrimSpace(project) == `` {
		return ``, fmt.Errorf(`项目名不能为空`)
	}
	if len(content) > composeSaveMaxBytes {
		return ``, fmt.Errorf(`编排文件过大（上限 %d 字节）`, composeSaveMaxBytes)
	}
	configPath, err := s.composeConfigPath(project)
	if err != nil {
		return ``, err
	}
	if configPath == `` {
		return ``, fmt.Errorf(`未找到编排项目 %s 的配置文件`, project)
	}
	// YAML 合法性校验（解析失败则不落盘）
	var raw interface{}
	if err := yaml.Unmarshal([]byte(content), &raw); err != nil {
		return ``, fmt.Errorf(`YAML 语法错误: %v`, err)
	}
	return configPath, nil
}

// SaveComposeFile 校验并保存编排项目的 compose YAML 文件。
// 内容必须是合法的 YAML（避免写坏配置），写回宿主机挂载路径。
// 需要强制拉取镜像并重建容器时走 SaveComposeFileTask 的任务化路径。
func (s *Service) SaveComposeFile(project, content string) (*ComposeFileView, error) {
	configPath, err := s.prepareComposeSave(project, content)
	if err != nil {
		return nil, err
	}
	// 二进制宿主机安装：label 中的路径即宿主机路径，直接写回
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		return nil, fmt.Errorf(`写入编排文件失败: %v`, err)
	}
	return &ComposeFileView{Name: project, ConfigFile: configPath, Content: content}, nil
}

// ComposeLogs 聚合编排项目下所有容器的日志（每个容器取末尾 tail 行）。
// 输出按容器分节，便于定位日志来源。
func (s *Service) ComposeLogs(project string, tail int) (*ComposeLogsView, error) {
	if tail <= 0 || tail > 500 {
		tail = 200
	}
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	for _, c := range containers.Items {
		if c.Labels[composeLabelProject] != project {
			continue
		}
		name := strings.TrimPrefix(c.Names[0], `/`)
		reader, err := cli.ContainerLogs(ctx, c.ID, client.ContainerLogsOptions{
			ShowStdout: true, ShowStderr: true, Tail: fmt.Sprintf(`%d`, tail),
		})
		if err != nil {
			sb.WriteString(fmt.Sprintf(`[%s] 读取日志失败: %v`+"\n", name, err))
			continue
		}
		raw, readErr := readLimited(reader, maxLogBytes)
		reader.Close()
		if readErr != nil {
			sb.WriteString(fmt.Sprintf(`[%s] 读取日志失败: %v`+"\n", name, readErr))
			continue
		}
		sb.WriteString(fmt.Sprintf(`===== %s =====`+"\n", name))
		sb.WriteString(sanitizeLog(raw))
		if !strings.HasSuffix(sb.String(), "\n") {
			sb.WriteString("\n")
		}
	}
	return &ComposeLogsView{Logs: sb.String()}, nil
}

// composeDirHost 返回编排项目所在目录的宿主机路径（compose 文件所在目录）。
// 未找到配置文件返回空串。
func (s *Service) composeDirHost(project string) (string, error) {
	configPath, err := s.composeConfigPath(project)
	if err != nil {
		return ``, err
	}
	if configPath == `` {
		return ``, nil
	}
	return filepath.Dir(configPath), nil
}

// ComposeEnv 读取编排项目 compose 文件同目录下的 .env 文件（项目级环境变量，
// KEY=VALUE 文本）。.env 不存在时 Exists=false、Content 为空（前端可直接新建保存）。
func (s *Service) ComposeEnv(project string) (*ComposeEnvView, error) {
	if strings.TrimSpace(project) == `` {
		return nil, fmt.Errorf(`项目名不能为空`)
	}
	dir, err := s.composeDirHost(project)
	if err != nil {
		return nil, err
	}
	if dir == `` {
		return &ComposeEnvView{Name: project}, nil
	}
	envPath := envfile.ManualEnvPath(dir)
	out := &ComposeEnvView{Name: project, Dir: dir, EnvPath: envPath, Example: envfile.ExampleFileName}
	data, err := os.ReadFile(envPath)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, fmt.Errorf(`读取 .env 失败: %v`, err)
	}
	if len(data) > composeSaveMaxBytes {
		return nil, fmt.Errorf(`.env 文件过大（上限 %d 字节）`, composeSaveMaxBytes)
	}
	out.Exists = true
	out.Content = string(data)
	return out, nil
}
