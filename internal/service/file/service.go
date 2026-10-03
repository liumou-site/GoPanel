// Package file 文件管理器业务服务层。
//
// 分层约定（见 internal/service/doc.go）：
//   - 本层不含 HTTP 语义，不 import gin；
//   - 路径越界、大小限制、格式校验等业务规则全部在此收口；
//   - 服务可独立单测（根目录经 GOPANEL_FILE_MANAGER_ROOT 隔离）。
//
// 与 docker 域的边界：docker 编排目录浏览（service/docker/compose_dir.go）
// 面向「单个编排项目目录」，本包面向「服务器文件系统」；编排页跳转文件管理时
// 用 Locate 把编排目录反向翻译为「相对文件管理根目录」的路径。
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou.site/GoPanel/internal/model/file"
)

// Service 文件管理服务（无状态，可安全共享）。
type Service struct{}

// Svc 共享服务实例（handler 默认使用）。
var Svc = &Service{}

// New 创建文件管理服务。
func New() *Service { return &Service{} }

// 文本文件读取的默认上限（1MB）：超过则截断，避免把大文件读进内存。
const defaultTextMaxBytes = 1 << 20

// Resolve 把相对子路径解析为绝对路径，并保证不越出文件管理根目录。
//
// 词法越界（../ 逃逸）由 SafeJoin 拦截；根目录内的符号链接把真实路径引到
// 边界外的情形由 withinRoot 做二次校验（EvalSymlinks 后比较前缀）。
func (s *Service) Resolve(sub string) (string, error) {
	root := Root()
	if root == `` {
		return ``, fmt.Errorf(`文件管理根目录不可用`)
	}
	abs, err := filedata.SafeJoin(filepath.ToSlash(root), sub)
	if err != nil {
		return ``, err
	}
	return withinRoot(root, abs)
}

// Info 返回文件管理根目录信息（供前端展示边界与可用性）。
func (s *Service) Info() (map[string]any, error) {
	root := Root()
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf(`文件管理根目录不可访问: %v`, err)
	}
	return map[string]any{
		"root":     root,
		"name":     info.Name(),
		"readonly": !writable(root),
	}, nil
}

// Locate 把任意绝对路径反向翻译为「相对文件管理根目录」的子路径。
//
// 用于 Docker 编排管理页跳转到文件管理并定位到编排目录：
// 路径不在根目录之下时返回错误，前端据此提示「该目录不在文件管理范围内」。
func (s *Service) Locate(abs string) (string, error) {
	abs = strings.TrimSpace(abs)
	if abs == `` {
		return ``, fmt.Errorf(`路径不能为空`)
	}
	root := filedata.NormalizeRoot(filepath.ToSlash(Root()))
	target := filepath.ToSlash(abs)
	if !filepath.IsAbs(filepath.FromSlash(target)) {
		target = filepath.ToSlash(absOf(target))
	}
	// path.Clean 已归一化尾斜杠："/etc/" → "/etc"，且 "/" 不会被置空
	target = filepath.ToSlash(filepath.Clean(filepath.FromSlash(target)))
	if target == root {
		return ``, nil
	}
	prefix := root + `/`
	if root == `/` {
		prefix = `/`
	}
	if !strings.HasPrefix(target, prefix) {
		return ``, fmt.Errorf(`该目录不在文件管理范围内`)
	}
	return strings.TrimPrefix(target, prefix), nil
}

// writable 判断当前用户对路径是否有写权限（不存在或不可写返回 false）。
func writable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	probe, err := os.CreateTemp(path, `.gopanel-w-*`)
	if err != nil {
		return false
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return true
}

// isTextFile 判断是否可按文本在线编辑：按扩展名白名单 + 无 NUL 字节探测。
func isTextFile(path string, size int64) bool {
	if size > defaultTextMaxBytes*8 {
		return false
	}
	ext := strings.ToLower(filepath.Ext(path))
	if _, ok := textExtensions[ext]; ok {
		return true
	}
	if _, ok := binaryExtensions[ext]; ok {
		return false
	}
	return !hasBinaryContent(path)
}

