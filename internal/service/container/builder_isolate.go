// builder_isolate.go 为 docker context 定向构建器命令提供隔离的 Docker 配置目录。
package container

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// runContextIsolated 在独立的 DOCKER_CONFIG 下执行带 --context 的 docker 命令，
// 防止 docker CLI 把 buildx 当前构建器改写到面板真实配置。
func (r *builderRunner) runContextIsolated(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	dir, err := isolatedDockerConfigDir()
	if err != nil {
		return ``, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return r.runWithEnv(ctx, timeout, []string{`DOCKER_CONFIG=` + dir}, args...)
}

// isolatedDockerConfigDir 创建仅共享 contexts/config.json 的临时 Docker 配置目录。
func isolatedDockerConfigDir() (string, error) {
	base := os.Getenv(`DOCKER_CONFIG`)
	if base == `` {
		home, err := os.UserHomeDir()
		if err != nil {
			return ``, err
		}
		base = filepath.Join(home, `.docker`)
	}
	tmp, err := os.MkdirTemp(``, `gopanel-docker-config-*`)
	if err != nil {
		return ``, err
	}
	cleanup := func(err error) (string, error) {
		_ = os.RemoveAll(tmp)
		return ``, err
	}
	if err := os.MkdirAll(filepath.Join(tmp, `buildx`), 0o700); err != nil {
		return cleanup(err)
	}
	for _, name := range []string{`config.json`, `contexts`, `cli-plugins`} {
		src := filepath.Join(base, name)
		if _, err := os.Stat(src); err != nil { // #nosec G703 -- 仅检查本机 Docker 配置目录中的固定文件名
			continue
		}
		if err := os.Symlink(src, filepath.Join(tmp, name)); err != nil {
			return cleanup(err)
		}
	}
	return tmp, nil
}
