// archive_container.go 容器模板制作与导出：停止 → 打包 → 恢复运行。
package lxcapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// archiveContainerRootfs 在容器停止状态下打包 rootfs，结束后恢复原运行状态。
func archiveContainerRootfs(name, dest string) (bool, error) {
	wasRunning := wasRunningState(name)
	if wasRunning {
		if _, err := runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			return false, fmt.Errorf(`停止容器失败: %w`, err)
		}
	}
	_, err := archiveRootfs(name, dest)
	if wasRunning {
		if _, startErr := runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); startErr != nil {
			if err == nil {
				err = fmt.Errorf(`打包完成但恢复容器运行失败: %w`, startErr)
			} else {
				err = fmt.Errorf(`%w；恢复容器运行也失败: %v`, err, startErr)
			}
		}
	}
	return wasRunning, err
}

// CreateContainerTemplate 把容器制作为 local/<templateName> 模板镜像。
func CreateContainerTemplate(opt TemplateContainerOptions) (TemplateContainerResult, error) {
	name := strings.TrimSpace(opt.Name)
	templateName := strings.TrimSpace(opt.TemplateName)
	if !validContainerName(name) {
		return TemplateContainerResult{}, fmt.Errorf(`容器名不合法`)
	}
	if err := validateImageName(templateName); err != nil {
		return TemplateContainerResult{}, err
	}
	exists, err := containerExists(name)
	if err != nil {
		return TemplateContainerResult{}, err
	}
	if !exists {
		return TemplateContainerResult{}, fmt.Errorf(`容器 %s 不存在`, name)
	}
	dir := localImageDir(templateName)
	if _, err := os.Stat(dir); err == nil {
		return TemplateContainerResult{}, fmt.Errorf(`本地镜像 %s 已存在，请先删除后再制作`, templateName)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return TemplateContainerResult{}, fmt.Errorf(`创建模板目录失败: %w`, err)
	}
	archive := filepath.Join(dir, `rootfs.tar.gz`)
	restarted, err := archiveContainerRootfs(name, archive)
	if err != nil {
		_ = os.RemoveAll(dir)
		return TemplateContainerResult{}, err
	}
	info, err := os.Stat(archive)
	if err != nil {
		_ = os.RemoveAll(dir)
		return TemplateContainerResult{}, fmt.Errorf(`读取模板归档失败: %w`, err)
	}
	meta := localImageMeta{
		Name: templateName, Archive: `rootfs.tar.gz`, Original: templateName + `.tar.gz`,
		Size: info.Size(), Created: time.Now().Unix(),
	}
	data, _ := json.Marshal(meta)
	if err := os.WriteFile(filepath.Join(dir, `meta.json`), data, 0o640); err != nil { // #nosec G306 -- 元数据权限。
		_ = os.RemoveAll(dir)
		return TemplateContainerResult{}, fmt.Errorf(`写入模板元数据失败: %w`, err)
	}
	entry, err := readLocalImage(templateName)
	if err != nil {
		_ = os.RemoveAll(dir)
		return TemplateContainerResult{}, err
	}
	_, _ = RefreshImages()
	return TemplateContainerResult{Image: entry, Restarted: restarted}, nil
}

// ExportContainerRootfs 导出容器 rootfs 为临时 tar.gz，供 HTTP 下载。
// 文件由调用方在响应结束后删除。
func ExportContainerRootfs(name string) (ExportContainerResult, error) {
	name = strings.TrimSpace(name)
	if !validContainerName(name) {
		return ExportContainerResult{}, fmt.Errorf(`容器名不合法`)
	}
	exists, err := containerExists(name)
	if err != nil {
		return ExportContainerResult{}, err
	}
	if !exists {
		return ExportContainerResult{}, fmt.Errorf(`容器 %s 不存在`, name)
	}
	stamp := time.Now().Format(`20060102-150405`)
	fileName := name + `-` + stamp + `.tar.gz`
	dest := filepath.Join(os.TempDir(), `gopanel-lxc-export-`+fileName)
	restarted, err := archiveContainerRootfs(name, dest)
	if err != nil {
		_ = os.Remove(dest)
		return ExportContainerResult{}, err
	}
	info, err := os.Stat(dest)
	if err != nil {
		_ = os.Remove(dest)
		return ExportContainerResult{}, fmt.Errorf(`读取导出归档失败: %w`, err)
	}
	return ExportContainerResult{
		Name: name, Path: dest, FileName: fileName, Size: info.Size(), Restarted: restarted,
	}, nil
}
