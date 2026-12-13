// Package file 文件管理域的数据结构。
//
// 领域说明：面向服务器的通用文件管理器（参考 1Panel 的文件管理），
// 提供目录浏览、上传下载、文本编辑、压缩解压、重命名/复制/移动、
// 权限修改与目录容量统计。所有路径均以「文件管理根目录」为基准，
// 越界访问一律拒绝（见 service/file 的 PathGuard）。
//
// 分块约定（与 model/doc.go 一致）：
//   - model.go     领域常量、枚举与纯领域方法
//   - Params.go    函数之间的内部传参
//   - Request.go   写操作请求体（入参）
//   - Responses.go 读操作响应体（出参）
package file

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// 文件类型（前端按此渲染图标与操作项）。
const (
	KindDir     = `dir`
	KindFile    = `file`
	KindSymlink = `symlink`
	KindOther   = `other`
)

// 压缩格式（参见主流开源实现：1Panel 使用 tar/gzip/zip）。
const (
	ArchiveZip = `zip`
	ArchiveTar = `tar`
	ArchiveGz  = `tar.gz`
	ArchiveTgz = `tgz`
	ArchiveBz2 = `tar.bz2`
	ArchiveXz  = `tar.xz`
)

// ArchiveFormats 支持的压缩格式清单（前端下拉使用）。
var ArchiveFormats = []string{ArchiveZip, ArchiveTar, ArchiveGz, ArchiveBz2, ArchiveXz}

// IsSupportedArchive 判断格式是否受支持（不区分大小写，兼容 .tgz）。
func IsSupportedArchive(format string) bool {
	normalized := strings.ToLower(strings.TrimSpace(format))
	switch normalized {
	case ArchiveZip, ArchiveTar, ArchiveGz, ArchiveTgz, ArchiveBz2, ArchiveXz:
		return true
	default:
		return false
	}
}

// NormalizeArchive 归一化压缩格式（tgz 统一按 tar.gz 处理）。
func NormalizeArchive(format string) string {
	normalized := strings.ToLower(strings.TrimSpace(format))
	if strings.EqualFold(normalized, ArchiveTgz) {
		return ArchiveGz
	}
	return normalized
}

// KindOf 依据文件信息判定文件类型。
func KindOf(info os.FileInfo) string {
	if info == nil {
		return KindOther
	}
	mode := info.Mode()
	switch {
	case mode&os.ModeSymlink != 0:
		return KindSymlink
	case info.IsDir():
		return KindDir
	case mode.IsRegular():
		return KindFile
	default:
		return KindOther
	}
}

