// store_package_version.go 原生包下载地址的版本 / 架构占位符解析。
// 版本号有两个口径：GitHub Release tag（如 v0.3.2，用于下载路径段）与
// 资产文件名的核心版本（如 0.3.2，去掉前导 v）。二者不能混用。
package service

import (
	"runtime"
	"strings"
)

// storePackageResolveVersion 解析下载地址里的版本占位符：
//   - ${STORE_APP_VERSION}：原始版本 / tag（v0.3.2），用于 /releases/download/<tag>/；
//   - ${STORE_APP_VERSION_CORE}：去前导 v 的核心版本（0.3.2），用于资产文件名；
//   - 没有占位符时沿用二进制链路的硬编码版本段改写，保持描述兼容性。
func storePackageResolveVersion(value, specVersion, tagVersion string) string {
	if strings.Compare(value, ``) == 0 {
		return value
	}
	effective := specVersion
	if strings.Compare(tagVersion, ``) != 0 {
		effective = tagVersion
	}
	core := strings.TrimPrefix(strings.TrimPrefix(effective, `v`), `V`)
	if !strings.Contains(value, `${STORE_APP_VERSION}`) && !strings.Contains(value, `${STORE_APP_VERSION_CORE}`) {
		return storeBinaryResolveVersion(value, specVersion, tagVersion)
	}
	replacer := strings.NewReplacer(
		`${STORE_APP_VERSION_CORE}`, core,
		`${STORE_APP_VERSION}`, effective,
	)
	return replacer.Replace(value)
}

// storePackageResolveArch 解析架构占位符：${ARCH} 为 GOARCH（amd64 / arm64，
// DEB 包命名口径），${RPM_ARCH} 为 RPM 口径（x86_64 / aarch64）。
func storePackageResolveArch(value string) string {
	replacer := strings.NewReplacer(
		`${ARCH}`, runtime.GOARCH,
		`${RPM_ARCH}`, storePackageRPMArch(),
	)
	return replacer.Replace(value)
}

// storePackageRPMArch 把 GOARCH 映射为 RPM 资产使用的架构名。
func storePackageRPMArch() string {
	switch runtime.GOARCH {
	case `amd64`:
		return `x86_64`
	case `arm64`:
		return `aarch64`
	default:
		return runtime.GOARCH
	}
}

// storePackageManager 返回本地安装包格式对应的包管理器名。
func storePackageManager(format string) string {
	if strings.Compare(format, PackageFormatRpm) == 0 {
		return `rpm`
	}
	return `dpkg`
}

// storePackageFile 返回安装包落盘文件名。
func storePackageFile(format string) string {
	if strings.Compare(format, PackageFormatRpm) == 0 {
		return `package.rpm`
	}
	return `package.deb`
}
