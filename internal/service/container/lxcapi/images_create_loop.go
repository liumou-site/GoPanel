package lxcapi

// images_create_loop.go 系统磁盘（rootfs）的 loop 镜像支持。
//
// LXC 目录后端的 rootfs 是普通目录，写入没有容量上限；这里在创建阶段
// 改用「稀疏镜像文件 + ext4 + loop 挂载」承载 rootfs，为系统磁盘提供
// 硬性容量限制：容器写满后会收到 ENOSPC，而不是无限侵占宿主机磁盘。
//
// 流程：truncate 生成稀疏镜像（初始不占实际空间）→ mkfs.ext4 格式化 →
// mount 到同目录挂载点 → 镜像解包 / DNS 写入在挂载点完成 → umount 后
// 把 lxc.rootfs.path 指向镜像文件（LXC 对文件型 rootfs 自动 loop 挂载）。
//
// 宿主机需要 mkfs.ext4（e2fsprogs）；面板进程需 root 权限执行 mount。

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// rootfsImageFile 返回某容器 ID 的系统磁盘镜像文件路径。
func rootfsImageFile(id int64) string {
	return filepath.Join(containerDiskRoot(id), `rootfs.img`)
}

// rootfsMountPoint 返回创建期间镜像的临时挂载点。
func rootfsMountPoint(id int64) string {
	return filepath.Join(containerDiskRoot(id), `rootfs.mnt`)
}

// makeLoopRootfs 创建容量为 sizeGB 的 ext4 稀疏镜像并挂载到挂载点，
// 返回挂载点路径。失败时清理已生成的镜像与挂载。
func makeLoopRootfs(ctx context.Context, img string, sizeGB int) (string, error) {
	mnt := strings.TrimSuffix(img, filepath.Ext(img)) + `.mnt`
	if err := os.MkdirAll(filepath.Dir(img), 0o750); err != nil {
		return ``, fmt.Errorf(`创建磁盘目录失败: %w`, err)
	}
	// 稀疏文件：Truncate 只声明容量，实际占用随写入增长。
	f, err := os.OpenFile(img, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304 -- 路径由固定磁盘根目录与数字 ID 拼接。
	if err != nil {
		return ``, fmt.Errorf(`创建系统磁盘镜像失败: %w`, err)
	}
	size := int64(sizeGB) * 1024 * 1024 * 1024
	if err := f.Truncate(size); err != nil {
		_ = f.Close()
		_ = os.Remove(img)
		return ``, fmt.Errorf(`设置系统磁盘容量 %d GiB 失败: %w`, sizeGB, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(img)
		return ``, fmt.Errorf(`写入系统磁盘镜像失败: %w`, err)
	}
	// mkfs.ext4：-F 强制对非块设备文件格式化，-q 精简输出；-m 0 保留全部
	// 容量给容器（默认 5% 保留块对容器场景无意义）。
	mkfs := exec.CommandContext(ctx, `mkfs.ext4`, `-q`, `-F`, `-m`, `0`, `-E`, `lazy_itable_init=1`, img)
	if out, err := mkfs.CombinedOutput(); err != nil {
		_ = os.Remove(img)
		return ``, fmt.Errorf(`格式化系统磁盘失败（请确认已安装 e2fsprogs）: %w: %s`, err, strings.TrimSpace(string(out)))
	}
	if err := os.MkdirAll(mnt, 0o750); err != nil {
		_ = os.Remove(img)
		return ``, fmt.Errorf(`创建挂载点失败: %w`, err)
	}
	// #nosec G204 -- 固定 mount 二进制，参数为本地固定目录内的镜像与挂载点。
	if out, err := exec.CommandContext(ctx, `mount`, `-o`, `loop`, img, mnt).CombinedOutput(); err != nil {
		_ = os.Remove(mnt)
		_ = os.Remove(img)
		return ``, fmt.Errorf(`挂载系统磁盘失败: %w: %s`, err, strings.TrimSpace(string(out)))
	}
	return mnt, nil
}

// umountRootfs 卸载创建期间的挂载点并删除挂载目录；失败只返回错误不重试
// （镜像已完整，残留挂载不影响 LXC 自行挂载，由下次创建 / 销毁兜底清理）。
func umountRootfs(ctx context.Context, mnt string) error {
	if _, err := os.Stat(mnt); err != nil {
		return nil // 未挂载过，视为成功
	}
	// #nosec G204 -- 固定 umount 二进制，参数为本地固定挂载点。
	if out, err := exec.CommandContext(ctx, `umount`, mnt).CombinedOutput(); err != nil {
		return fmt.Errorf(`卸载系统磁盘挂载点失败: %w: %s`, err, strings.TrimSpace(string(out)))
	}
	_ = os.Remove(mnt)
	return nil
}

// rootfsTargetForCreate 返回 rootfs 准备阶段的目标路径：loop 模式为挂载点
// （镜像内容直接解包进 ext4），目录模式为原 rootfs 目录。
func rootfsTargetForCreate(o CreateContainerOptions, id int64) (target, imgPath string, loop bool) {
	if o.RootfsSizeGB > 0 {
		return rootfsMountPoint(id), rootfsImageFile(id), true
	}
	return containerRootfsPath(id), ``, false
}