// textExtensions 可编辑文本扩展名白名单。
var textExtensions = map[string]struct{}{
	`.txt`: {}, `.log`: {}, `.md`: {}, `.json`: {}, `.yaml`: {}, `.yml`: {},
	`.toml`: {}, `.ini`: {}, `.conf`: {}, `.cfg`: {}, `.env`: {}, `.csv`: {},
	`.xml`: {}, `.html`: {}, `.htm`: {}, `.css`: {}, `.js`: {}, `.ts`: {},
	`.go`: {}, `.py`: {}, `.sh`: {}, `.bash`: {}, `.sql`: {}, `.properties`: {},
	`.lock`: {}, `.gitignore`: {}, `.dockerfile`: {}, `.service`: {}, `.rules`: {},
}

// binaryExtensions 明确不可编辑的二进制扩展名（快速短路，避免读文件内容）。
var binaryExtensions = map[string]struct{}{
	`.png`: {}, `.jpg`: {}, `.jpeg`: {}, `.gif`: {}, `.webp`: {}, `.ico`: {},
	`.zip`: {}, `.gz`: {}, `.bz2`: {}, `.xz`: {}, `.tar`: {}, `.7z`: {}, `.rar`: {},
	`.mp3`: {}, `.mp4`: {}, `.avi`: {}, `.mkv`: {}, `.wav`: {}, `.flac`: {},
	`.pdf`: {}, `.so`: {}, `.dylib`: {}, `.dll`: {}, `.exe`: {}, `.bin`: {},
	`.woff`: {}, `.woff2`: {}, `.ttf`: {}, `.otf`: {}, `.eot`: {}, `.db`: {},
	`.sqlite`: {}, `.sqlite3`: {}, `.jar`: {}, `.war`: {}, `.class`: {}, `.pyc`: {},
}

// hasBinaryContent 读取文件头部，检测是否存在 NUL 字节（二进制文件特征）。
func hasBinaryContent(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 4096)
	n, err := f.Read(buf)
	if n <= 0 {
		_ = err
		return false
	}
	for i := 0; i < n; i++ {
		if buf[i] == 0 {
			return true
		}
	}
	return false
}

// isArchiveFile 是否受支持的压缩包（按扩展名，兼容 .tar.gz 双段后缀）。
func isArchiveFile(name string) bool {
	lower := strings.ToLower(name)
	for _, suffix := range []string{`.zip`, `.tar`, `.tar.gz`, `.tgz`, `.tar.bz2`, `.tar.xz`} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// entryOf 组装目录项（含类型/权限/可编辑判定）。
func entryOf(parent, name string, info os.FileInfo) filedata.Entry {
	rel := filedata.JoinRel(parent, name)
	mode := info.Mode()
	return filedata.Entry{
		Name:       name,
		Path:       rel,
		Kind:       filedata.KindOf(info),
		Size:       sizeOf(info),
		Mode:       mode.String(),
		ModeOctal:  octalMode(mode),
		ModTime:    info.ModTime(),
		IsSymlink:  mode&os.ModeSymlink != 0,
		IsReadonly: mode.Perm()&0o222 == 0,
		IsText:     !info.IsDir() && isTextFile(info.Name(), info.Size()),
		IsArchive:  !info.IsDir() && isArchiveFile(name),
	}
}

// sizeOf 目录不计入统计（避免把目录 inode 大小当内容大小展示）。
func sizeOf(info os.FileInfo) int64 {
	if info.IsDir() {
		return 0
	}
	return info.Size()
}

// octalMode 权限串转八进制文本（如 644）。
func octalMode(mode os.FileMode) string {
	return fmt.Sprintf(`%03o`, mode.Perm())
}
