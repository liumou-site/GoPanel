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
func archiveContainerRootfs(name, dest string, logf func(format string, args ...any)) (bool, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	wasRunning := wasRunningState(name)
	if wasRunning {
		logf(`容器 %s 正在运行，先停止以获取一致的 rootfs`, name)
		if _, err := runLXCTimeout(`stop`, 90*time.Second, `-n`, name); err != nil {
			return false, fmt.Errorf(`停止容器失败: %w`, err)
		}
		logf(`容器 %s 已停止`, name)
	} else {
		logf(`容器 %s 当前未运行，直接打包 rootfs`, name)
	}
	logf(`开始打包 rootfs → %s（耗时取决于 rootfs 大小）`, dest)
	_, err := archiveRootfs(name, dest)
	if err == nil {
		logf(`rootfs 打包完成`)
	}
	if wasRunning {
		logf(`恢复容器 %s 运行`, name)
		if _, startErr := runLXCTimeout(`start`, 90*time.Second, `-n`, name, `-d`); startErr != nil {
			logf(`恢复容器运行失败：%v`, startErr)
			if err == nil {
				err = fmt.Errorf(`打包完成但恢复容器运行失败: %w`, startErr)
			} else {
				err = fmt.Errorf(`%w；恢复容器运行也失败: %v`, err, startErr)
			}
		} else {
			logf(`容器 %s 已恢复运行`, name)
		}
	}
	return wasRunning, err
}

// ValidateContainerTemplate 校验模板制作参数与目标路径，供 HTTP 层在创建后台任务前快速失败。
// 真正的制作过程会再次校验，避免任务排队期间状态变化。
func ValidateContainerTemplate(opt TemplateContainerOptions) error {
	name := strings.TrimSpace(opt.Name)
	templateName := strings.TrimSpace(opt.TemplateName)
	if !validContainerName(name) {
		return fmt.Errorf(`容器名不合法`)
	}
	if err := validateImageName(templateName); err != nil {
		return err
	}
	exists, err := containerExists(name)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf(`容器 %s 不存在`, name)
	}
	dir := localImageDir(templateName)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf(`本地镜像 %s 已存在，请先删除后再制作`, templateName)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf(`检查模板目录失败: %w`, err)
	}
	return nil
}

// CreateContainerTemplate 把容器制作为 local/<templateName> 模板镜像。
// 同步调用（测试 / 其他内部入口）不输出过程日志。
func CreateContainerTemplate(opt TemplateContainerOptions) (TemplateContainerResult, error) {
	return CreateContainerTemplateWithLog(opt, nil)
}

// CreateContainerTemplateWithLog 制作模板并把过程输出到 logf（后台任务使用）。
func CreateContainerTemplateWithLog(opt TemplateContainerOptions, logf func(format string, args ...any)) (TemplateContainerResult, error) {
	name := strings.TrimSpace(opt.Name)
	templateName := strings.TrimSpace(opt.TemplateName)
	if logf == nil {
		logf = func(string, ...any) {}
	}
	logf(`校验容器与模板参数：%s → local/%s`, name, templateName)
	if err := ValidateContainerTemplate(opt); err != nil {
		return TemplateContainerResult{}, err
	}
	dir := localImageDir(templateName)
	if err := os.MkdirAll(filepath.Dir(dir), 0o750); err != nil {
		return TemplateContainerResult{}, fmt.Errorf(`创建模板存储目录失败: %w`, err)
	}
	// 用 O_EXCL 语义的 Mkdir 抢占目标目录：即便绕过任务防重入并发调用，
	// 也只有一个请求能写入同一模板，另一个会明确失败而不是互相覆盖。
	if err := os.Mkdir(dir, 0o750); err != nil {
		if os.IsExist(err) {
			return TemplateContainerResult{}, fmt.Errorf(`本地镜像 %s 已存在，请先删除后再制作`, templateName)
		}
		return TemplateContainerResult{}, fmt.Errorf(`创建模板目录失败: %w`, err)
	}
	archive := filepath.Join(dir, `rootfs.tar.gz`)
	restarted, err := archiveContainerRootfs(name, archive, logf)
	if err != nil {
		_ = os.RemoveAll(dir)
		return TemplateContainerResult{}, err
	}
	info, err := os.Stat(archive)
	if err != nil {
		_ = os.RemoveAll(dir)
		return TemplateContainerResult{}, fmt.Errorf(`读取模板归档失败: %w`, err)
	}
	logf(`模板归档已写入：%s（%d 字节）`, archive, info.Size())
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
	logf(`模板 local/%s 已登记到本地镜像缓存`, templateName)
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
	restarted, err := archiveContainerRootfs(name, dest, nil)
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
