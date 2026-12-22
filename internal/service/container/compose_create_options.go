// compose_create_options.go 创建编排的选项结构与变量（.env）落盘。
//
// 创建弹窗支持配置编排文件中的变量：前端自动提取 ${VAR} / ${VAR:-默认值}
// 等插值写法，后端按统一 envfile 规范写入项目目录 .env（与编排文件同目录，
// docker compose 会自动加载），并生成脱敏模板 .env.example。
package container

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// ComposeCreateOptions 创建自定义编排的输入参数（参数结构体，控制函数参数个数）。
type ComposeCreateOptions struct {
	Name      string            // 编排项目名（小写字母数字开头，即目录名）
	Content   string            // compose YAML 文件完整内容
	Endpoint  string            // 目标引擎端点（留空=默认引擎）
	Engine    string            // 目标引擎类型（只给类型时必须能唯一确定端点）
	Variables map[string]string // 编排变量（写入项目目录 .env）
}

// composeVarNamePattern 变量名：字母或下划线开头，仅含字母、数字、下划线。
var composeVarNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// normalizeComposeVariables 校验并归一变量表：去空白键、校验变量名合法、限制
// 合并后的 .env 大小。无有效变量时返回 nil。
func normalizeComposeVariables(vars map[string]string) (map[string]string, error) {
	if len(vars) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		key := strings.TrimSpace(k)
		if strings.Compare(key, ``) == 0 {
			continue
		}
		if !composeVarNamePattern.MatchString(key) {
			return nil, fmt.Errorf(`变量名不合法：%q（仅允许字母、数字、下划线，且不能以数字开头）`, k)
		}
		out[key] = v
	}
	if len(out) == 0 {
		return nil, nil
	}
	rendered, _ := envfile.Merge(``, out)
	if err := envfile.Validate(envfile.BuildManual(rendered)); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateComposeWithOptions 按完整选项创建自定义编排。
func (s *Service) CreateComposeWithOptions(opts ComposeCreateOptions) (string, error) {
	name, err := s.validateComposeCreate(opts.Name, opts.Content)
	if err != nil {
		return ``, err
	}
	vars, err := normalizeComposeVariables(opts.Variables)
	if err != nil {
		return ``, err
	}
	target, err := s.resolveCreateTarget(opts.Endpoint, opts.Engine)
	if err != nil {
		return ``, err
	}
	if _, _, err := newComposeRunnerAt(target).resolveBinary(); err != nil {
		return ``, fmt.Errorf(`宿主环境缺少可用的 compose 命令，无法创建编排`)
	}
	tc := &composeTaskContext{
		project:    name,
		content:    opts.Content,
		configPath: composeCustomPath(name),
		target:     target,
		variables:  vars,
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDocker,
		Operate:      taskdata.OperateComposeCreate,
		Name:         fmt.Sprintf(`创建编排 [%s]`, name),
		ResourceUuid: composeTaskKey(target.Endpoint, name),
	},
		tasksvc.Step{Name: `写入编排文件`, Fn: taskStepCreateComposeDir(tc)},
		tasksvc.Step{Name: `解析镜像清单`, Fn: taskStepResolveImages(tc)},
		tasksvc.Step{Name: `拉取镜像`, Fn: taskStepPullImages(tc, s)},
		tasksvc.Step{Name: `启动服务`, Fn: taskStepUpCreate(tc)},
	)
}

// writeComposeCreateVars 将创建时配置的变量写入项目目录 .env 与 .env.example。
// 无变量时不创建 .env。
func writeComposeCreateVars(project string, vars map[string]string) error {
	if len(vars) == 0 {
		return nil
	}
	dir := composeCustomDir(project)
	envContent, _ := envfile.Merge(``, vars)
	envContent = envfile.BuildManual(envContent)
	if err := os.WriteFile(envfile.ManualEnvPath(dir), []byte(envContent), 0o600); err != nil {
		return fmt.Errorf(`写入环境变量文件失败: %v`, err)
	}
	if _, err := envfile.WriteExample(filepath.Join(dir, envfile.ExampleFileName), vars); err != nil {
		return fmt.Errorf(`写入变量模板失败: %v`, err)
	}
	return nil
}
