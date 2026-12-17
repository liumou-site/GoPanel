// builder_validate.go Docker Buildx 构建器入参校验与参数组装。
package container

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	builderNamePattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	builderPlatformPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*(/[A-Za-z0-9][A-Za-z0-9_.-]*)?$`)
)

// buildBuilderCreateArgs 校验创建参数并组装 docker buildx create 参数。
func buildBuilderCreateArgs(input *BuilderCreateInput) (string, []string, error) {
	name, err := validateBuilderName(input.Name)
	if err != nil {
		return ``, nil, err
	}
	driver := strings.TrimSpace(input.Driver)
	if driver == `` {
		driver = `docker-container`
	}
	switch driver {
	case `docker-container`, `kubernetes`, `remote`:
	default:
		return ``, nil, fmt.Errorf(`不支持的构建器驱动：%s（可选 docker-container、kubernetes、remote）`, driver)
	}
	endpoint := strings.TrimSpace(input.Endpoint)
	if err := validateBuilderArg(`构建器端点`, endpoint, 512); err != nil {
		return ``, nil, err
	}
	if strings.HasPrefix(endpoint, `-`) {
		return ``, nil, fmt.Errorf(`构建器端点不能以 - 开头`)
	}
	node := strings.TrimSpace(input.Node)
	if node != `` {
		if node, err = validateBuilderName(node); err != nil {
			return ``, nil, fmt.Errorf(`节点%s`, err.Error())
		}
	}
	args := []string{`buildx`, `create`, `--name`, name, `--driver`, driver}
	if node != `` {
		args = append(args, `--node`, node)
	}
	platforms, err := normalizeBuilderPlatforms(input.Platforms)
	if err != nil {
		return ``, nil, err
	}
	for _, platform := range platforms {
		args = append(args, `--platform`, platform)
	}
	opts, err := normalizeBuilderDriverOpts(input.DriverOpts)
	if err != nil {
		return ``, nil, err
	}
	for _, opt := range opts {
		args = append(args, `--driver-opt`, opt)
	}
	flags := strings.TrimSpace(input.BuildkitdFlags)
	if err := validateBuilderArg(`BuildKit 启动参数`, flags, 2048); err != nil {
		return ``, nil, err
	}
	if flags != `` {
		args = append(args, `--buildkitd-flags`, flags)
	}
	if input.Use {
		args = append(args, `--use`)
	}
	if input.Bootstrap {
		args = append(args, `--bootstrap`)
	}
	if endpoint != `` {
		args = append(args, endpoint)
	}
	return name, args, nil
}

func validateBuilderName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == `` {
		return ``, fmt.Errorf(`构建器名称不能为空`)
	}
	if !builderNamePattern.MatchString(name) {
		return ``, fmt.Errorf(`构建器名称不合法：需以字母或数字开头，仅支持字母、数字、下划线、点和短横线，最长 64 个字符`)
	}
	return name, nil
}

func validateBuilderArg(label, value string, maxLen int) error {
	if len(value) > maxLen {
		return fmt.Errorf(`%s过长（最多 %d 个字符）`, label, maxLen)
	}
	if strings.ContainsAny(value, "\r\n\x00") {
		return fmt.Errorf(`%s不能包含换行或空字符`, label)
	}
	return nil
}

func normalizeBuilderPlatforms(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		platform := strings.TrimSpace(item)
		if platform == `` {
			continue
		}
		if !builderPlatformPattern.MatchString(platform) {
			return nil, fmt.Errorf(`构建平台格式不合法：%s（示例：linux/amd64）`, platform)
		}
		if !seen[platform] {
			seen[platform] = true
			out = append(out, platform)
		}
	}
	return out, nil
}

func normalizeBuilderDriverOpts(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		opt := strings.TrimSpace(item)
		if opt == `` {
			continue
		}
		if len(opt) > 1024 || strings.ContainsAny(opt, "\r\n\x00") {
			return nil, fmt.Errorf(`驱动选项不合法：%s`, opt)
		}
		key, value, ok := strings.Cut(opt, `=`)
		if !ok || strings.TrimSpace(key) == `` || !builderNamePattern.MatchString(strings.TrimSpace(key)) {
			return nil, fmt.Errorf(`驱动选项格式应为 KEY=VALUE：%s`, opt)
		}
		if strings.ContainsAny(value, "\r\n\x00") {
			return nil, fmt.Errorf(`驱动选项不合法：%s`, opt)
		}
		out = append(out, key+`=`+value)
	}
	return out, nil
}
