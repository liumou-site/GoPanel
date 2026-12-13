package lxcapi

// images.go LXC 镜像缓存与本地导入镜像的列表 / 查找 / 删除。
//
// 标准 LXC 没有 Docker 那样的镜像仓库：download 模板把 rootfs 与元数据缓存
// 在 /opt/gopanel/data/lxc/images/<dist>/<release>/<arch>/<variant>，容器创建时
// 直接从该缓存解包。因此面板把缓存目录视为“LXC 镜像”，另外支持上传本地
// rootfs 归档作为 local/<name> 镜像，并直接扫描宿主机模板目录中的裸归档
// （PVE /var/lib/vz/template/cache 与 GOPANEL_LXC_IMAGE_DIRS）。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ImageEntry 一个 LXC 镜像（远程缓存、面板上传或宿主机本地模板文件）。
type ImageEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Dist    string `json:"dist"`
	Release string `json:"release"`
	Arch    string `json:"arch"`
	Variant string `json:"variant"`
	Source  string `json:"source"`
	Build   string `json:"build,omitempty"`
	Server  string `json:"server,omitempty"`
	// Storage 本地文件来源目录的可读名称（面板目录 / PVE 模板缓存 / 自定义目录）。
	Storage string `json:"storage,omitempty"`
	// File 本地归档文件名（远程缓存为空）。
	File string `json:"file,omitempty"`
	// Path 镜像文件的宿主机绝对路径（本地归档 / 远程缓存 rootfs）。
	Path    string `json:"path,omitempty"`
	Size    int64  `json:"size"`
	Created int64  `json:"created"`

	// archive 本地镜像的归档绝对路径；不对外暴露。
	archive string
}

// localImageMeta 本地导入镜像的元数据。
type localImageMeta struct {
	Name     string `json:"name"`
	Archive  string `json:"archive"`
	Original string `json:"original"`
	Size     int64  `json:"size"`
	Created  int64  `json:"created"`
}

// ImportImageOptions 本地上传镜像参数。
type ImportImageOptions struct {
	// TempPath 已落盘的 rootfs 归档临时文件。
	TempPath string
	// Name 镜像名（字母数字、点、下划线、连字符）。
	Name string
	// OriginalName 上传时的原始文件名（用于识别压缩格式）。
	OriginalName string
}

// scanImages 扫描远程缓存与本地模板目录（不经过进程内缓存）。
func scanImages() ([]ImageEntry, error) {
	remote, err := listRemoteImages()
	if err != nil {
		return nil, err
	}
	local, err := listLocalImages()
	if err != nil {
		return nil, err
	}
	items := append(remote, local...)
	return items, nil
}

// FindImage 按 ID 查找镜像。
func FindImage(id string) (ImageEntry, error) {
	if strings.HasPrefix(id, `local/`) {
		rest := strings.TrimPrefix(id, `local/`)
		// 新格式 local/<目录键>/<名称> 指向宿主机模板目录中的裸归档；
		// 旧格式 local/<名称> 仍是面板上传的带 meta.json 的镜像目录。
		if rootKey, name, ok := strings.Cut(rest, `/`); ok {
			return readBareLocalImage(rootKey, name)
		}
		return readLocalImage(rest)
	}
	parts, err := splitRemoteID(id)
	if err != nil {
		return ImageEntry{}, err
	}
	return readRemoteImage(parts[0], parts[1], parts[2], parts[3])
}

// RemoveImage 删除远程缓存或本地镜像。
func RemoveImage(id string) error {
	if strings.HasPrefix(id, `local/`) {
		rest := strings.TrimPrefix(id, `local/`)
		if rootKey, name, ok := strings.Cut(rest, `/`); ok {
			if err := removeBareLocalImage(rootKey, name); err != nil {
				return err
			}
			_, _ = RefreshImages()
			return nil
		}
		if err := validateImageName(rest); err != nil {
			return err
		}
		if err := os.RemoveAll(localImageDir(rest)); err != nil {
			return err
		}
		_, _ = RefreshImages()
		return nil
	}
	parts, err := splitRemoteID(id)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(remoteImageDir(parts[0], parts[1], parts[2], parts[3])); err != nil {
		return err
	}
	_, _ = RefreshImages()
	return nil
}

// ImportLocalImage 把临时归档移动/复制到本地镜像目录并写入元数据。
func ImportLocalImage(opt ImportImageOptions) (ImageEntry, error) {
	if err := validateImageName(opt.Name); err != nil {
		return ImageEntry{}, err
	}
	ext := archiveExtension(opt.OriginalName)
	if strings.Compare(ext, ``) == 0 {
		return ImageEntry{}, fmt.Errorf(`仅支持 .tar / .tar.gz / .tgz / .tar.xz / .tar.zst 归档`)
	}
	dir := localImageDir(opt.Name)
	if _, err := os.Stat(dir); err == nil {
		return ImageEntry{}, fmt.Errorf(`本地镜像 %s 已存在`, opt.Name)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return ImageEntry{}, fmt.Errorf(`创建本地镜像目录失败: %w`, err)
	}
	archive := filepath.Join(dir, `rootfs`+ext)
	if err := copyFile(opt.TempPath, archive); err != nil {
		_ = os.RemoveAll(dir)
		return ImageEntry{}, fmt.Errorf(`保存镜像归档失败: %w`, err)
	}
	info, err := os.Stat(archive)
	if err != nil {
		_ = os.RemoveAll(dir)
		return ImageEntry{}, fmt.Errorf(`读取镜像归档失败: %w`, err)
	}
	meta := localImageMeta{
		Name: opt.Name, Archive: filepath.Base(archive), Original: opt.OriginalName,
		Size: info.Size(), Created: time.Now().Unix(),
	}
	data, _ := json.Marshal(meta)
	// #nosec G306 -- 元数据仅面板进程使用，0640 保留组读权限。
	if err := os.WriteFile(filepath.Join(dir, `meta.json`), data, 0o640); err != nil {
		_ = os.RemoveAll(dir)
		return ImageEntry{}, fmt.Errorf(`写入镜像元数据失败: %w`, err)
	}
	entry, err := readLocalImage(opt.Name)
	if err != nil {
		return ImageEntry{}, err
	}
	_, _ = RefreshImages()
	return entry, nil
}
