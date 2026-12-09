// compose_extra.go 编排项目文件编辑 / 日志聚合 / 环境变量解析。
package container

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"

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

// composeConfigPath 定位编排项目的 compose 配置文件路径（容器路径形式），
// 未找到返回空串。自定义编排（面板 data/compose 目录）当前没有容器时
// 容器 label 缺失，回退按约定路径解析，保证文件编辑 / 环境变量 / 目录
// 浏览对「已创建未启动」的项目同样可用。
// composeConfigPathAt 在指定引擎上定位编排项目的 compose 配置文件路径。
// 自定义编排的目录回退只对默认引擎生效 —— data/compose 目录属于面板宿主，
// 不会出现在其他用户的 rootless 引擎里。
func (s *Service) composeConfigPathAt(project, endpoint string) (string, error) {
	target, err := composeTarget(endpoint)
	if err != nil {
		return ``, err
	}
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := target.client()
	if err != nil {
		return ``, err
	}
	defer func() { _ = cli.Close() }()
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return ``, err
	}
	for _, c := range containers.Items {
		if strings.Compare(c.Labels[composeLabelProject], project) != 0 {
			continue
		}
		if cfg := c.Labels[`com.docker.compose.project.config_files`]; strings.Compare(cfg, ``) != 0 {
			return strings.TrimSpace(strings.Split(cfg, `,`)[0]), nil
		}
	}
	// 回退只接受合法项目名且必须位于 data/compose 下；容器 label 的
	// project 名来自外部编排，不能直接参与路径拼接。
	defaultEndpoint, _, derr := ResolveEndpoint()
	if derr != nil || strings.Compare(target.Endpoint, defaultEndpoint) != 0 {
		return ``, nil
	}
	if dir, ok := safeComposeCustomDir(project); ok {
		if file := composeCustomFile(dir); strings.Compare(file, ``) != 0 {
			return file, nil
		}
	}
	return ``, nil
}

// prepareComposeSave 校验编排内容并定位配置文件宿主机路径（写盘由调用方决定时机）。
// 共用于同步保存（SaveComposeFile）与任务化强制更新（SaveComposeFileTask）。
func (s *Service) prepareComposeSave(project, content, endpoint string) (string, error) {
	if strings.Compare(strings.TrimSpace(project), ``) == 0 {
		return ``, fmt.Errorf(`项目名不能为空`)
	}
	if len(content) > composeSaveMaxBytes {
		return ``, fmt.Errorf(`编排文件过大（上限 %d 字节）`, composeSaveMaxBytes)
	}
	configPath, err := s.composeConfigPathAt(project, endpoint)
	if err != nil {
		return ``, err
	}
	if strings.Compare(configPath, ``) == 0 {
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
	return s.SaveComposeFileAt(project, content, ``)
}

// SaveComposeFileAt 校验并保存指定引擎上编排项目的 compose YAML 文件。
func (s *Service) SaveComposeFileAt(project, content, endpoint string) (*ComposeFileView, error) {
	configPath, err := s.prepareComposeSave(project, content, endpoint)
	if err != nil {
		return nil, err
	}
	// 二进制宿主机安装：label 中的路径即宿主机路径，直接写回
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		return nil, fmt.Errorf(`写入编排文件失败: %v`, err)
	}
	return &ComposeFileView{Name: project, ConfigFile: configPath, Content: content}, nil
}

// composeDirHost 返回编排项目所在目录的宿主机路径（compose 文件所在目录）。
// 未找到配置文件返回空串。
// composeDirHostAt 返回指定引擎上编排项目所在目录的宿主机路径。
func (s *Service) composeDirHostAt(project, endpoint string) (string, error) {
	configPath, err := s.composeConfigPathAt(project, endpoint)
	if err != nil {
		return ``, err
	}
	if strings.Compare(configPath, ``) == 0 {
		return ``, nil
	}
	return filepath.Dir(configPath), nil
}

// ComposeEnv 读取编排项目 compose 文件同目录下的 .env 文件（项目级环境变量，
// KEY=VALUE 文本）。.env 不存在时 Exists=false、Content 为空（前端可直接新建保存）。
func (s *Service) ComposeEnv(project string) (*ComposeEnvView, error) {
	return s.ComposeEnvAt(project, ``)
}

// ComposeEnvAt 读取指定引擎上编排项目的 .env 文件。
func (s *Service) ComposeEnvAt(project, endpoint string) (*ComposeEnvView, error) {
	if strings.Compare(strings.TrimSpace(project), ``) == 0 {
		return nil, fmt.Errorf(`项目名不能为空`)
	}
	dir, err := s.composeDirHostAt(project, endpoint)
	if err != nil {
		return nil, err
	}
	if strings.Compare(dir, ``) == 0 {
		return &ComposeEnvView{Name: project}, nil
	}
	envPath := envfile.ManualEnvPath(dir)
	out := &ComposeEnvView{Name: project, Dir: dir, EnvPath: envPath, Example: envfile.ExampleFileName}
	// #nosec G304 -- 路径为编排项目目录内的 .env 文件（envPath 由 compose 目录派生）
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
