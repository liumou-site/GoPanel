package lxcapi

// images_create.go 从远程缓存镜像或本地镜像（上传目录 / 宿主机模板文件）创建 LXC 容器。
//
// 远程镜像：lxc-create -t download 直接命中已填充的缓存（带 --force-cache），
// 不再重复下载；本地镜像：lxc-create -t none 生成基础配置后，把本地
// rootfs 归档解包到容器 rootfs。

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// CreateContainerOptions 创建 LXC 容器参数。
type CreateContainerOptions struct {
	Name string `json:"name"`
	// ImageID 远程缓存镜像（dist/release/arch/variant）或本地镜像（local/name）。
	ImageID string `json:"image_id"`
	// Start 创建完成后立即启动。
	Start bool `json:"start"`
	// Mirror 远程镜像创建时使用的镜像站；空则使用镜像缓存记录的镜像站。
	Mirror string `json:"mirror,omitempty"`
}

// CreateContainerResult 创建结果；启动失败时容器仍保留，便于用户排查。
type CreateContainerResult struct {
	Name       string `json:"name"`
	ImageID    string `json:"image_id"`
	Started    bool   `json:"started"`
	StartError string `json:"start_error,omitempty"`
}

// CreateContainer 从指定镜像创建 LXC 容器。
func CreateContainer(ctx context.Context, opt CreateContainerOptions) (CreateContainerResult, error) {
	if !validImagePart(opt.Name) {
		return CreateContainerResult{}, fmt.Errorf(`容器名非法（仅字母数字 . _ -，且不能为 . / ..）`)
	}
	if strings.Contains(opt.Name, `..`) {
		return CreateContainerResult{}, fmt.Errorf(`容器名不能包含连续的点`)
	}
	if exists, err := containerExists(opt.Name); err != nil {
		return CreateContainerResult{}, err
	} else if exists {
		return CreateContainerResult{}, fmt.Errorf(`LXC 容器 %s 已存在`, opt.Name)
	}
	image, err := FindImage(opt.ImageID)
	if err != nil {
		return CreateContainerResult{}, fmt.Errorf(`找不到镜像 %s: %w`, opt.ImageID, err)
	}

	createCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	if image.Source == `local` {
		err = createFromLocal(createCtx, opt.Name, image)
	} else {
		err = createFromRemote(createCtx, opt.Name, image, opt.Mirror)
	}
	if err != nil {
		_, _ = runLXCTimeout(`destroy`, 60*time.Second, `-n`, opt.Name, `-f`)
		return CreateContainerResult{}, err
	}

	result := CreateContainerResult{Name: opt.Name, ImageID: opt.ImageID}
	if opt.Start {
		startCtx, startCancel := context.WithTimeout(ctx, 2*time.Minute)
		defer startCancel()
		if _, err := runLXC(startCtx, `start`, `-n`, opt.Name, `-d`); err != nil {
			result.StartError = err.Error()
			return result, nil
		}
		result.Started = true
	}
	return result, nil
}

func createFromRemote(ctx context.Context, name string, image ImageEntry, mirror string) error {
	server := strings.TrimSpace(image.Server)
	if mirror != `` {
		_, normalizedServer, err := normalizePullMirror(mirror)
		if err != nil {
			return err
		}
		server = normalizedServer
	}
	if server == `` {
		server = `mirrors.sdu.edu.cn/lxc-images`
	}
	args := []string{
		`-n`, name, `-t`, `download`, `--`,
		`-d`, image.Dist, `-r`, image.Release, `-a`, image.Arch,
		`--variant`, image.Variant, `--server`, server,
	}
	// 缓存完整时强制使用缓存，避免创建阶段再次请求镜像索引；缓存不完整时
	// 让 download 模板正常下载。
	if rootfsExists(image.Dist, image.Release, image.Arch, image.Variant) {
		args = append(args, `--force-cache`)
	}
	if _, err := runLXC(ctx, `create`, args...); err != nil {
		return fmt.Errorf(`创建 LXC 容器失败: %w`, err)
	}
	return nil
}

func createFromLocal(ctx context.Context, name string, image ImageEntry) error {
	if _, err := runLXC(ctx, `create`, `-n`, name, `-t`, `none`); err != nil {
		return fmt.Errorf(`初始化 LXC 容器失败: %w`, err)
	}
	root := filepath.Join(lxcPath(), name)
	rootfs := filepath.Join(root, `rootfs`)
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
	args := []string{`-xf`, archive, `-C`, rootfs, `--numeric-owner`, `-p`}
	if strings.HasSuffix(strings.ToLower(archive), `.tar.zst`) {
		args = []string{`--zstd`, `-xf`, archive, `-C`, rootfs, `--numeric-owner`, `-p`}
	}
	// #nosec G204 G702 -- 固定 tar 二进制，参数来自本地镜像缓存，不经过 shell。
	cmd := exec.CommandContext(ctx, `tar`, args...)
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
		if item == name {
			return true, nil
		}
	}
	return false, nil
}
