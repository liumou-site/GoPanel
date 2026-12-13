package lxcapi

// images_create_rootfs.go 创建阶段的 rootfs 准备：远程缓存镜像用 download
// 模板创建，本地镜像用 none 模板建目录后解包归档。

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// createRemoteParams 远程镜像创建 rootfs 的参数，避免函数参数过多。
type createRemoteParams struct {
	Name   string
	Image  ImageEntry
	Mirror string
	Rootfs string
}

func createFromRemote(ctx context.Context, p createRemoteParams) error {
	if err := os.MkdirAll(filepath.Dir(p.Rootfs), 0o750); err != nil {
		return fmt.Errorf(`创建容器目录失败: %w`, err)
	}
	if err := os.MkdirAll(p.Rootfs, 0o750); err != nil {
		return fmt.Errorf(`创建容器 rootfs 目录失败: %w`, err)
	}
	server := strings.TrimSpace(p.Image.Server)
	if strings.Compare(p.Mirror, ``) != 0 {
		_, normalizedServer, err := normalizePullMirror(p.Mirror)
		if err != nil {
			return err
		}
		server = normalizedServer
	}
	if strings.Compare(server, ``) == 0 {
		server = `mirrors.sdu.edu.cn/lxc-images`
	}
	args := []string{
		`-n`, p.Name, `-t`, `download`, `--dir`, p.Rootfs, `--`,
		`-d`, p.Image.Dist, `-r`, p.Image.Release, `-a`, p.Image.Arch,
		`--variant`, p.Image.Variant, `--server`, server,
	}
	// 缓存完整时强制使用缓存，避免创建阶段再次请求镜像索引；缓存不完整时
	// 让 download 模板正常下载。
	if rootfsExists(p.Image.Dist, p.Image.Release, p.Image.Arch, p.Image.Variant) {
		args = append(args, `--force-cache`)
	}
	if _, err := runLXC(ctx, `create`, args...); err != nil {
		return fmt.Errorf(`创建 LXC 容器失败: %w`, err)
	}
	return nil
}

func createFromLocal(ctx context.Context, name string, image ImageEntry, rootfs string) error {
	if err := os.MkdirAll(filepath.Dir(rootfs), 0o750); err != nil {
		return fmt.Errorf(`创建容器目录失败: %w`, err)
	}
	if _, err := runLXC(ctx, `create`, `-n`, name, `-t`, `none`, `--dir`, rootfs); err != nil {
		return fmt.Errorf(`初始化 LXC 容器失败: %w`, err)
	}
	root := filepath.Join(lxcPath(), name)
	if err := os.MkdirAll(rootfs, 0o750); err != nil {
		return fmt.Errorf(`创建容器 rootfs 失败: %w`, err)
	}
	if err := ensureLocalConfig(filepath.Join(root, `config`), rootfs, name); err != nil {
		return err
	}
	if err := extractRootfs(ctx, image.archive, rootfs); err != nil {
		return err
	}
	return nil
}

func ensureLocalConfig(path, rootfs, name string) error {
	// #nosec G304 G703 -- path 由固定镜像目录与已校验镜像名生成。
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`读取 LXC 配置失败: %w`, err)
	}
	text := string(data)
	add := []string{}
	if !strings.Contains(text, `lxc.include = /usr/share/lxc/config/common.conf`) {
		add = append(add, `lxc.include = /usr/share/lxc/config/common.conf`)
	}
	if !strings.Contains(text, `lxc.rootfs.path`) {
		add = append(add, `lxc.rootfs.path = dir:`+rootfs)
	}
	if !strings.Contains(text, `lxc.uts.name`) {
		add = append(add, `lxc.uts.name = `+name)
	}
	if len(add) == 0 {
		return nil
	}
	// #nosec G304 G302 -- 固定镜像目录内的配置文件；0640 供 LXC 同组读取。
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return fmt.Errorf(`写入 LXC 配置失败: %w`, err)
	}
	defer func() { _ = f.Close() }()
	_, err = f.WriteString("\n" + strings.Join(add, "\n") + "\n")
	return err
}

func extractRootfs(ctx context.Context, archive, rootfs string) error {
	tarArgs := []string{`-xf`, archive, `-C`, rootfs, `--numeric-owner`, `-p`}
	lower := strings.ToLower(archive)
	switch {
	case strings.HasSuffix(lower, `.tar.zst`):
		tarArgs = []string{`--zstd`, `-xf`, archive, `-C`, rootfs, `--numeric-owner`, `-p`}
	case strings.HasSuffix(lower, `.tar.xz`):
		tarArgs = []string{`-J`, `-xf`, archive, `-C`, rootfs, `--numeric-owner`, `-p`}
	case strings.HasSuffix(lower, `.tar.gz`), strings.HasSuffix(lower, `.tgz`):
		tarArgs = []string{`-z`, `-xf`, archive, `-C`, rootfs, `--numeric-owner`, `-p`}
	}
	// #nosec G204 G702 -- 固定 tar 二进制，参数来自本地镜像缓存，不经过 shell。
	cmd := exec.CommandContext(ctx, `tar`, tarArgs...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf(`解包本地 rootfs 失败: %w: %s`, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func rootfsExists(dist, release, arch, variant string) bool {
	_, err := os.Stat(filepath.Join(remoteImageDir(dist, release, arch, variant), `rootfs.tar.xz`))
	return err == nil
}

func containerExists(name string) (bool, error) {
	names, err := listNames(true)
	if err != nil {
		return false, fmt.Errorf(`读取 LXC 容器列表失败: %w`, err)
	}
	for _, item := range names {
		if strings.Compare(item, name) == 0 {
			return true, nil
		}
	}
	return false, nil
}
