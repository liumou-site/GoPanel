// Package pathguard 统一路径围栏（path traversal 管控的唯一收口）。
//
// 设计目标：把「哪些目录允许读、哪些允许写」从散落在各业务包的
// filepath.Join + os.ReadFile 收敛成一个显式白名单，越界一律返回错误，
// 不依赖调用方自觉。
//
// 两类白名单：
//   - 默认固定目录（DefaultDirs）：面板自身的配置目录、数据目录、
//     托管中间件配置目录、系统配置目录等。安装位置由启动时注入，
//     未注入时按可执行文件位置推导，因此对安装路径不敏感。
//   - 可配置目录（Configure）：config.toml [pathguard] 段 / 环境变量
//     GOPANEL_PATHGUARD_DIRS 追加，用于放开自定义站点目录等场景。
//
// 两条使用路径：
//   - Dir(name)：受控目录名 → 绝对路径。写入的都是字面量常量，天然无注入面；
//   - Open(root, sub)：root 下的相对子路径 → 校验过的绝对路径，
//     专治「拼出来的路径可能带着 ../ 逃逸」。
//
// 词法越界（../ 逃逸）之外，符号链接逃逸由 ResolveExisting /
// ResolveParent 二次校验（EvalSymlinks 后仍在根内）。
package pathguard

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// 受控目录名（Dir 的参数；调用方一律传字面量，杜绝变量拼接）。
const (
	// DirConfig 面板配置文件目录（config.toml 所在目录）
	DirConfig = `config`
	// DirData 面板数据目录（数据库、商店应用、托管资源）
	DirData = `data`
	// DirWork 面板工作目录（安装目录）
	DirWork = `work`
	// DirLog 日志文件目录
	DirLog = `log`
	// DirNginxConf nginx 配置目录
	DirNginxConf = `nginx-conf`
	// DirOpenRestyConf OpenResty 配置目录
	DirOpenRestyConf = `openresty-conf`
	// DirCaddyConf Caddy 配置目录
	DirCaddyConf = `caddy-conf`
	// DirSSL SSL 证书目录
	DirSSL = `ssl`
	// DirSSH SSH 密钥与配置目录
	DirSSH = `ssh`
	// DirEtc 系统配置目录（/etc）
	DirEtc = `etc`
	// DirProc 进程信息目录（/proc）
	DirProc = `proc`
	// DirSys 内核信息目录（/sys）
	DirSys = `sys`
	// DirTmp 临时文件目录
	DirTmp = `tmp`
	// DirRun 运行时目录（pid 文件等）
	DirRun = `run`
	// DirVar 面板自有的 /var 子目录（/var/log/gopanel 等）
	DirVar = `var`
)

// Open 在 root 之下打开子路径：返回校验过的绝对路径。
//
// sub 为空表示 root 自身；支持绝对形态的 sub（须仍在 root 内）。
// 走词法越界校验，不做符号链接复核 —— 目标是「已存在的受控文件」时
// 请改用 ResolveExisting。
func Open(root, sub string) (string, error) {
	base, err := cleanRoot(root)
	if err != nil {
		return ``, err
	}
	target, err := lexicallyWithin(base, sub)
	if err != nil {
		return ``, err
	}
	return target, nil
}

// ResolveExisting 在 root 之下解析已存在的子路径：追加符号链接复核。
// 目标真实路径（EvalSymlinks）必须仍在 root 的真实路径之内。
func ResolveExisting(root, sub string) (string, error) {
	target, err := Open(root, sub)
	if err != nil {
		return ``, err
	}
	if err := checkSymlinkEscape(root, target); err != nil {
		return ``, err
	}
	return target, nil
}

// ResolveParent 在 root 之下解析「待创建」的子路径：目标尚不存在时
// 穿透其父目录链上的符号链接，保证写入不会落到 root 之外。
func ResolveParent(root, sub string) (string, error) {
	target, err := Open(root, sub)
	if err != nil {
		return ``, err
	}
	resolved, err := resolveExisting(target)
	if err != nil {
		return ``, fmt.Errorf(`路径解析失败: %w`, err)
	}
	base := resolvedDir(root)
	if strings.Compare(resolved, base) == 0 || strings.HasPrefix(resolved, base+string(filepath.Separator)) {
		return target, nil
	}
	return ``, fmt.Errorf(`非法路径: %s 不允许访问根目录 %s 之外`, sub, root)
}

// Within 判断 abs 是否落在受控目录之一内（词法 + 符号链接复核）。
func Within(abs string) bool {
	mu.RLock()
	dirs := make([]string, 0, len(roots))
	for _, dir := range roots {
		dirs = append(dirs, dir)
	}
	mu.RUnlock()
	target := resolveAbs(abs)
	for _, dir := range dirs {
		if isWithin(dir, target) {
			return true
		}
	}
	return false
}

