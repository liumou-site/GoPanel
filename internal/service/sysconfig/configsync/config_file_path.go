// config_file_path.go 配置文件编辑的路径安全与语法校验辅助：
// 生效目录解析、穿越防护、原子写、nginx/caddy 校验命令执行。
package configsync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou.site/GoPanel/internal/service/gcsexec"
	servicemgr "cnb.cool/liumou.site/GoPanel/internal/service/servicemgr"
)

// safeConfigPath 校验目标路径必须位于服务生效配置目录内，返回清洗后的绝对路径。
func safeConfigPath(kind, target string) (string, error) {
	dir, err := configDirFor(kind)
	if err != nil {
		return ``, err
	}
	return safePathInDirs([]string{dir}, target)
}

// safePathInDirs 校验目标路径必须落在目录白名单之一内，返回清洗后的绝对路径。
// 防护：相对路径归一、目录逃逸拒绝、已存在文件的符号链接真实路径复核。
func safePathInDirs(dirs []string, target string) (string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(target))
	if cleaned == `` || cleaned == `.` {
		return ``, fmt.Errorf(`%w: 路径为空`, ErrInvalidPath)
	}
	for _, dir := range dirs {
		if filepath.Clean(dir) == `.` || !filepath.IsAbs(dir) {
			return ``, fmt.Errorf(`%w: 配置目录 %q 不是绝对路径`, ErrInvalidPath, dir)
		}
		// 相对路径按首个白名单目录解析
		if !filepath.IsAbs(cleaned) {
			cleaned = filepath.Join(dir, cleaned)
		}
		// 逻辑路径校验：不允许 .. 逃逸出配置目录
		rel, relErr := filepath.Rel(dir, cleaned)
		if relErr == nil && rel != `..` && !strings.HasPrefix(rel, `..`+string(filepath.Separator)) {
			// 物理路径校验：目录或文件本身是符号链接时，按真实路径复核
			base := evalIfExist(dir)
			resolved := evalIfExist(cleaned)
			relResolved, relResolvedErr := filepath.Rel(base, resolved)
			if relResolvedErr == nil && relResolved != `..` && !strings.HasPrefix(relResolved, `..`+string(filepath.Separator)) {
				return cleaned, nil
			}
		}
	}
	return ``, fmt.Errorf(`%w: %s 不在配置目录白名单内`, ErrInvalidPath, target)
}

// evalIfExist 对存在的路径做符号链接解析（不存在时原样返回）
func evalIfExist(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	// 目标文件尚不存在时解析其父目录（新建文件场景）
	parent := filepath.Dir(path)
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(resolved, filepath.Base(path))
	}
	return path
}

// atomicWriteFile 原子写文件（临时文件 + rename）
func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	tmp := path + `.gopanel-tmp`
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// validateConfigFile 对编辑目标所属的配置树做语法校验。
// 返回（是否执行了校验, 是否通过, 命令输出）。二进制或主配置不存在时 ran=false。
func validateConfigFile(kind, editedPath string) (ran, passed bool, output string) {
	dir, err := configDirFor(kind)
	if err != nil {
		return false, false, err.Error()
	}
	return validateConfigFileIn(kind, []string{dir}, editedPath)
}

// validateConfigFileIn 对编辑目标所属的配置树做语法校验（目录白名单版本）。
// 主配置在白名单目录（含子目录）中查找；找不到时 nginx 按编译默认路径自检、
// caddy 跳过校验（容器目标的片段目录常见形态）。
func validateConfigFileIn(kind string, dirs []string, editedPath string) (ran, passed bool, output string) {
	binary := configBinaryFor(kind)
	if binary == `` {
		return false, true, `未找到可用的校验命令，已跳过语法校验`
	}
	var main string
	for _, dir := range dirs {
		candidate := filepath.Join(dir, mainConfigName(kind))
		if _, err := os.Stat(candidate); err == nil {
			main = candidate
			break
		}
	}
	var args []string
	if isNginxKind(kind) {
		if main != `` {
			// -c 校验主配置树（编辑的片段被 include 时一并校验）
			args = []string{binary, `-t`, `-c`, main, `-p`, `/`}
		} else {
			// 主配置不存在（纯片段目录）：按编译默认路径自检
			args = []string{binary, `-t`}
		}
	} else {
		if main == `` {
			return false, true, `未找到 Caddyfile 主配置，已跳过语法校验`
		}
		args = []string{binary, `validate`, `--config`, main, `--adapter`, `caddyfile`}
	}
	_ = editedPath
	res := runHostCmd(validateTimeout, args[0], args[1:]...)
	if res.ExitCode == 0 && res.Err == nil {
		return true, true, ``
	}
	out := strings.TrimSpace(res.Output)
	if out == `` {
		out = res.Err.Error()
	}
	return true, false, out
}

// configBinaryFor 查找服务对应的校验二进制（本机路径；找不到返回空）。
// 候选复用 servicemgr 服务清单的 Binaries 定义，保证与服务管理一致。
func configBinaryFor(kind string) string {
	var candidates []string
	for _, entry := range servicemgr.Catalog() {
		if entry.Name == kind {
			candidates = entry.Binaries
			break
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ``
}

// runHostCmd 在目标环境执行校验命令（二进制宿主机安装：直接执行）
func runHostCmd(timeout int, name string, args ...string) gcsexec.Result {
	return gcsexec.Run(timeout, name, args...)
}
