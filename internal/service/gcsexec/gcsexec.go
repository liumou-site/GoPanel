// Package gcsexec 基于 cnb.cool/liuyi178/library/gcs 的全局命令执行器。
//
// 全项目只初始化一个 gcs 实例（gcs.NewShell 每次都会做终端探测并产生输出，
// 全局单例避免重复开销）；gcs 的 ApiShell 非并发安全（内部共享 args/Err/Strings
// 等可变字段），因此所有命令执行经互斥锁串行化。
package gcsexec

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"cnb.cool/liuyi178/library/gcs"
)

// defaultTimeout 未指定超时时的默认值（秒）
const defaultTimeout = 600

var (
	once  sync.Once
	shell *gcs.ApiShell
	mu    sync.Mutex // 串行化命令执行（gcs 实例非并发安全）

	scriptShellOnce sync.Once
	scriptShellPath string
)

// Result 命令执行结果
type Result struct {
	Output   string // 合并后的标准输出与标准错误
	ExitCode int    // 退出码：0 成功；>0 命令非零退出；-1 超时/启动失败；命令不存在时为 0 且 Err 非空
	Err      error  // 执行错误：命令不存在、不可执行、超时、启动失败等（非零退出码也视为错误）
}

// Shell 返回全局唯一的 gcs 实例（首次调用时初始化）。
// 仅供需要 gcs 特有能力的调用（如终端会话）；普通命令执行一律走 Run / RunCtx /
// RunScript，它们各自负责串行化与超时。
func Shell() *gcs.ApiShell {
	once.Do(func() { shell = gcs.NewShell() })
	return shell
}

// Run 执行命令（带超时，全局串行）。timeout 单位：秒，<=0 时使用默认 600 秒。
// name 为命令名（可带绝对路径），args 为参数。
func Run(timeout int, name string, args ...string) Result {
	return RunCtx(context.Background(), timeout, name, args...)
}

// RunCtx 可取消的命令执行（带超时）：ctx 取消（后台任务被强制终止）时
// 立即结束命令进程，不会干等到超时。
//
// 与 Run 的差别只有「可取消」这一条：都走同一套串行锁、同一份超时语义，
// 未取消时的行为与 Run 完全一致。
func RunCtx(ctx context.Context, timeout int, name string, args ...string) Result {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	mu.Lock()
	defer mu.Unlock()
	res, _ := runCtx(ctx, name, args...)
	return res
}

// ScriptSpec 脚本执行的输入（脚本正文 + 工作目录 + 环境变量）。
//
// 为什么收成一个结构体：这三个字段总是一起出现，且都是「执行脚本」这件事的
// 输入 —— 拆成位置参数时调用点容易把 dir / env 写反（两者都是 string/map，
// 编译器不拦），也让函数签名越过 param_count 的 4 个上限。
type ScriptSpec struct {
	Script string            // 脚本正文
	Dir    string            // 工作目录，空则不切换
	Env    map[string]string // 额外环境变量，空则不注入
}

// RunScript 以脚本解释器执行（优先 bash，回退 /bin/sh；带超时，全局串行）。
func RunScript(timeout int, spec ScriptSpec) Result {
	return RunScriptCtx(context.Background(), timeout, spec)
}

// RunScriptCtx 可取消的脚本执行（语义同 RunCtx，脚本能力同 RunScript）。
// 脚本写入独立临时文件（0600，避免并发覆盖与敏感信息暴露在命令行），
// 执行前先切到 spec.Dir 工作目录、注入 spec.Env 环境变量（均按单引号转义）。
func RunScriptCtx(ctx context.Context, timeout int, spec ScriptSpec) Result {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	file, err := writeScript(spec)
	if err != nil {
		return Result{Output: ``, ExitCode: -1, Err: err}
	}
	defer func() { _ = os.Remove(file) }()
	return RunCtx(ctx, timeout, scriptShell(), file)
}

// scriptShell 返回执行脚本用的解释器：优先 bash（常见宿主机默认存在，
// 兼容依赖 bash 特性的脚本），不可用时回退 /bin/sh（alpine 等最小镜像
// 只有 busybox sh，不装 bash）。解析结果只做一次并缓存。
func scriptShell() string {
	scriptShellOnce.Do(func() {
		if p := LookPath(`bash`); strings.Compare(p, ``) != 0 {
			scriptShellPath = p
			return
		}
		if executableFile(`/bin/sh`) {
			scriptShellPath = `/bin/sh`
			return
		}
		// 最后兜底：交由执行器按 PATH 查找，失败时错误信息明确
		scriptShellPath = `sh`
	})
	return scriptShellPath
}

// writeScript 组装脚本并写入临时文件。
// 临时文件名不含空格：gcs 按空格拆分命令参数，含空格的路径会被拆坏。
func writeScript(spec ScriptSpec) (string, error) {
	var sb strings.Builder
	if strings.Compare(spec.Dir, ``) != 0 {
		sb.WriteString(`cd ` + shellSingleQuote(spec.Dir) + ` || exit 1` + "\n")
	}
	for _, key := range sortedKeys(spec.Env) {
		sb.WriteString(`export ` + key + `=` + shellSingleQuote(spec.Env[key]) + "\n")
	}
	sb.WriteString(spec.Script)

	file := filepath.Join(os.TempDir(), fmt.Sprintf(`gopanel-%d-%d.sh`, os.Getpid(), time.Now().UnixNano()))
	if err := os.WriteFile(file, []byte(sb.String()), 0o600); err != nil {
		return ``, err
	}
	return file, nil
}

// sortedKeys 返回 map 键的升序切片（保证 export 顺序稳定，便于排查）
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// shellSingleQuote 用单引号包裹值并转义内部单引号（用于 cd / export 前缀），
// 保证任意取值（含空格、$、反引号、换行等）都能按字面量传给 shell。
func shellSingleQuote(value string) string {
	return `'` + strings.ReplaceAll(value, `'`, `'\''`) + `'`
}

// IsTimeout 判断结果是否为超时
func IsTimeout(res Result) bool {
	return res.Err != nil && strings.Contains(res.Err.Error(), `timeout`)
}

// IsNotFound 判断命令是否不存在或不可执行（gcs 在启动前即判定失败）
func IsNotFound(res Result) bool {
	if res.Err == nil {
		return false
	}
	msg := res.Err.Error()
	return strings.Contains(msg, `not found in PATH`) || strings.Contains(msg, `not executable`)
}

// LookPath 在 PATH 中查找可执行文件（等价 shell 的 command -v）。
// 未找到返回空字符串。
func LookPath(name string) string {
	if strings.Compare(name, ``) == 0 {
		return ``
	}
	if filepath.IsAbs(name) {
		if executableFile(name) {
			return name
		}
		return ``
	}
	dirs := filepath.SplitList(os.Getenv(`PATH`))
	for _, dir := range dirs {
		if strings.Compare(dir, ``) == 0 {
			dir = `.`
		}
		probe := filepath.Join(dir, name)
		if executableFile(probe) {
			return probe
		}
	}
	return ``
}

// executableFile 判断路径为可执行文件。
// Windows 不通过权限位表达可执行性（.exe/.bat 等由扩展名决定），直接放行普通文件；
// 其他平台要求具备执行权限位。
func executableFile(path string) bool {
	// #nosec G703 -- 路径来自本包内固定候选目录清单（PATH/常见安装位置）
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if strings.Compare(runtime.GOOS, `windows`) == 0 {
		return true
	}
	return info.Mode().Perm()&0111 != 0
}
