// store_offline_bundle.go 单文件离线安装组合包的解包与导入入口。
//
// 组合包由导出侧生成（store_offline_export_package.go）：gzip 压缩的 tar，
// 内含专用配置 app.toml 与主应用包（images.tar.gz / app.tar.gz）。解包按条目名
// 拆出两份内容后复用两文件上传的既有校验与登记链路（OfflineUpload），
// 归档落盘规范不变（data/store/offline/packages/<ident>/），安装任务零改动。
//
// 安全口径：条目名拒绝路径穿越与绝对路径（与 binary 压缩包校验一致）；
// 配置文件限 1 MiB，主应用包累计限 2 GiB，均流式处理不整读进内存。
package service

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// 组合包内的归档条目名（导出侧固定 images.tar.gz / app.tar.gz，
// 兼容手工打包的未压缩形态与 docker save 产物直收的 images.tar）
var storeOfflineBundleArchiveNames = []string{
	storeOfflineDockerArchiveGzName, storeOfflineDockerArchiveName,
	storeOfflineBinaryArchiveName, `app.tar`,
}

// OfflineUploadBundle 导入单文件离线安装组合包：解包出专用配置与主应用包后
// 走两文件上传的既有校验 / 登记 / 落盘链路。bundlePath 为已落盘的临时文件
// 绝对路径，bundleName 为原始文件名（仅用于错误提示）。校验不通过返回包装了
// berrors.ErrInvalidInput 的错误（handler 转 400）。
func (s *StoreService) OfflineUploadBundle(bundlePath, bundleName string) (*StoreOfflineUploadResult, error) {
	configData, archivePath, archiveName, err := s.unpackOfflineBundle(bundlePath)
	if err != nil {
		return nil, err
	}
	// 解包出的主应用包是暂存文件，校验 / 登记结束后即删
	defer func() { _ = os.Remove(archivePath) }()
	result, err := s.OfflineUpload(configData, archivePath, archiveName)
	if err != nil {
		return nil, err
	}
	// 组合包整体上限即主应用包上限（配置文件仅 1 MiB），上传入口已按 2 GiB 拦截
	return result, nil
}

// unpackOfflineBundle 解包组合包，返回专用配置内容与落位暂存的主应用包路径、
// 规范条目名。格式 / 内容问题返回 offlineInvalid（400），暂存写失败原样返回（500）。
func (s *StoreService) unpackOfflineBundle(bundlePath string) ([]byte, string, string, error) {
	// #nosec G304 -- 路径为 handler 暂存上传的组合包临时文件
	f, err := os.Open(bundlePath)
	if err != nil {
		return nil, ``, ``, fmt.Errorf(`读取离线安装组合包失败: %v`, err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, ``, ``, offlineInvalid(`离线安装组合包不是有效的 gzip 压缩包（应为导出的 -offline.tar.gz）`)
	}
	defer func() { _ = gz.Close() }()

	staging, err := s.bundleStagingDir()
	if err != nil {
		return nil, ``, ``, err
	}
	tr := tar.NewReader(gz)
	var configData []byte
	var archivePath, archiveName string
	for {
		hdr, nextErr := tr.Next()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			_ = os.Remove(archivePath)
			return nil, ``, ``, offlineInvalid(`读取组合包内容失败: %v`, nextErr)
		}
		name, ok := bundleEntryName(hdr.Name)
		if !ok {
			_ = os.Remove(archivePath)
			return nil, ``, ``, offlineInvalid(`组合包包含危险路径条目（%s），已拒绝`, hdr.Name)
		}
		switch {
		case strings.Compare(name, storeOfflineConfigName) == 0:
			// 配置文件：限 1 MiB（与两文件上传同口径）
			data, readErr := io.ReadAll(io.LimitReader(tr, StoreOfflineMaxConfigBytes+1))
			if readErr != nil {
				_ = os.Remove(archivePath)
				return nil, ``, ``, offlineInvalid(`读取组合包内配置文件失败: %v`, readErr)
			}
			if len(data) > StoreOfflineMaxConfigBytes {
				_ = os.Remove(archivePath)
				return nil, ``, ``, offlineInvalid(`组合包内配置文件超过 1 MiB 上限`)
			}
			configData = data
		case archiveEntryName(name):
			if strings.Compare(archivePath, ``) != 0 {
				_ = os.Remove(archivePath)
				return nil, ``, ``, offlineInvalid(`组合包内包含多个主应用包（%s 与 %s），请只保留一份`, filepath.Base(archivePath), name)
			}
			archivePath, err = s.copyBundleArchive(staging, tr)
			if err != nil {
				return nil, ``, ``, err
			}
			archiveName = name
		default:
			continue // 未知条目忽略（容错手工打包的说明文件等）
		}
	}
	if configData == nil {
		_ = os.Remove(archivePath)
		return nil, ``, ``, offlineInvalid(`组合包内缺少专用配置文件（app.toml），请使用应用商店导出的组合包或补齐后重新打包`)
	}
	if strings.Compare(archivePath, ``) == 0 {
		return nil, ``, ``, offlineInvalid(`组合包内缺少主应用包（images.tar.gz / app.tar.gz），请使用应用商店导出的组合包或补齐后重新打包`)
	}
	return configData, archivePath, archiveName, nil
}

