// images_local.go 宿主机本地 LXC 模板文件扫描。
//
// PVE 把 CT 模板当作普通文件放在本地存储的 template/cache 目录，文件名
// 就是模板名（如 ubuntu-22.04-standard_22.04-1_amd64.tar.zst），不是
// 面板上传目录那种「子目录 + meta.json」结构。这里同时扫描两类位置：
//   - 面板镜像目录 /opt/gopanel/data/lxc/images/local：每镜像一个子目录；
//   - 宿主机模板目录：直接列出 *.tar / *.tar.gz / *.tgz / *.tar.xz / *.tar.zst。
//
// 默认扫描 PVE 的 /var/lib/vz/template/cache；额外目录用
// GOPANEL_LXC_IMAGE_DIRS（os.PathListSeparator 分隔的绝对路径）追加。
package lxcapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// localManagedLabel 面板上传镜像目录的展示名。
const localManagedLabel = `面板镜像目录`

// pveTemplateCache PVE 默认 local 存储的 CT 模板目录。
const pveTemplateCache = `/var/lib/vz/template/cache`

// localImageRootSpec 一个可扫描的本地模板目录。
type localImageRootSpec struct {
	// Key 稳定的目录键，用于 local/<key>/<name> 形式的镜像 ID。
	Key string
	// Label 展示给用户的目录名称。
	Label string
	// Path 宿主机绝对目录。
	Path string
}

// localImageRoots 返回全部本地模板目录；同一路径只保留一次。
func localImageRoots() []localImageRootSpec {
	roots := make([]localImageRootSpec, 0, 3)
	seen := map[string]bool{}
	add := func(key, label, path string) {
		path = strings.TrimSpace(path)
		if strings.Compare(path, ``) == 0 || !filepath.IsAbs(path) {
			return
		}
		path = filepath.Clean(path)
		if seen[path] {
			return
		}
		seen[path] = true
		roots = append(roots, localImageRootSpec{Key: key, Label: label, Path: path})
	}

	add(`panel`, localManagedLabel, localImageRoot())
	add(`pve`, `PVE 模板缓存`, pveTemplateCache)
	for i, raw := range filepath.SplitList(strings.TrimSpace(os.Getenv(`GOPANEL_LXC_IMAGE_DIRS`))) {
		add(fmt.Sprintf(`extra%d`, i+1), fmt.Sprintf(`自定义镜像目录 %d`, i+1), raw)
	}
	return roots
}

func localImageRootByKey(key string) (localImageRootSpec, bool) {
	for _, root := range localImageRoots() {
		if strings.Compare(root.Key, key) == 0 {
			return root, true
		}
	}
	return localImageRootSpec{}, false
}

// listBareLocalImages 扫描各本地模板目录根层的归档文件。
func listBareLocalImages() ([]ImageEntry, error) {
	out := []ImageEntry{}
	seen := map[string]bool{}
	for _, root := range localImageRoots() {
		entries, err := os.ReadDir(root.Path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf(`读取 LXC 模板目录 %s 失败: %w`, root.Path, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || strings.HasPrefix(name, `.`) || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			ext := archiveExtension(name)
			if strings.Compare(ext, ``) == 0 {
				continue
			}
			base := name[:len(name)-len(ext)]
			if !validImagePart(base) {
				continue
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			id := `local/` + root.Key + `/` + base
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, bareLocalImage(root, filepath.Join(root.Path, name), base, info))
		}
	}
	return out, nil
}

// readBareLocalImage 按目录键 + 模板名查找宿主机模板文件。
func readBareLocalImage(rootKey, name string) (ImageEntry, error) {
	root, ok := localImageRootByKey(rootKey)
	if !ok {
		return ImageEntry{}, fmt.Errorf(`未知 LXC 模板目录: %s`, rootKey)
	}
	if err := validateImageName(name); err != nil {
		return ImageEntry{}, err
	}
	path, info, err := findBareLocalArchive(root.Path, name)
	if err != nil {
		return ImageEntry{}, err
	}
	return bareLocalImage(root, path, name, info), nil
}

// removeBareLocalImage 删除宿主机模板目录中的单个归档文件。
func removeBareLocalImage(rootKey, name string) error {
	root, ok := localImageRootByKey(rootKey)
	if !ok {
		return fmt.Errorf(`未知 LXC 模板目录: %s`, rootKey)
	}
	if err := validateImageName(name); err != nil {
		return err
	}
	path, _, err := findBareLocalArchive(root.Path, name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// findBareLocalArchive 在目录根层查找指定模板名对应的归档。
func findBareLocalArchive(root, name string) (string, os.FileInfo, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ``, nil, err
	}
	for _, entry := range entries {
		fileName := entry.Name()
		if entry.IsDir() || strings.HasPrefix(fileName, `.`) || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		ext := archiveExtension(fileName)
		if strings.Compare(ext, ``) == 0 || strings.Compare(fileName[:len(fileName)-len(ext)], name) != 0 {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		return filepath.Join(root, fileName), info, nil
	}
	return ``, nil, fmt.Errorf(`找不到本地 LXC 模板 %s`, name)
}

func bareLocalImage(root localImageRootSpec, path, name string, info os.FileInfo) ImageEntry {
	return ImageEntry{
		ID: `local/` + root.Key + `/` + name, Name: `lxc/local:` + name,
		Dist: `local`, Release: name, Arch: `rootfs`, Variant: `default`,
		Source: `local`, Storage: root.Label, File: filepath.Base(path),
		Path: path, Size: info.Size(), Created: info.ModTime().Unix(), archive: path,
	}
}
