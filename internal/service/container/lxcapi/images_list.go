// images_list.go LXC 镜像缓存目录扫描、镜像查找与路径 / 归档辅助。
//
// 从 images.go 拆出（单文件 300 行门禁）：列表与导入删除留在 images.go，
// 目录遍历和底层文件辅助集中在这里。
package lxcapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func listRemoteImages() ([]ImageEntry, error) {
	root := remoteImageRoot()
	distDirs, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []ImageEntry{}, nil
		}
		return nil, err
	}
	out := []ImageEntry{}
	for _, dist := range distDirs {
		if !dist.IsDir() {
			continue
		}
		for _, release := range readSubdirs(filepath.Join(root, dist.Name())) {
			for _, arch := range readSubdirs(filepath.Join(root, dist.Name(), release)) {
				for _, variant := range readSubdirs(filepath.Join(root, dist.Name(), release, arch)) {
					entry, err := readRemoteImage(dist.Name(), release, arch, variant)
					if err == nil {
						out = append(out, entry)
					}
				}
			}
		}
	}
	return out, nil
}

func readSubdirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), `.`) {
			names = append(names, entry.Name())
		}
	}
	return names
}

func readRemoteImage(dist, release, arch, variant string) (ImageEntry, error) {
	dir := remoteImageDir(dist, release, arch, variant)
	rootfs := filepath.Join(dir, `rootfs.tar.xz`)
	info, err := os.Stat(rootfs)
	if err != nil {
		return ImageEntry{}, err
	}
	build := strings.TrimSpace(readText(filepath.Join(dir, `build_id`)))
	server := strings.TrimSpace(readText(filepath.Join(dir, `.gopanel-server`)))
	created := info.ModTime().Unix()
	return ImageEntry{
		ID:   strings.Join([]string{dist, release, arch, variant}, `/`),
		Name: `lxc/` + dist + `:` + release, Dist: dist, Release: release,
		Arch: arch, Variant: variant, Source: `remote`, Build: build,
		Server: server, Path: rootfs, Size: info.Size(), Created: created,
	}, nil
}

func listLocalImages() ([]ImageEntry, error) {
	managed, err := listManagedLocalImages()
	if err != nil {
		return nil, err
	}
	bare, err := listBareLocalImages()
	if err != nil {
		return nil, err
	}
	return append(managed, bare...), nil
}

// listManagedLocalImages 扫描面板上传目录：每个镜像是一个带 meta.json 的子目录。
func listManagedLocalImages() ([]ImageEntry, error) {
	root := localImageRoot()
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []ImageEntry{}, nil
		}
		return nil, err
	}
	out := []ImageEntry{}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), `.`) {
			continue
		}
		item, err := readLocalImage(entry.Name())
		if err == nil {
			out = append(out, item)
		}
	}
	return out, nil
}

func readLocalImage(name string) (ImageEntry, error) {
	if err := validateImageName(name); err != nil {
		return ImageEntry{}, err
	}
	dir := localImageDir(name)
	// #nosec G304 G703 -- dir 由固定镜像根目录与已校验镜像名生成。
	data, err := os.ReadFile(filepath.Join(dir, `meta.json`))
	if err != nil {
		return ImageEntry{}, err
	}
	var meta localImageMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return ImageEntry{}, err
	}
	archive := filepath.Join(dir, filepath.Base(meta.Archive))
	info, err := os.Stat(archive)
	if err != nil {
		return ImageEntry{}, err
	}
	file := filepath.Base(meta.Original)
	if strings.Compare(file, ``) == 0 {
		file = filepath.Base(archive)
	}
	size := meta.Size
	// 老的 meta.json 可能没记大小，以实际归档文件为准，避免列表显示「-」。
	if size <= 0 {
		size = info.Size()
	}
	return ImageEntry{
		ID: `local/` + name, Name: `lxc/local:` + name, Dist: `local`,
		Release: name, Arch: `rootfs`, Variant: `default`, Source: `local`,
		Storage: localManagedLabel, File: file, Path: archive,
		Size: size, Created: meta.Created, archive: archive,
	}, nil
}

func splitRemoteID(id string) ([4]string, error) {
	var out [4]string
	parts := strings.Split(strings.Trim(id, `/`), `/`)
	if len(parts) != 4 {
		return out, fmt.Errorf(`LXC 镜像 ID 非法: %s`, id)
	}
	for i, part := range parts {
		if !validImagePart(part) {
			return out, fmt.Errorf(`LXC 镜像 ID 含非法字符: %s`, id)
		}
		out[i] = part
	}
	return out, nil
}

func validImagePart(part string) bool {
	if strings.Compare(part, ``) == 0 || len(part) > 64 || strings.Compare(part, `.`) == 0 || strings.Compare(part, `..`) == 0 {
		return false
	}
	for _, r := range part {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '.' || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func validateImageName(name string) error {
	if !validImagePart(name) {
		return fmt.Errorf(`镜像名非法（仅字母数字 . _ -，且不能为 . / ..）`)
	}
	return nil
}

// defaultLXCImageRoot 面板管理 LXC 镜像的默认根目录。
//
// 远程下载与 local/<name> 上传都收敛在面板数据目录下，不再使用宿主
// /var/cache/lxc 或 /var/lib/gopanel/lxc-images；旧目录不做扫描兼容。
const defaultLXCImageRoot = `/opt/gopanel/data/lxc/images`

// remoteImageRoot 远程 download 镜像的保存根目录。
//
// 默认固定为 /opt/gopanel/data/lxc/images/<dist>/<release>/<arch>/<variant>；
// GOPANEL_LXC_IMAGE_ROOT 仅用于测试隔离。LXC download 模板要求的 cache 目录
// 由 ensureImageStorage 建立的 download -> images 链接适配，不改变实际落盘位置。
func remoteImageRoot() string {
	if v := strings.TrimSpace(os.Getenv(`GOPANEL_LXC_IMAGE_ROOT`)); strings.Compare(v, ``) != 0 && filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return defaultLXCImageRoot
}

func remoteImageDir(dist, release, arch, variant string) string {
	return filepath.Join(remoteImageRoot(), dist, release, arch, variant)
}

// localImageRoot 面板上传 / 根层裸归档的默认目录：images/local。
// 与远程 dist 目录分开，避免 dist 名与上传镜像名冲突。
func localImageRoot() string {
	if v := strings.TrimSpace(os.Getenv(`GOPANEL_LXC_IMAGE_DIR`)); strings.Compare(v, ``) != 0 && filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return filepath.Join(defaultLXCImageRoot, `local`)
}

func localImageDir(name string) string { return filepath.Join(localImageRoot(), name) }

func archiveExtension(name string) string {
	lower := strings.ToLower(name)
	for _, ext := range []string{`.tar.gz`, `.tgz`, `.tar.xz`, `.tar.zst`, `.tar`} {
		if strings.HasSuffix(lower, ext) {
			return ext
		}
	}
	return ``
}

func copyFile(src, dst string) error {
	// #nosec G304 -- src 为面板缓存内的固定文件。
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	// #nosec G304 -- dst 为面板缓存内的固定目标。
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func readText(path string) string {
	// #nosec G304 -- path 为面板缓存内的固定元数据文件。
	data, err := os.ReadFile(path)
	if err != nil {
		return ``
	}
	return string(data)
}