// bundleEntryName 清洗组合包条目名：拒绝路径穿越 / 绝对路径 / 目录条目之外的
// 危险形态（与 binary 压缩包校验同口径），返回净化后的条目名。
func bundleEntryName(raw string) (string, bool) {
	clean := strings.TrimSuffix(strings.TrimPrefix(strings.ReplaceAll(raw, `\`, `/`), `./`), `/`)
	if strings.Compare(clean, ``) == 0 || strings.HasPrefix(clean, `/`) || strings.Contains(clean, `../`) {
		return ``, false
	}
	// 多级目录条目按末段参与匹配（容错手工打包时套了一层目录的组合包）
	if idx := strings.LastIndex(clean, `/`); idx >= 0 {
		clean = clean[idx+1:]
	}
	return clean, true
}

// archiveEntryName 判断条目名是否为主应用包
func archiveEntryName(name string) bool {
	for _, candidate := range storeOfflineBundleArchiveNames {
		if strings.Compare(name, candidate) == 0 {
			return true
		}
	}
	return false
}

// copyBundleArchive 把组合包内的主应用包条目流式复制到暂存文件
// （累计超过 2 GiB 拒绝），返回暂存路径。
func (s *StoreService) copyBundleArchive(staging string, tr *tar.Reader) (string, error) {
	tmp, err := os.CreateTemp(staging, `bundle-*.pkg`)
	if err != nil {
		return ``, fmt.Errorf(`创建主应用包暂存文件失败: %v`, err)
	}
	tmpPath := tmp.Name()
	written, copyErr := io.Copy(tmp, io.LimitReader(tr, StoreOfflineMaxArchiveBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		return ``, fmt.Errorf(`保存组合包内主应用包失败: %v`, firstErr(copyErr, closeErr))
	}
	if written > StoreOfflineMaxArchiveBytes {
		_ = os.Remove(tmpPath)
		return ``, offlineInvalid(`组合包内主应用包超过 2 GiB 上限`)
	}
	return tmpPath, nil
}

// bundleStagingDir 组合包解包的暂存目录（与上传暂存同目录，确保与归档目录
// 同一文件系统，rename 原子落位）
func (s *StoreService) bundleStagingDir() (string, error) {
	staging := s.OfflineStaging()
	if err := os.MkdirAll(staging, 0o750); err != nil {
		return ``, fmt.Errorf(`创建解包暂存目录失败: %v`, err)
	}
	return staging, nil
}

// firstErr 返回第一个非空错误
func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
