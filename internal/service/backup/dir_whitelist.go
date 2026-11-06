// dir_whitelist.go 目录备份的白名单根：只允许打包白名单内的宿主机目录。
//
// 白名单 = 面板工作目录 + 常见数据目录（/opt /srv /var/www /home）中实际
// 存在者。校验对入参做 Abs + EvalSymlinks 后的前缀判断，杜绝符号链接
// 与 .. 逃逸出白名单。
package backup

import (
	"os"
	"path/filepath"
	"strings"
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
		if resolved == rootResolved || strings.HasPrefix(resolved, rootResolved+string(filepath.Separator)) {
			return resolved, nil
		}
	}
	return ``, ErrPathNotAllowed
}
