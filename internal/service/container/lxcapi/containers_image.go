package lxcapi

// containers_image.go 容器镜像信息的记录与展示。
//
// LXC 容器没有 Docker 那样的镜像 ID（config 里只有 lxc.template 之类的
// 模板痕迹），详情页直接展示会得到「download / lxc」这类看不出来源的值。
// 面板创建容器时把来源镜像写进容器目录的 .gopanel-image 元数据文件，
// 列表 / 详情据此显示正确的镜像名与镜像 ID；老容器依次回退
// lxc.image / lxc.template 配置键，再回退 rootfs 里 /etc/os-release 的
// PRETTY_NAME，保证任何容器都能显示有意义的镜像信息。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// imageMetaFile 容器目录内的镜像元数据文件名（LXC 会忽略未知文件）。
const imageMetaFile = `.gopanel-image`

// containerImageMeta 创建容器时记录的来源镜像。
type containerImageMeta struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// writeImageMeta 把来源镜像写入容器目录；失败只影响展示，不阻断创建。
func writeImageMeta(name string, image ImageEntry) error {
	data, err := json.Marshal(containerImageMeta{ID: image.ID, Name: image.Name})
	if err != nil {
		return err
	}
	// #nosec G306 -- 元数据仅面板进程与同组读取，0640 与容器 config 一致。
	return os.WriteFile(imageMetaPath(name), data, 0o640)
}

// readImageMeta 读取容器创建时记录的镜像元数据。
func readImageMeta(name string) (containerImageMeta, bool) {
	// #nosec G304 G703 -- 路径由固定 LXC 目录与已校验容器名拼接，不接受任意用户路径。
	b, err := os.ReadFile(imageMetaPath(name))
	if err != nil {
		return containerImageMeta{}, false
	}
	var meta containerImageMeta
	if err := json.Unmarshal(b, &meta); err != nil || strings.Compare(meta.Name, ``) == 0 {
		return containerImageMeta{}, false
	}
	return meta, true
}

func imageMetaPath(name string) string {
	return filepath.Join(lxcPath(), name, imageMetaFile)
}

// imageIDText 镜像 ID 展示文本：有记录用镜像 ID，否则退回镜像名。
func imageIDText(name, id string) string {
	if strings.Compare(id, ``) != 0 {
		return id
	}
	return name
}

// imageInfo 返回容器的展示镜像名与镜像 ID（ID 可为空）。
func imageInfo(name string, cfg containerConfig) (string, string) {
	if meta, ok := readImageMeta(name); ok {
		return meta.Name, meta.ID
	}
	if v := cfg.values[`lxc.image`]; strings.Compare(v, ``) != 0 {
		return v, v
	}
	if v := cfg.values[`lxc.template`]; strings.Compare(v, ``) != 0 {
		return v, v
	}
	if v := imageFromOSRelease(name); strings.Compare(v, ``) != 0 {
		return v, ``
	}
	return `lxc`, ``
}

// imageFromOSRelease 从容器 rootfs 的 /etc/os-release 取 PRETTY_NAME，
// 作为老容器（无元数据）的镜像展示兜底，如「Ubuntu 22.04.4 LTS」。
func imageFromOSRelease(name string) string {
	// #nosec G304 G703 -- 路径由固定 LXC 目录与已校验容器名拼接，不接受任意用户路径。
	b, err := os.ReadFile(filepath.Join(lxcPath(), name, `rootfs`, `etc`, `os-release`))
	if err != nil {
		return ``
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `PRETTY_NAME=`) {
			continue
		}
		v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, `PRETTY_NAME=`)), `"'`)
		if strings.Compare(v, ``) != 0 {
			return v
		}
	}
	return ``
}
