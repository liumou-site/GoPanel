// images_storage.go LXC 镜像目录的初始化与 LXC download 缓存适配。
package lxcapi

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// ensureImageStorage 创建面板镜像目录，并把 LXC download 模板的 cache 目录
// 指向面板实际保存位置。
//
// LXC 的 download 模板固定使用 ${LXC_CACHE_PATH}/download/<dist>/...；面板
// 实际文件落在 images/<dist>/...，因此建立同级的 download -> images 链接。
// 旧 /var/cache/lxc 不做任何扫描或迁移。
func ensureImageStorage() error {
	for _, dir := range []string{remoteImageRoot(), localImageRoot()} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf(`创建 LXC 镜像目录 %s 失败: %w`, dir, err)
		}
	}
	return ensureLXCDownloadLink()
}

func ensureLXCDownloadLink() error {
	// 测试或自定义根目录不参与 LXC 模板缓存适配。
	if strings.Compare(remoteImageRoot(), defaultLXCImageRoot) != 0 {
		return nil
	}
	base := filepath.Dir(defaultLXCImageRoot)
	link := filepath.Join(base, `download`)
	info, err := os.Lstat(link)
	switch {
	case err == nil && info.Mode()&os.ModeSymlink != 0:
		target, readErr := os.Readlink(link)
		if readErr != nil {
			return fmt.Errorf(`读取 LXC 下载缓存链接失败: %w`, readErr)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(base, target)
		}
		if filepath.Clean(target) == defaultLXCImageRoot {
			return nil
		}
		logger.Warn(`LXC 下载缓存链接指向非面板目录，保持原状`,
			zap.String(`link`, link), zap.String(`target`, target))
		return nil
	case err == nil:
		// 已存在普通目录时不覆盖，避免破坏宿主机已有缓存；但面板下拉镜像
		// 仍会写到 images，创建容器时 LXC 可能读不到，需要运维显式处理。
		logger.Warn(`LXC 下载缓存路径已被目录占用，下载镜像将无法被 LXC 模板命中`,
			zap.String(`path`, link))
		return nil
	case !os.IsNotExist(err):
		return fmt.Errorf(`检查 LXC 下载缓存路径失败: %w`, err)
	}
	if err := os.Symlink(defaultLXCImageRoot, link); err != nil {
		return fmt.Errorf(`创建 LXC 下载缓存链接失败: %w`, err)
	}
	return nil
}