// cleanRoot 归一化白名单根目录：必须是绝对路径。
func cleanRoot(root string) (string, error) {
	root = strings.TrimSpace(filepath.FromSlash(root))
	if strings.Compare(root, ``) == 0 {
		return ``, fmt.Errorf(`路径围栏: 根目录未配置`)
	}
	if !filepath.IsAbs(root) {
		abs, err := filepath.Abs(root)
		if err != nil {
			return ``, fmt.Errorf(`路径围栏: 根目录 %q 不是绝对路径`, root)
		}
		root = abs
	}
	return filepath.Clean(root), nil
}

// lexicallyWithin 词法越界校验：把 sub 拼到 root 下并确认没跑出去。
// 统一按 POSIX 语义清洗后再交给 filepath，容器与开发机行为一致。
//
// sub 允许绝对形态（相对白名单根解释，用于白名单目录间互相引用）：
// "/srv/www/x" 与 "x" 等价，但清洗后仍须落在 root 之内。
func lexicallyWithin(root, sub string) (string, error) {
	sub = strings.TrimSpace(strings.ReplaceAll(sub, `\`, `/`))
	slashRoot := filepath.ToSlash(root)
	if strings.Compare(sub, ``) == 0 || strings.Compare(sub, `.`) == 0 || strings.Compare(sub, `/`) == 0 {
		return root, nil
	}
	// 绝对形态的越界判定必须在「剥掉前导 /」之前做：按 POSIX 语义归一后
	// 先检查是否仍在 root 之内 —— 否则 "/root/../escape" 归一到 "/escape"
	// 后被剥成相对段，反而溜进 root 之下。
	if strings.HasPrefix(sub, `/`) {
		clean := path.Clean(sub)
		prefix := slashRoot + `/`
		if strings.Compare(slashRoot, `/`) == 0 {
			prefix = `/`
		}
		if strings.Compare(clean, slashRoot) == 0 {
			return root, nil
		}
		if !strings.HasPrefix(clean, prefix) {
			return ``, fmt.Errorf(`非法路径: %s 不允许访问根目录 %s 之外`, sub, root)
		}
		// 绝对形态落在 root 之内：剥掉 root 前缀得到等价相对段
		sub = strings.TrimPrefix(clean, prefix)
	}
	// 相对段拼到 root 之下
	joined := path.Join(slashRoot, sub)
	if strings.Compare(joined, slashRoot) != 0 && !strings.HasPrefix(joined, slashRoot+`/`) {
		return ``, fmt.Errorf(`非法路径: %s 不允许访问根目录 %s 之外`, sub, root)
	}
	return filepath.FromSlash(joined), nil
}

// checkSymlinkEscape 符号链接复核：目标真实路径仍在 root 真实路径之内。
func checkSymlinkEscape(root, target string) error {
	resolved, err := resolveExisting(target)
	if err != nil || strings.Compare(resolved, ``) == 0 {
		// 目标链路无法解析（断链 / 卷异常）：词法校验已兜底，放行
		return nil
	}
	base := resolvedDir(root)
	if strings.Compare(resolved, base) == 0 || strings.HasPrefix(resolved, base+string(filepath.Separator)) {
		return nil
	}
	return fmt.Errorf(`非法路径: %s 的真实路径不在根目录 %s 之内`, target, root)
}

// resolveExisting 解析路径中「已存在部分」的真实路径（不存在的尾段原样拼接）。
func resolveExisting(abs string) (string, error) {
	if cached, ok := cache.Load(abs); ok {
		return cached.(string), nil
	}
	path := abs
	suffix := ``
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			out := resolved
			if strings.Compare(suffix, ``) != 0 {
				out = filepath.Join(resolved, suffix)
			}
			cache.Store(abs, out)
			return out, nil
		}
		parent := filepath.Dir(path)
		if strings.Compare(parent, path) == 0 {
			return ``, err
		}
		suffix = filepath.Join(filepath.Base(path), suffix)
		path = parent
	}
}

// resolvedDir 解析目录真实路径（失败时退回词法路径）。
func resolvedDir(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil && strings.Compare(resolved, ``) != 0 {
		return resolved
	}
	return filepath.Clean(dir)
}

// resolveAbs 转为绝对路径并解析符号链接（失败时退回绝对路径）。
func resolveAbs(dir string) string {
	abs := filepath.Clean(filepath.FromSlash(dir))
	if !filepath.IsAbs(abs) {
		if real, err := filepath.Abs(dir); err == nil {
			abs = real
		}
	}
	return resolvedDir(abs)
}

// isWithin 词法前缀判断（base / target 均已归一）。
func isWithin(base, target string) bool {
	if strings.Compare(target, base) == 0 {
		return true
	}
	if strings.Compare(base, string(filepath.Separator)) == 0 {
		return strings.HasPrefix(target, string(filepath.Separator))
	}
	return strings.HasPrefix(target, base+string(filepath.Separator))
}
