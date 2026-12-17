// disk_paths.go LXC 磁盘存储根目录解析与容器磁盘路径推导。
package lxcapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// defaultLXCDiskRoot 默认磁盘目录：安装目录下的 data/lxc/disk。
func defaultLXCDiskRoot() string {
	return filepath.Join(util.PanelWorkDir(), `data`, `lxc`, `disk`)
}

const (
	diskNameMaxLen = 64
	rootfsDiskName = `rootfs`
)

var diskNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// lxcDiskRoot 返回磁盘根目录。
func lxcDiskRoot() string {
	if v := strings.TrimSpace(os.Getenv(`GOPANEL_LXC_DISK_DIR`)); strings.Compare(v, ``) != 0 && filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return defaultLXCDiskRoot()
}

// LXCStorageSettings 当前 LXC 容器默认磁盘存储配置。
type LXCStorageSettings struct {
	Dir string `json:"dir"`
}

// LXCStorageConfig 返回当前默认容器磁盘保存路径（供 LXC 配置界面展示）。
func LXCStorageConfig() LXCStorageSettings {
	return LXCStorageSettings{Dir: lxcDiskRoot()}
}

// normalizeDiskStoreDir 校验并归一化创建时指定的宿主机存储根目录；空值回退默认目录。
func normalizeDiskStoreDir(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if strings.Compare(text, ``) == 0 {
		return lxcDiskRoot(), nil
	}
	if strings.ContainsAny(text, "\n\r\x00") {
		return ``, errors.New(`宿主机存储目录不能包含换行或空字符`)
	}
	if !filepath.IsAbs(text) {
		return ``, fmt.Errorf(`宿主机存储目录必须是绝对路径: %s`, text)
	}
	clean := filepath.Clean(text)
	if strings.Compare(clean, `/`) == 0 {
		return ``, errors.New(`宿主机存储目录不能是根目录 /`)
	}
	for _, reserved := range []string{`/proc`, `/sys`, `/dev`, `/etc`, `/boot`, `/usr`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/run`} {
		if strings.Compare(clean, reserved) == 0 || strings.HasPrefix(clean, reserved+`/`) {
			return ``, fmt.Errorf(`宿主机存储目录不能使用系统保留路径 %s`, clean)
		}
	}
	if info, err := os.Stat(clean); err == nil {
		if !info.IsDir() {
			return ``, fmt.Errorf(`宿主机存储路径不是目录: %s`, clean)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return ``, fmt.Errorf(`读取宿主机存储目录失败: %w`, err)
	}
	return clean, nil
}

// containerDiskRootAt 返回指定存储根目录下某容器 ID 的磁盘目录。
func containerDiskRootAt(base string, id int64) string {
	if strings.Compare(base, ``) == 0 {
		base = lxcDiskRoot()
	}
	return filepath.Join(base, strconv.FormatInt(id, 10))
}

// containerDiskRoot 返回某个容器 ID 的默认磁盘目录。
func containerDiskRoot(id int64) string {
	return containerDiskRootAt(lxcDiskRoot(), id)
}

// containerRootfsPathAt 返回指定存储根目录下新建容器的 rootfs 目录。
func containerRootfsPathAt(base string, id int64) string {
	return filepath.Join(containerDiskRootAt(base, id), rootfsDiskName)
}

// containerDataDiskPathAt 返回指定存储根目录下某个数据磁盘目录。
func containerDataDiskPathAt(base string, id int64, diskName string) string {
	return filepath.Join(containerDiskRootAt(base, id), diskName)
}

// containerDiskRootByName 从容器配置的 rootfs 路径反推实际磁盘目录；
// 兼容历史上落在 /var/lib/lxc 或更换过默认存储根目录的容器。
func containerDiskRootByName(name string) string {
	id, err := containerID(name)
	if err != nil || id <= 0 {
		return ``
	}
	kind, path := rootfsSpec(readContainerConfig(name))
	if (strings.Compare(kind, `loop`) == 0 || strings.Compare(kind, `dir`) == 0) && strings.Compare(path, ``) != 0 {
		root := filepath.Dir(filepath.Clean(path))
		if strings.Compare(filepath.Base(root), strconv.FormatInt(id, 10)) == 0 {
			return root
		}
	}
	return containerDiskRoot(id)
}

// containerDiskDir 返回容器磁盘所在目录（优先取 rootfs 实际路径的上级目录）。
func containerDiskDir(name string) string {
	kind, path := rootfsSpec(readContainerConfig(name))
	if (strings.Compare(kind, `loop`) == 0 || strings.Compare(kind, `dir`) == 0) && strings.Compare(path, ``) != 0 {
		return filepath.Dir(filepath.Clean(path))
	}
	return containerDiskRootByName(name)
}

// containerDataDiskPathFor 返回已有容器数据磁盘的实际目录。
func containerDataDiskPathFor(name, diskName string) string {
	return filepath.Join(containerDiskRootByName(name), diskName)
}
