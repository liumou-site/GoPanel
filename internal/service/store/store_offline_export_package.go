// store_offline_export_package.go 已安装应用导出的**单文件**离线安装包打包。
//
// 包为 gzip 压缩的 tar（规范文件名 gopanel-<ident>-<version>-<arch>-offline.tar.gz），
// 内含两份内容，导入侧（store_offline_bundle.go）按条目名拆包：
//   - app.toml：专用配置文件（见 store_offline_export_config.go）；
//   - images.tar.gz（docker）/ app.tar.gz（binary）：主应用包（见
//     store_offline_export_archive.go，直接把既有归档产物收进组合包）。
//
// 一台机器导出、另一台机器「应用商店 → 离线安装」上传这一个文件即可完成迁移；
// 组合包整体 gzip 压缩，镜像与应用内容不再单独分发。
package service

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// StoreExportPackage 导出的单文件离线安装包：Path 为组合包绝对路径（临时文件，
// 下载完成即删），FileName 为下载时的规范文件名，ConfigName / ArchiveName 为
// 包内两份内容的条目名（展示用）。
type StoreExportPackage struct {
	Path        string // 组合包文件绝对路径
	FileName    string // 下载时的规范文件名
	ConfigName  string // 包内专用配置文件条目名（app.toml）
	ArchiveName string // 包内主应用包条目名（images.tar.gz / app.tar.gz）
}

// storeExportPackageName 单文件离线安装包规范文件名
func storeExportPackageName(base string) string { return base + `-offline.tar.gz` }

// InstalledExportPackage 打包单文件离线安装包：先生成主应用包归档与专用配置，
// 再把两者收进一个 gzip 压缩的 tar。归档生成复用 InstalledExportArchive
// （docker 为 docker save 产物、binary 为工作目录重打包或离线导入应用复用的
// 原包），收包完成后按其 Remove 标记清理临时归档。包内条目用落盘规范短名
// （app.toml / images.tar.gz / app.tar.gz），与解包侧（store_offline_bundle.go）
// 及归档目录落盘名一一对应。
func (s *StoreService) InstalledExportPackage(id uint) (*StoreExportPackage, error) {
	preview, err := s.InstalledExportPreview(id)
	if err != nil {
		return nil, err
	}
	if len(preview.Problems) > 0 {
		return nil, fmt.Errorf(`该应用当前无法导出：%s`, joinExportProblems(preview.Problems))
	}
	configData, err := s.InstalledExportConfig(id)
	if err != nil {
		return nil, err
	}
	archive, err := s.InstalledExportArchive(id)
	if err != nil {
		return nil, err
	}
	// 临时归档（Remove=true）收包后删除；离线导入应用复用的原包（Remove=false）保留
	if archive.Remove {
		defer func() { _ = os.Remove(archive.Path) }()
	}
	target, err := s.storeExportTempPath()
	if err != nil {
		return nil, err
	}
	if err := storeExportWrapPackage(configData, archive.Path, preview.ArchiveName, target); err != nil {
		_ = os.Remove(target)
		return nil, err
	}
	logger.Info(`导出离线安装组合包完成`,
		zap.String(`ident`, preview.Ident), zap.String(`version`, preview.Version),
		zap.String(`file`, preview.PackageName), zap.String(`archive`, preview.ArchiveName))
	return &StoreExportPackage{
		Path:        target,
		FileName:    preview.PackageName,
		ConfigName:  preview.ConfigName,
		ArchiveName: preview.ArchiveName,
	}, nil
}

// joinExportProblems 汇总不可导出原因（与服务端错误口径一致）
func joinExportProblems(problems []string) string {
	out := ``
	for i, p := range problems {
		if i > 0 {
			out += `；`
		}
		out += p
	}
	return out
}

// storeExportWrapPackage 把专用配置与主应用包收进 gzip 压缩的 tar 组合包。
// 条目固定 app.toml + <archiveName>（archiveName 为规范主应用包名，临时归档
// 文件本身的名字不可用）；归档条目流式复制（可能数 GB，不整读进内存），
// 归属与时间戳脱敏口径与工作目录重打包一致。
func storeExportWrapPackage(configData []byte, archivePath, archiveName, target string) error {
	info, err := os.Stat(archivePath)
	if err != nil {
		return fmt.Errorf(`读取主应用包失败: %v`, err)
	}
	src, err := os.Open(archivePath) // #nosec G304 -- archivePath 由本包导出临时路径生成，非 HTTP 输入
	if err != nil {
		return fmt.Errorf(`读取主应用包失败: %v`, err)
	}
	defer func() { _ = src.Close() }()

	out, err := os.Create(target) // #nosec G304 -- target 由本包导出临时路径生成，非 HTTP 输入
	if err != nil {
		return fmt.Errorf(`创建导出组合包失败: %v`, err)
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)

	// 条目一：专用配置文件 app.toml
	if err := tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeReg, Name: storeOfflineConfigName,
		Size: int64(len(configData)), Mode: 0o640, ModTime: time.Time{},
	}); err != nil {
		return storeExportWrapAbort(out, tw, gz, err)
	}
	if _, err := tw.Write(configData); err != nil {
		return storeExportWrapAbort(out, tw, gz, err)
	}
	// 条目二：主应用包（流式复制）
	if err := tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeReg, Name: archiveName,
		Size: info.Size(), Mode: 0o640, ModTime: time.Time{},
	}); err != nil {
		return storeExportWrapAbort(out, tw, gz, err)
	}
	if _, err := io.Copy(tw, src); err != nil {
		return storeExportWrapAbort(out, tw, gz, err)
	}
	// 逐层收尾：tar → gzip → 文件，任何一层出错都按失败处理并清理半成品
	twErr := tw.Close()
	gzErr := gz.Close()
	outErr := out.Close()
	switch {
	case twErr != nil:
		return fmt.Errorf(`收尾导出组合包失败: %v`, twErr)
	case gzErr != nil:
		return fmt.Errorf(`压缩导出组合包失败: %v`, gzErr)
	case outErr != nil:
		return fmt.Errorf(`写入导出组合包失败: %v`, outErr)
	}
	return nil
}

// storeExportWrapAbort 收包中途出错：关闭句柄并删除半成品，返回原始错误
func storeExportWrapAbort(out *os.File, tw *tar.Writer, gz *gzip.Writer, cause error) error {
	_ = tw.Close()
	_ = gz.Close()
	_ = out.Close()
	_ = os.Remove(out.Name())
	return fmt.Errorf(`写入导出组合包失败: %v`, cause)
}
