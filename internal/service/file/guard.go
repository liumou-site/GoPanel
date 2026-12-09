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

	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
)

// protectedConfig 受保护的面板配置文件（启动时经 ProtectFile 注入一次）。
var protectedConfig struct {
	abs      string // 规范化绝对路径（未解析符号链接）
	resolved string // EvalSymlinks 后的真实路径（文件不存在时为空）
}

// ProtectFile 声明受保护的配置文件（启动时调用一次；空串表示无保护目标）。
func ProtectFile(abs string) {
	abs = strings.TrimSpace(abs)
	if strings.Compare(abs, ``) == 0 {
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
	if strings.Compare(target, ``) == 0 {
		target = `面板配置文件`
	}
	return fmt.Errorf(`%s 受面板保护，不允许经文件管理修改；请登录宿主机 shell 编辑该配置文件`, target)
}

// isProtectedPath 判断 abs 是否指向受保护配置文件（含经符号链接指向的情形）。
func isProtectedPath(abs string) bool {
	if strings.Compare(protectedConfig.abs, ``) == 0 {
		return false
	}
	clean := filepath.Clean(abs)
	if samePath(clean, protectedConfig.abs) {
		return true
	}
	resolved, err := evalExisting(clean)
	if err != nil || strings.Compare(resolved, ``) == 0 {
		return false
	}
	return samePath(resolved, protectedConfig.abs) || samePath(resolved, protectedConfig.resolved)
}

// isProtectedInside 判断受保护配置文件是否位于 abs 子树内。
func isProtectedInside(abs string) bool {
	if strings.Compare(protectedConfig.abs, ``) == 0 {
		return false
	}
	base := protectedConfig.resolved
	if strings.Compare(base, ``) == 0 {
		base = protectedConfig.abs
	}
	resolved, err := evalExisting(filepath.Clean(abs))
	if err != nil || strings.Compare(resolved, ``) == 0 {
		resolved = filepath.Clean(abs)
	}
	if samePath(resolved, base) {
		return true
	}
	return strings.HasPrefix(base, resolved+string(filepath.Separator))
}

// lexicallyWithin 词法前缀检查：abs 是否落在 root 之内（含等于 root）。
// 不解析符号链接，供多白名单目录的快速归属判断；越界判定统一收口在 pathguard。
func lexicallyWithin(root, abs string) bool {
	if !filepath.IsAbs(abs) {
		return false
	}
	sub, err := filepath.Rel(filepath.Clean(root), filepath.Clean(abs))
	if err != nil {
		return false
	}
	return strings.Compare(sub, `..`) != 0 && !strings.HasPrefix(sub, `..`+string(filepath.Separator))
}

// withinRoot 符号链接边界二次校验：目标真实路径必须仍落在根目录内。
// abs 已是绝对路径，故向 pathguard 传相对形态（避免二次拼接白名单根）。
func withinRoot(root, abs string) (string, error) {
	if _, err := pathguard.ResolveExisting(root, relTo(root, abs)); err != nil {
		return ``, err
	}
	return abs, nil
}

// relTo 把绝对路径换算为相对 root 的形态（root 之外时原样返回，交由围栏拒绝）。
func relTo(root, abs string) string {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(abs))
	if err != nil {
		return abs
	}
	return filepath.ToSlash(rel)
}

// evalExisting 解析路径中「已存在部分」的真实路径（不存在的尾段原样拼接）。
func evalExisting(abs string) (string, error) {
	return pathguard.ResolveReal(abs)
}

// samePath 规范化后比较两个路径是否相同（大小写敏感，面向 Linux 生产环境）。
func samePath(a, b string) bool {
	if strings.Compare(a, ``) == 0 || strings.Compare(b, ``) == 0 {
		return false
	}
	return strings.Compare(filepath.Clean(a), filepath.Clean(b)) == 0
}
