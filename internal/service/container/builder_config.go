// builder_config.go 构建器 BuildKit 配置生成：将镜像加速地址写入 buildkitd 配置。
package container

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	builderMaxRegistryMirrors = 8
	builderMirrorMaxLen       = 512
)

// normalizeBuilderRegistryMirrors 校验并归一化构建器镜像加速地址。
func normalizeBuilderRegistryMirrors(raw []string) ([]string, error) {
	items := make([]string, 0, len(raw))
	for _, item := range raw {
		text := strings.TrimSpace(item)
		if text == `` {
			continue
		}
		if err := validateBuilderArg(`镜像加速地址`, text, builderMirrorMaxLen); err != nil {
			return nil, err
		}
		items = append(items, text)
	}
	mirrors := make([]string, 0, len(items))
	seen := make(map[string]string, len(items))
	for _, raw := range items {
		item := normalizeMirrorURL(raw)
		if err := validateMirrorURL(item); err != nil {
			return nil, err
		}
		if prev, ok := seen[item]; ok {
			return nil, fmt.Errorf(`镜像加速地址重复: %s 与 %s 指向同一个源`, prev, raw)
		}
		seen[item] = raw
		mirrors = append(mirrors, item)
	}
	if len(mirrors) > builderMaxRegistryMirrors {
		return nil, fmt.Errorf(`镜像加速地址最多支持 %d 个`, builderMaxRegistryMirrors)
	}
	return mirrors, nil
}

// renderBuilderBuildkitConfig 生成 BuildKit daemon 配置，为 Docker Hub 配置镜像加速。
func renderBuilderBuildkitConfig(mirrors []string) string {
	var b strings.Builder
	b.WriteString("[registry.\"docker.io\"]\n  mirrors = [")
	for i, mirror := range mirrors {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(mirror))
	}
	b.WriteString("]\n")
	return b.String()
}

// writeBuilderBuildkitConfig 写入临时构建器配置，返回路径与清理函数。
func writeBuilderBuildkitConfig(content string) (string, func(), error) {
	f, err := os.CreateTemp(``, `gopanel-buildkitd-*.toml`)
	if err != nil {
		return ``, nil, fmt.Errorf(`创建构建器配置临时文件失败：%w`, err)
	}
	path := f.Name()
	cleanup := func() { _ = os.Remove(path) }
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		cleanup()
		return ``, nil, fmt.Errorf(`写入构建器配置临时文件失败：%w`, err)
	}
	if err := f.Close(); err != nil {
		cleanup()
		return ``, nil, fmt.Errorf(`关闭构建器配置临时文件失败：%w`, err)
	}
	return path, cleanup, nil
}
