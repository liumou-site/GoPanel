// clone_container.go LXC 容器克隆：复制 rootfs 与面板附加磁盘，生成独立配置。
//
// 不直接使用 lxc-copy -s：面板的 rootfs 可能是 dir 或 loop，且附加磁盘与
// 数字 ID 目录强绑定。手工复制并改写配置可以保证克隆容器的磁盘布局仍落在
// /opt/gopanel/data/lxc/disk/<新 ID>/，避免 lxc-copy 把 rootfs 放回默认路径。
package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CloneContainer 克隆一个 LXC 容器。
func CloneContainer(opt CloneContainerOptions) (CloneContainerResult, error) {
	name := strings.TrimSpace(opt.Name)
	newName := strings.TrimSpace(opt.NewName)
	if !validContainerName(name) || !validContainerName(newName) {
		return CloneContainerResult{}, fmt.Errorf(`容器名不合法`)
	}
	if name == newName {
		return CloneContainerResult{}, fmt.Errorf(`新容器名不能与源容器相同`)
	}
	exists, err := containerExists(name)
	if err != nil {
		return CloneContainerResult{}, err
	}
	if !exists {
		return CloneContainerResult{}, fmt.Errorf(`容器 %s 不存在`, name)
	}
	if exists, err = containerExists(newName); err != nil {
		return CloneContainerResult{}, err
	}
	if exists {
		return CloneContainerResult{}, fmt.Errorf(`容器名 %s 已被占用`, newName)
	}

	sourceID, err := containerID(name)
	if err != nil {
		return CloneContainerResult{}, err
	}
	newID, err := containerID(newName)
	if err != nil {
		return CloneContainerResult{}, err
	}
	kind, sourceRoot := rootfsSpec(readContainerConfig(name))
	if kind != `dir` && kind != `loop` {
		_ = releaseContainerID(newName)
		return CloneContainerResult{}, fmt.Errorf(`rootfs 后端 %s 暂不支持克隆`, kind)
	}

	wasRunning := wasRunningState(name)
	if wasRunning {
		if _, err = runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			_ = releaseContainerID(newName)
			return CloneContainerResult{}, fmt.Errorf(`停止源容器失败: %w`, err)
		}
	}
	fail := func(step string, cause error) (CloneContainerResult, error) {
		_ = os.RemoveAll(filepath.Join(lxcPath(), newName))
		_ = removeContainerDiskRoot(newID)
		_ = releaseContainerID(newName)
		restartContainerIf(name, wasRunning)
		return CloneContainerResult{}, fmt.Errorf(`%s: %w`, step, cause)
	}

	targetDir := filepath.Join(lxcPath(), newName)
	if err := os.MkdirAll(targetDir, 0o700); err != nil { // #nosec G301 -- LXC 容器目录。
		return fail(`创建目标容器目录失败`, err)
	}
	rootfsLine, err := cloneContainerRootfs(newName, newID, kind, sourceRoot)
	if err != nil {
		return fail(`复制 rootfs 失败`, err)
	}
	if err := cloneDataDisks(sourceID, newID); err != nil {
		return fail(`复制附加磁盘失败`, err)
	}
	cfgData, warnings, err := rewriteCloneConfig(name, newName, newID, rootfsLine)
	if err != nil {
		return fail(`生成克隆配置失败`, err)
	}
	cfgPath := filepath.Join(targetDir, `config`)
	if err := os.WriteFile(cfgPath, cfgData, 0o640); err != nil { // #nosec G306 -- LXC 配置权限。
		return fail(`写入克隆配置失败`, err)
	}
	// 复制面板镜像元数据，让克隆容器的详情仍显示来源镜像。
	if data, err := os.ReadFile(imageMetaPath(name)); err == nil {
		_ = os.WriteFile(imageMetaPath(newName), data, 0o640) // #nosec G306 G703 -- 元数据权限与 config 一致，newName 已校验。
	}
	if wasRunning {
		if _, err := runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); err != nil {
			warnings = append(warnings, `源容器克隆后重新启动失败: `+err.Error())
		}
	}

	result := CloneContainerResult{
		Name: name, NewName: newName, ContainerID: newID,
		RootfsType: kind, Warnings: warnings,
	}
	if opt.Start {
		if _, err := runLXCTimeout(`start`, 90*time.Second, `-n`, newName, `-d`); err != nil {
			result.StartError = err.Error()
		} else {
			result.Started = true
		}
	}
	return result, nil
}
