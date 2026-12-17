// bind_mount_parse.go 绑定挂载行解析、源目录校验与面板磁盘归属判断。
package lxcapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// parseMountEntryMode 解析挂载行，并识别只读标志。
func parseMountEntryMode(entry string) (string, string, bool, bool) {
	fields := strings.Fields(entry)
	if len(fields) < 2 {
		return ``, ``, false, false
	}
	source := filepath.Clean(strings.TrimSpace(fields[0]))
	target := strings.TrimSpace(fields[1])
	if !strings.HasPrefix(target, `/`) {
		target = `/` + target
	}
	target = filepath.Clean(target)
	if source == `` || target == `/` {
		return ``, ``, false, false
	}
	readonly := false
	if len(fields) >= 4 {
		for _, opt := range strings.Split(fields[3], `,`) {
			if strings.Compare(strings.TrimSpace(opt), `ro`) == 0 {
				readonly = true
			}
		}
	}
	return source, target, readonly, true
}

// mountEntryReadOnly 判断指定源目录的挂载是否带只读标志。
func mountEntryReadOnly(cfg containerConfig, source string) bool {
	for _, entry := range cfg.mounts {
		src, _, readonly, ok := parseMountEntryMode(entry)
		if ok && src == filepath.Clean(source) {
			return readonly
		}
	}
	return false
}

// normalizeBindSource 校验宿主机源路径。
// existing=true 时要求目录真实存在（新增挂载）；移除时允许源目录已被删除。
func normalizeBindSource(source string, existing bool) (string, error) {
	source = strings.TrimSpace(source)
	if source == `` {
		return ``, errors.New(`宿主机目录不能为空`)
	}
	if !filepath.IsAbs(source) {
		return ``, fmt.Errorf(`宿主机目录必须是绝对路径: %s`, source)
	}
	if strings.ContainsAny(source, " \t\n") {
		return ``, errors.New(`宿主机目录暂不支持包含空格或换行`)
	}
	clean := filepath.Clean(source)
	if clean == `/` {
		return ``, errors.New(`不能直接绑定宿主机根目录 /`)
	}
	for _, segment := range strings.Split(source, `/`) {
		if strings.Compare(segment, `..`) == 0 {
			return ``, errors.New(`宿主机目录不能包含 ..`)
		}
	}
	if !existing {
		return clean, nil
	}
	info, err := os.Stat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return ``, fmt.Errorf(`宿主机目录不存在: %s`, clean)
		}
		return ``, fmt.Errorf(`读取宿主机目录失败: %w`, err)
	}
	if !info.IsDir() {
		return ``, fmt.Errorf(`宿主机路径不是目录: %s`, clean)
	}
	return clean, nil
}

// bindSourceManaged 判断源目录是否落在面板管理的容器磁盘根下。
func bindSourceManaged(id int64, source string) bool {
	return pathWithinRoot(containerDiskRoot(id), source)
}

// bindSourceManagedForContainer 同时检查容器当前实际磁盘目录与默认磁盘目录，
// 兼容创建时自定义存储目录以及更换过默认存储根目录的容器。
func bindSourceManagedForContainer(name string, id int64, source string) bool {
	if bindSourceManaged(id, source) {
		return true
	}
	if root := containerDiskRootByName(name); strings.Compare(root, ``) != 0 {
		return pathWithinRoot(root, source)
	}
	return false
}

func pathWithinRoot(root, source string) bool {
	if strings.Compare(root, ``) == 0 {
		return false
	}
	clean := filepath.Clean(source)
	root = filepath.Clean(root)
	return clean == root || strings.HasPrefix(clean, root+string(filepath.Separator))
}
