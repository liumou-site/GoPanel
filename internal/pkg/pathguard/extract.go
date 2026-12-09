// extract.go 归档解包路径校验：把「条目名 → 落盘路径」的判定收进围栏，
// 让每个解包器（备份还原、商店离线包、WAF 规则集）共用同一套判定，
// 而不是各自记得写 strings.Contains(name, "..")。
//
// 三层：
//   - EntryPath：词法层。反斜杠归一 + 绝对路径 / 盘符 / .. 逃逸拒绝；
//   - LinkWithin：符号链接条目的 Linkname 必须相对且落在根内；
//   - NoSymlinkEscape：写盘前按真实路径复核，堵「先落外部链接再往里写」。
package pathguard

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// EntryPath 把归档条目名解析为 root 之下的绝对路径（纯词法）。
//
// 反斜杠统一换成 `/` 再判定：归档规范里条目名用 `/`，但 Windows 打的包可能
// 用 `\`，而 filepath 在 Unix 上不会把 `..\..\etc` 当成逃逸，必须自己换字符。
func EntryPath(root, entry string) (string, error) {
	base, err := cleanRoot(root)
	if err != nil {
		return ``, err
	}
	name := strings.TrimSpace(strings.ReplaceAll(entry, `\`, `/`))
	if strings.Compare(name, ``) == 0 {
		return ``, fmt.Errorf(`归档存在空条目名`)
	}
	if strings.HasPrefix(name, `/`) || strings.Contains(name, `:`) {
		return ``, fmt.Errorf(`归档条目 %s 是绝对路径`, entry)
	}
	clean := path.Clean(name)
	if strings.Compare(clean, `..`) == 0 || strings.HasPrefix(clean, `../`) {
		return ``, fmt.Errorf(`归档条目 %s 试图逃逸目标目录`, entry)
	}
	slashRoot := filepath.ToSlash(base)
	joined := path.Join(slashRoot, clean)
	if !withinSlash(slashRoot, joined) {
		return ``, fmt.Errorf(`归档条目 %s 试图逃逸目标目录`, entry)
	}
	return filepath.FromSlash(joined), nil
}

// LinkWithin 校验符号链接条目：Linkname 必须是相对路径，且相对条目所在目录
// 解析后仍在 root 之内。`link -> /etc` 加一条 `link/passwd` 的组合就断在这里。
func LinkWithin(root, target, linkname string) error {
	base, err := cleanRoot(root)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(strings.ReplaceAll(linkname, `\`, `/`))
	if strings.Compare(name, ``) == 0 {
		return fmt.Errorf(`符号链接 %s 的目标为空`, target)
	}
	if strings.HasPrefix(name, `/`) || strings.Contains(name, `:`) {
		return fmt.Errorf(`符号链接 %s 指向绝对路径 %s`, target, linkname)
	}
	dir := filepath.ToSlash(filepath.Dir(filepath.Clean(target)))
	if !withinSlash(filepath.ToSlash(base), path.Join(dir, name)) {
		return fmt.Errorf(`符号链接 %s 指向 %s，逃逸出目标目录`, target, linkname)
	}
	return nil
}

// NoSymlinkEscape 按真实路径复核 target（EntryPath 算出的 root 之下路径）：
// 向上找到第一个已存在的路径做 EvalSymlinks，真实路径必须仍在 root 之内。
//
// 刻意不复用解析缓存：解包过程中链接随时在变，缓存住「上一秒还合法」的结论
// 正好会被利用。
func NoSymlinkEscape(root, target string) error {
	base, err := cleanRoot(root)
	if err != nil {
		return err
	}
	realBase := resolvedDir(base)
	probe, tail := filepath.Clean(target), ``
	for {
		resolved, evalErr := filepath.EvalSymlinks(probe)
		if evalErr == nil {
			real := resolved
			if strings.Compare(tail, ``) != 0 {
				real = filepath.Join(resolved, tail)
			}
			if isWithin(realBase, real) {
				return nil
			}
			return fmt.Errorf(`非法路径: %s 的真实路径不在根目录 %s 之内`, target, root)
		}
		parent := filepath.Dir(probe)
		if strings.Compare(parent, probe) == 0 {
			return fmt.Errorf(`非法路径: %s 无法解析`, target)
		}
		tail = filepath.Join(filepath.Base(probe), tail)
		probe = parent
	}
}

// withinSlash 纯字符串前缀判定（base / target 均为 POSIX 形式）。
func withinSlash(base, target string) bool {
	if strings.Compare(target, base) == 0 {
		return true
	}
	if strings.Compare(base, `/`) == 0 {
		return strings.HasPrefix(target, `/`)
	}
	return strings.HasPrefix(target, base+`/`)
}
