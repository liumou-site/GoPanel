// guard.go 文件管理写保护与符号链接边界。
//
// 两层约束（对应「面板配置只能 shell 改」的安全定位）：
//  1. 符号链接二次校验：SafeJoin 只做词法越界拦截，根目录内的符号链接可能
//     把真实路径引到边界外 —— 目标真实路径（EvalSymlinks）仍须落在根目录内；
//  2. 受保护配置文件：面板主配置文件（config.toml，含 [terminal] 终端白名单）
//     不允许经文件管理修改 / 删除 / 重命名 / 上传覆盖 / 解压替换，只能在
//     宿主机 shell 中编辑；整目录删除 / 重命名 / 递归 chmod 连带配置文件时同样拦截。
package file

import (
	"fmt"
	"path/filepath"
	"strings"
)

// protectedConfig 受保护的面板配置文件（启动时经 ProtectFile 注入一次）。
var protectedConfig struct {
	abs      string // 规范化绝对路径（未解析符号链接）
	resolved string // EvalSymlinks 后的真实路径（文件不存在时为空）
}

// ProtectFile 声明受保护的配置文件（启动时调用一次；空串表示无保护目标）。
func ProtectFile(abs string) {
	abs = strings.TrimSpace(abs)
	if abs == `` {
		protectedConfig.abs = ``
		protectedConfig.resolved = ``
		return
	}
	abs = filepath.Clean(abs)
	if !filepath.IsAbs(abs) {
		if real, err := filepath.Abs(abs); err == nil {
			abs = real
		}
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		resolved = ``
	}
	protectedConfig.abs = abs
	protectedConfig.resolved = resolved
}

// ResolveForWrite 写操作路径解析：在 Resolve 之上追加配置文件写保护校验。
func (s *Service) ResolveForWrite(rel string) (string, error) {
	abs, err := s.Resolve(rel)
	if err != nil {
		return ``, err
	}
	if err := checkProtectedWrite(abs); err != nil {
		return ``, err
	}
	return abs, nil
}

// checkProtectedWrite 写目标保护校验：目标是配置文件本身，或配置文件位于
// 目标子树内（删除 / 重命名 / 移动 / 递归 chmod 整个目录会连带配置文件）。
func checkProtectedWrite(abs string) error {
	if isProtectedPath(abs) || isProtectedInside(abs) {
		return protectedHint()
	}
	return nil
}

// protectedWriteReason 写目标命中保护时返回原因文本（空串 = 放行），
// 供批量操作逐条收集失败原因的接口使用。
func protectedWriteReason(abs string) string {
	if err := checkProtectedWrite(abs); err != nil {
		return err.Error()
	}
	return ``
}

// protectedHint 写保护拒绝提示。
func protectedHint() error {
	target := protectedConfig.abs
	if target == `` {
		target = `面板配置文件`
	}
	return fmt.Errorf(`%s 受面板保护，不允许经文件管理修改；请登录宿主机 shell 编辑该配置文件`, target)
}

// isProtectedPath 判断 abs 是否指向受保护配置文件（含经符号链接指向的情形）。
func isProtectedPath(abs string) bool {
	if protectedConfig.abs == `` {
		return false
	}
	clean := filepath.Clean(abs)
	if samePath(clean, protectedConfig.abs) {
		return true
	}
	resolved, err := evalExisting(clean)
	if err != nil || resolved == `` {
		return false
	}
	return samePath(resolved, protectedConfig.abs) || samePath(resolved, protectedConfig.resolved)
}

// isProtectedInside 判断受保护配置文件是否位于 abs 子树内。
func isProtectedInside(abs string) bool {
	if protectedConfig.abs == `` {
		return false
	}
	base := protectedConfig.resolved
	if base == `` {
		base = protectedConfig.abs
	}
	resolved, err := evalExisting(filepath.Clean(abs))
	if err != nil || resolved == `` {
		resolved = filepath.Clean(abs)
	}
	if samePath(resolved, base) {
		return true
	}
	return strings.HasPrefix(base, resolved+string(filepath.Separator))
}

// lexicallyWithin 词法前缀检查：abs 是否落在 root 之内（含等于 root）。
// 不解析符号链接，供多白名单目录的快速归属判断。
func lexicallyWithin(root, abs string) bool {
	base := filepath.Clean(root)
	target := filepath.Clean(abs)
	if samePath(target, base) {
		return true
	}
	prefix := base + string(filepath.Separator)
	if base == string(filepath.Separator) {
		prefix = string(filepath.Separator)
	}
	return strings.HasPrefix(target, prefix)
}

// withinRoot 符号链接边界二次校验：目标真实路径必须仍落在根目录内。
// root 与目标分别解析符号链接后比较前缀，两侧口径一致。
func withinRoot(root, abs string) (string, error) {
	rootResolved, err := filepath.EvalSymlinks(root)
	if err != nil || rootResolved == `` {
		rootResolved = root
	}
	resolved, err := evalExisting(abs)
	if err != nil || resolved == `` {
		// 目标链路无法解析（断链 / 卷异常）时按词法结果放行，SafeJoin 已兜底
		return abs, nil
	}
	if samePath(resolved, rootResolved) {
		return abs, nil
	}
	prefix := rootResolved + string(filepath.Separator)
	if rootResolved == string(filepath.Separator) {
		prefix = string(filepath.Separator)
	}
	if strings.HasPrefix(resolved, prefix) {
		return abs, nil
	}
	return ``, fmt.Errorf(`非法路径: 不允许访问根目录之外`)
}

// evalExisting 解析路径中「已存在部分」的真实路径（不存在的尾段原样拼接）。
// 用于目标尚不存在（新建 / 上传）时穿透其父目录链上的符号链接。
func evalExisting(abs string) (string, error) {
	path := abs
	suffix := ``
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			if suffix == `` {
				return resolved, nil
			}
			return filepath.Join(resolved, suffix), nil
		}
		parent := filepath.Dir(path)
		if parent == path {
			return ``, err
		}
		suffix = filepath.Join(filepath.Base(path), suffix)
		path = parent
	}
}

// samePath 规范化后比较两个路径是否相同（大小写敏感，面向 Linux 生产环境）。
func samePath(a, b string) bool {
	if a == `` || b == `` {
		return false
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
