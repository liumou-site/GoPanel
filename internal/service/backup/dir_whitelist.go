// dir_whitelist.go 目录备份的白名单根：只允许打包白名单内的宿主机目录。
//
// 白名单 = 面板工作目录 + 常见数据目录（/opt /srv /var/www /home）中实际
// 存在者。校验对入参做 Abs + EvalSymlinks 后的前缀判断，杜绝符号链接
// 与 .. 逃逸出白名单。
//
// 两个入口：备份侧 validateDirTarget（目标必须已存在）与还原侧
// validateDirRestoreTarget（允许目标已不存在，但仍在白名单内）。
// 还原侧的路径来源是**备份包内的清单**，属于不可信输入，必须校验。
package backup

import (
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
)

// extraDirRoots 面板目录之外允许备份的根（存在才生效）。
var extraDirRoots = []string{`/opt`, `/srv`, `/var/www`, `/home`}

// dirBackupRoots 返回当前生效的白名单根（去重、含面板工作目录）。
func dirBackupRoots() []string {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = `data`
	}
	roots := []string{cwd}
	for _, root := range extraDirRoots {
		if info, statErr := os.Stat(root); statErr == nil && info.IsDir() {
			roots = append(roots, root)
		}
	}
	return roots
}

// validateDirTarget 校验目录备份目标：必须真实存在、在白名单根内。
// 返回规范化后的绝对路径。
func validateDirTarget(raw string) (string, error) {
	abs, err := filepath.Abs(strings.TrimSpace(raw))
	if err != nil {
		return ``, ErrPathNotAllowed
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return ``, ErrPathNotAllowed
		}
		return ``, ErrPathNotAllowed
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return ``, ErrPathNotAllowed
	}
	for _, root := range dirBackupRoots() {
		rootResolved, rootErr := filepath.EvalSymlinks(root)
		if rootErr != nil {
			continue
		}
		if strings.Compare(resolved, rootResolved) == 0 || strings.HasPrefix(resolved, rootResolved+string(filepath.Separator)) {
			return resolved, nil
		}
	}
	return ``, ErrPathNotAllowed
}

// validateDirRestoreTarget 校验目录还原目标：必须落在白名单根内。
//
// 与 validateDirTarget 的区别是**不要求目录当前存在**：还原时原目录可能已被
// 删掉，路径本身仍要合法。判定走 pathguard.ResolveParent —— 词法越界 +
// 父链符号链接复核，比前缀比较严格。
func validateDirRestoreTarget(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.Compare(trimmed, ``) == 0 {
		return ``, ErrPathNotAllowed
	}
	// 还原清单属于不可信输入：只接受绝对路径，避免 `../../etc` 经 Abs 后
	// 逃到白名单根之外（/home 等大根目录尤其容易被相对路径穿透）。
	if !filepath.IsAbs(trimmed) {
		return ``, ErrPathNotAllowed
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil || strings.Compare(abs, string(filepath.Separator)) == 0 {
		return ``, ErrPathNotAllowed
	}
	for _, root := range dirBackupRoots() {
		if resolved, openErr := pathguard.ResolveParent(root, abs); openErr == nil {
			return resolved, nil
		}
	}
	return ``, ErrPathNotAllowed
}
