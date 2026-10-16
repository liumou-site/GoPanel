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
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	filedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/file"
)

// Service 文件管理服务（无状态，可安全共享）。
type Service struct{}

// Svc 共享服务实例（handler 默认使用）。
var Svc = &Service{}

// New 创建文件管理服务。
func New() *Service { return &Service{} }

// 文本文件读取的默认上限（1MB）：超过则截断，避免把大文件读进内存。
const defaultTextMaxBytes = 1 << 20

// Resolve 把子路径解析为绝对路径，并保证不越出白名单边界。
//
// 相对路径相对主根解释（与历史行为一致）；绝对路径（附加白名单目录形态）
// 必须落在主根或任一附加白名单目录之内。词法越界（../ 逃逸）由 SafeJoin /
// 前缀检查拦截；符号链接把真实路径引到边界外的情形由 withinRoot 做二次
// 校验（EvalSymlinks 后比较前缀）。
func (s *Service) Resolve(sub string) (string, error) {
	root := Root()
	if root == `` {
		return ``, fmt.Errorf(`文件管理根目录不可用`)
	}
	if filedata.IsAbsPath(sub) {
		return resolveWithinRoots(filedata.NormalizePath(sub), Roots())
	}
	abs, err := filedata.SafeJoin(filepath.ToSlash(root), sub)
	if err != nil {
		return ``, err
	}
	return withinRoot(root, abs)
}

// resolveWithinRoots 校验绝对路径落在任一白名单目录内并做符号链接二次校验。
func resolveWithinRoots(abs string, roots []string) (string, error) {
	for _, root := range roots {
		if lexicallyWithin(root, abs) {
			return withinRoot(root, abs)
		}
	}
	return ``, fmt.Errorf(`非法路径: 不允许访问白名单目录之外`)
}

// Info 返回文件管理边界信息（供前端展示与多白名单目录切换）。
// roots 为主根与全部附加白名单目录（前端路径栏首项下拉数据源）。
func (s *Service) Info() (map[string]any, error) {
	root := Root()
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf(`文件管理根目录不可访问: %v`, err)
	}
	roots := make([]map[string]string, 0, 2)
	for _, r := range Roots() {
		entry := map[string]string{"path": r, "name": filepath.Base(r)}
		if st, statErr := os.Stat(r); statErr == nil {
			entry["name"] = st.Name()
		}
		roots = append(roots, entry)
	}
	return map[string]any{
		"root":     root,
		"name":     info.Name(),
		"readonly": !writable(root),
		"roots":    roots,
	}, nil
}

// Locate 把任意绝对路径反向翻译为文件管理可接受的子路径。
//
// 主根内的路径返回相对形态（历史行为）；附加白名单目录内的路径返回绝对
// 形态（Resolve 支持绝对路径，前端透传即可）。用于应用市场 / Docker 编排
// 管理页跳转到文件管理并定位目录：路径不在任何白名单目录之下时返回错误，
// 前端据此提示「该目录不在文件管理范围内」。
func (s *Service) Locate(abs string) (string, error) {
	abs = strings.TrimSpace(abs)
	if abs == `` {
		return ``, fmt.Errorf(`路径不能为空`)
	}
	// 主根内 → 相对路径；附加白名单目录内 → 绝对路径透传
	target := filepath.ToSlash(abs)
	if !filepath.IsAbs(filepath.FromSlash(target)) {
		target = filepath.ToSlash(absOf(target))
	}
	// path.Clean 已归一化尾斜杠："/etc/" → "/etc"，且 "/" 不会被置空
	target = filepath.ToSlash(filepath.Clean(filepath.FromSlash(target)))
	for _, r := range Roots() {
		root := filedata.NormalizeRoot(r)
		prefix := root + `/`
		if root == `/` {
			prefix = `/`
		}
		if target == root {
			// 主根本身返回空串（相对语义的根）；附加根返回绝对路径
			if r == Root() {
				return ``, nil
			}
			return target, nil
		}
		if strings.HasPrefix(target, prefix) {
			if r == Root() {
				return strings.TrimPrefix(target, prefix), nil
			}
			return target, nil
		}
	}
	return ``, fmt.Errorf(`该目录不在文件管理范围内`)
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
//
// 读不到内容时的取向是**保守判为二进制**：本函数的返回值直接决定文件能否在
// 面板里编辑，而「读失败」与「确实是文本」必须区分——把读不出内容的文件当成
// 可编辑文本，用户保存时会用编辑器里的内容把原文件覆盖掉（权限不足的系统
// 文件、设备异常、被截断的特殊文件都属于这一类）。
// 唯一例外是空文件（读到 0 字节且 err 为 nil / io.EOF）：内容本来就为空，可编辑。
func hasBinaryContent(path string) bool {
	// #nosec G304 -- 路径已经过 Resolve 白名单校验
	f, err := os.Open(path)
	if err != nil {
		logger.Warn(`文件可编辑性探测失败：无法打开文件，按二进制处理`,
			zap.String(`path`, path), zap.Error(err))
		return true
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 4096)
	n, err := f.Read(buf)
	if n <= 0 {
		if err == nil || errors.Is(err, io.EOF) {
			return false // 空文件：无内容，可编辑
		}
		logger.Warn(`文件可编辑性探测失败：无法读取文件内容，按二进制处理`,
			zap.String(`path`, path), zap.Error(err))
		return true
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
	rel := filedata.JoinPath(parent, name)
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