// CleanRel 规范化「相对根目录」的子路径：统一正斜杠，去掉前缀 / 与末尾 /。
func CleanRel(sub string) string {
	sub = strings.TrimSpace(strings.ReplaceAll(sub, `\`, `/`))
	sub = strings.TrimPrefix(sub, `/`)
	if strings.Compare(sub, ``) == 0 || strings.Compare(sub, `.`) == 0 {
		return ``
	}
	cleaned := path.Clean(sub)
	if strings.Compare(cleaned, `.`) == 0 || strings.Compare(cleaned, `/`) == 0 {
		return ``
	}
	return strings.TrimPrefix(cleaned, `/`)
}

// JoinRel 拼接父级相对路径与名称（父级为空时即名称）。
func JoinRel(parent, name string) string {
	parent = CleanRel(parent)
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, `/`))
	name = strings.TrimSuffix(path.Clean(`/`+name), `/`)
	name = strings.TrimPrefix(name, `/`)
	if strings.Compare(parent, ``) == 0 {
		return name
	}
	if strings.Compare(name, ``) == 0 {
		return parent
	}
	return parent + `/` + name
}

// ParentRel 上级相对路径（根目录的上级仍为空）。
func ParentRel(sub string) string {
	sub = CleanRel(sub)
	if strings.Compare(sub, ``) == 0 {
		return ``
	}
	idx := strings.LastIndex(sub, `/`)
	if idx < 0 {
		return ``
	}
	return sub[:idx]
}

// BaseName 取路径的最后一段（根目录返回根目录名；形态保持）。
func BaseName(sub string) string {
	sub = NormalizePath(sub)
	if strings.Compare(sub, ``) == 0 || strings.Compare(sub, `/`) == 0 {
		return `/`
	}
	return path.Base(sub)
}

// 形态保持的路径工具：文件管理支持多个白名单根目录，主根内的路径用相对
// 形态（与历史行为一致），附加白名单目录（如商店应用持久化目录）内的路径
// 用绝对形态透传。以下函数与 CleanRel / JoinRel / ParentRel 一一对应，
// 区别在于绝对路径原样保留而不是剥掉前缀。

// IsAbsPath 子路径是否为绝对形态（以 / 开头；反斜杠已归一）。
func IsAbsPath(sub string) bool {
	sub = strings.TrimSpace(strings.ReplaceAll(sub, `\`, `/`))
	return strings.HasPrefix(sub, `/`)
}

// NormalizePath 规范化子路径并保留形态：绝对路径 Clean 后原样返回
// （保留 / 前缀），相对路径走 CleanRel（去掉前导 / 与末尾 /）。
func NormalizePath(sub string) string {
	sub = strings.TrimSpace(strings.ReplaceAll(sub, `\`, `/`))
	if strings.HasPrefix(sub, `/`) {
		cleaned := path.Clean(sub)
		if strings.Compare(cleaned, `/`) == 0 {
			return `/`
		}
		return cleaned
	}
	return CleanRel(sub)
}

// JoinPath 形态保持的拼接：parent 为绝对形态时结果保持绝对，否则同 JoinRel。
func JoinPath(parent, name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, `/`))
	name = strings.TrimSuffix(path.Clean(`/`+name), `/`)
	name = strings.TrimPrefix(name, `/`)
	if strings.Compare(name, ``) == 0 {
		return NormalizePath(parent)
	}
	if IsAbsPath(parent) {
		return path.Clean(NormalizePath(parent) + `/` + name)
	}
	return JoinRel(parent, name)
}

// ParentPath 形态保持的上级路径（根的上级仍为自身；绝对形态用 path.Dir）。
func ParentPath(sub string) string {
	sub = NormalizePath(sub)
	if !IsAbsPath(sub) {
		return ParentRel(sub)
	}
	if strings.Compare(sub, `/`) == 0 {
		return `/`
	}
	parent := path.Dir(sub)
	if strings.Compare(parent, `.`) == 0 {
		return `/`
	}
	return parent
}

// SafeJoin 把相对子路径拼到 root 之下，越界（../ 逃逸）时返回错误。
//
// root 为「文件管理根目录」：默认是安装目录下的 data/store（应用商店安装
// 持久化目录），不再默认暴露面板配置、证书、数据库等运行期数据；如需查看
// 其他目录可经 GOPANEL_FILE_MANAGER_ROOT 或 [filemanager] root 指定。根目录
// 在归一化时绝不会被置空："/" 仍是 "/"，Windows 盘符根 "C:/" 仍可正常拼接。
//
// 使用 POSIX path 语义处理再交给 filepath，保证容器（Linux）与
// 开发机（可能为 Windows）行为一致。
func SafeJoin(root, sub string) (string, error) {
	root = NormalizeRoot(root)
	if strings.Compare(root, ``) == 0 {
		return ``, fmt.Errorf(`文件管理根目录未配置`)
	}
	cleanSub := CleanRel(sub)
	if strings.Compare(cleanSub, ``) == 0 {
		return filepath.FromSlash(root), nil
	}
	target := path.Clean(root + `/` + cleanSub)
	prefix := root + `/`
	if strings.Compare(root, `/`) == 0 {
		prefix = `/`
	}
	if strings.Compare(target, root) != 0 && !strings.HasPrefix(target, prefix) {
		return ``, fmt.Errorf(`非法路径: 不允许访问根目录之外`)
	}
	return filepath.FromSlash(target), nil
}

// NormalizeRoot 归一化根目录：统一正斜杠并去掉末尾斜杠；
// 但当去掉后为空（即 "/" 本身）时保留根斜杠，避免根目录被误判为未配置。
func NormalizeRoot(root string) string {
	root = strings.ReplaceAll(root, `\`, `/`)
	trimmed := strings.TrimRight(root, `/`)
	if strings.Compare(trimmed, ``) == 0 {
		return `/`
	}
	return trimmed
}
