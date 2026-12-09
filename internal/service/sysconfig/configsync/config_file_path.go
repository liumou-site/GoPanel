// config_file_path.go 配置文件编辑的路径安全与语法校验辅助：
// 生效目录解析、穿越防护、原子写、nginx/caddy 校验命令执行。
package configsync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	servicemgr "cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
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
// 防护（词法逃逸 + 符号链接逃逸）统一收口在 pathguard，本函数只负责
// 「绝对形态归一 + 逐个白名单目录试解」这两件业务相关的事。
func safePathInDirs(dirs []string, target string) (string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(target))
	if strings.Compare(cleaned, ``) == 0 || strings.Compare(cleaned, `.`) == 0 {
		return ``, fmt.Errorf(`%w: 路径为空`, ErrInvalidPath)
	}
	for _, dir := range dirs {
		if strings.Compare(filepath.Clean(dir), `.`) == 0 || !filepath.IsAbs(dir) {
			return ``, fmt.Errorf(`%w: 配置目录 %q 不是绝对路径`, ErrInvalidPath, dir)
		}
		// 相对路径按白名单目录解释；绝对路径须换算成相对白名单目录的子路径
		sub := cleaned
		if filepath.IsAbs(cleaned) {
			rel, relErr := filepath.Rel(dir, cleaned)
			if relErr != nil {
				continue
			}
			sub = rel
		}
		if abs, err := pathguard.ResolveParent(dir, sub); err == nil {
			return abs, nil
		}
	}
	return ``, fmt.Errorf(`%w: %s 不在配置目录白名单内`, ErrInvalidPath, target)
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
	if strings.Compare(binary, ``) == 0 {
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
		if strings.Compare(main, ``) != 0 {
			// -c 校验主配置树（编辑的片段被 include 时一并校验）
			args = []string{binary, `-t`, `-c`, main, `-p`, `/`}
		} else {
			// 主配置不存在（纯片段目录）：按编译默认路径自检
			args = []string{binary, `-t`}
		}
	} else {
		if strings.Compare(main, ``) == 0 {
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
	if strings.Compare(out, ``) == 0 {
		out = res.Err.Error()
	}
	return true, false, out
}

// configBinaryFor 查找服务对应的校验二进制（本机路径；找不到返回空）。
// 候选复用 servicemgr 服务清单的 Binaries 定义，保证与服务管理一致。
func configBinaryFor(kind string) string {
	var candidates []string
	for _, entry := range servicemgr.Catalog() {
		if strings.EqualFold(entry.Name, kind) {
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
