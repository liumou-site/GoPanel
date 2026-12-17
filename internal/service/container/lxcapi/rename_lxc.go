// rename_lxc.go 通过原地重命名宿主机目录完成 LXC 容器改名。
//
// 旧实现使用 lxc-copy -n old -N new -R：该命令名为 rename，实际行为是复制
// rootfs 镜像到新目录，几十 GB 的 loop 磁盘耗时很长，且失败时 stderr 常常
// 为空，排查困难。这里改为停容器 → 重命名 /var/lib/lxc/<name> → 重写配置中
// 的旧目录引用 → 迁移面板数字 ID → 按原运行态恢复启动。
package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// renameLXCContainer 原地重命名 LXC 容器，保持容器数字 ID 与磁盘数据不变。
func renameLXCContainer(oldName, newName string) error {
	_, running, paused, _ := containerState(oldName)
	wasActive := running || paused
	if wasActive {
		if _, err := runLXCTimeout(`stop`, 45*time.Second, `-n`, oldName, `-t`, `30`); err != nil {
			return fmt.Errorf(`停止容器失败: %w`, err)
		}
	}

	oldDir := filepath.Join(lxcPath(), oldName)
	newDir := filepath.Join(lxcPath(), newName)
	// #nosec G304 G703 -- 路径由固定 LXC 目录与已校验容器名拼接。
	cfgData, err := os.ReadFile(filepath.Join(oldDir, `config`))
	if err != nil {
		restartContainerIfActive(wasActive, oldName)
		return fmt.Errorf(`读取容器配置失败: %w`, err)
	}
	updated := rewriteRenameConfig(cfgData, oldDir, newDir, newName)

	// #nosec G703 -- 路径由固定 LXC 目录与已校验容器名拼接。
	if err := os.Rename(oldDir, newDir); err != nil {
		restartContainerIfActive(wasActive, oldName)
		return fmt.Errorf(`重命名容器目录失败: %w`, err)
	}
	// 旧容器遗留的 AppArmor profile 文件名内嵌了容器路径，删除后启动时
	// lxc 会按新名称重新生成，避免加载到旧容器的 profile。
	// #nosec G703 -- 路径由固定 LXC 目录与已校验容器名拼接。
	_ = os.RemoveAll(filepath.Join(newDir, `apparmor`))
	if err := writeRenameConfig(filepath.Join(newDir, `config`), updated); err != nil {
		// #nosec G703 -- 路径由固定 LXC 目录与已校验容器名拼接。
		_ = os.Rename(newDir, oldDir)
		restartContainerIfActive(wasActive, oldName)
		return fmt.Errorf(`更新容器配置失败: %w`, err)
	}

	// 名称可变、面板数字 ID 不变；映射迁移失败不回滚重命名，下次列表会重新补齐。
	_ = renameContainerID(oldName, newName)

	if wasActive {
		if _, err := runLXCTimeout(`start`, 60*time.Second, `-n`, newName, `-d`); err != nil {
			return fmt.Errorf(`容器已重命名为 %s，但重新启动失败: %w`, newName, err)
		}
	}
	return nil
}

func restartContainerIfActive(active bool, name string) {
	if !active {
		return
	}
	_, _ = runLXCTimeout(`start`, 60*time.Second, `-n`, name, `-d`)
}

// rewriteRenameConfig 改写配置中的容器自引用：
//   - lxc.uts.name 改为新名称；
//   - 非注释行的值里以旧容器目录开头的路径（lxc.rootfs.path、lxc.mount.entry、
//     lxc.hook.* 等）迁移到新目录，其余配置原样保留。
func rewriteRenameConfig(data []byte, oldDir, newDir, newName string) []byte {
	lines := strings.Split(string(data), "\n")
	seenName := false
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == `` || strings.HasPrefix(trim, `#`) {
			continue
		}
		key, value, ok := strings.Cut(trim, `=`)
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == `lxc.uts.name` {
			lines[i] = `lxc.uts.name = ` + newName
			seenName = true
			continue
		}
		if next := replaceContainerDir(value, oldDir, newDir); next != value {
			lines[i] = key + ` = ` + next
		}
	}
	if !seenName {
		lines = append(lines, `lxc.uts.name = `+newName)
	}
	return []byte(strings.Join(lines, "\n"))
}

// replaceContainerDir 把值中出现的旧容器目录前缀替换为新目录。
// 仅匹配完整路径段（前为起始/分隔符，后为路径分隔符/空白/逗号/结尾），
// 避免误改名称相近的其他路径。
func replaceContainerDir(value, oldDir, newDir string) string {
	if oldDir == `` || value == `` {
		return value
	}
	var b strings.Builder
	changed := false
	for rest := value; ; {
		idx := strings.Index(rest, oldDir)
		if idx < 0 {
			b.WriteString(rest)
			break
		}
		beforeOK := idx == 0 || isContainerPathBoundary(rest[idx-1], true)
		end := idx + len(oldDir)
		afterOK := end == len(rest) || isContainerPathBoundary(rest[end], false)
		if !beforeOK || !afterOK {
			b.WriteString(rest[:end])
			rest = rest[end:]
			continue
		}
		b.WriteString(rest[:idx])
		b.WriteString(newDir)
		rest = rest[end:]
		changed = true
	}
	if !changed {
		return value
	}
	return b.String()
}

func isContainerPathBoundary(c byte, before bool) bool {
	if before {
		switch c {
		case '=', ' ', '\t', ':', ',':
			return true
		}
		return false
	}
	switch c {
	case '/', ' ', '\t', ',', ':', ';':
		return true
	}
	return false
}

func writeRenameConfig(path string, data []byte) error {
	mode := os.FileMode(0o640)
	// #nosec G703 -- 路径由固定 LXC 目录与已校验容器名拼接。
	if info, err := os.Stat(path); err == nil && info.Mode().Perm() != 0 {
		mode = info.Mode().Perm()
	}
	// #nosec G703 -- 路径由固定 LXC 目录与已校验容器名拼接。
	return os.WriteFile(path, data, mode)
}
