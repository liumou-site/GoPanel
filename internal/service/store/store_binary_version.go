// store_binary_version.go 二进制应用的「实际运行版本」探测。
//
// 为什么需要：二进制应用可能通过**应用内自更新**升级（程序自己下载替换），
// 安装记录里的 version 仍是安装当时的值，面板只按记录比对会一直显示「可升级」。
// 应用在 [binary] 段声明 version_arg（如 -v）后，面板执行
// `<binary_path> <version_arg>` 并从输出里取第一个 `v?x.y.z` 形态版本号，
// 作为当前版本参与「可升级」判定与展示。
//
// 约束：
//   - 只执行应用工作目录内的可执行文件（pathguard 校验，禁止 ../ 越界）；
//   - 参数按单个 token 直接传给可执行文件，不经 shell（解析期已校验字符集）；
//   - gcsexec 全局串行（gcs 非并发安全），因此必须缓存：成功 60 秒、
//     失败 30 秒负缓存，避免列表每次刷新都 spawn 一遍子进程。
package service

import (
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// 版本探测的执行与缓存节奏
const (
	// storeBinaryVersionTimeout 单次版本探测超时（秒）：版本号输出是交互级命令，
	// 卡住的实现不该拖慢整张已安装列表
	storeBinaryVersionTimeout = 5
	// storeBinaryVersionTTL 探测成功后的缓存时长（应用内自更新后最多 1 分钟感知到）
	storeBinaryVersionTTL = 60 * time.Second
	// storeBinaryVersionFailTTL 探测失败的负缓存时长（避免反复 spawn 卡住的程序）
	storeBinaryVersionFailTTL = 30 * time.Second
)

// storeBinaryVersionRe 版本号形态：v?x.y.z，可带预发布 / 构建后缀
// （1.2.3-beta.1 / 1.2.3+20260101）。只取输出里的第一个匹配。
var storeBinaryVersionRe = regexp.MustCompile(`v?\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?`)

// storeBinaryVersionEntry 版本探测缓存条目（version 为空表示探测失败）
type storeBinaryVersionEntry struct {
	version string
	at      time.Time
}

// storeBinaryVersionCache 进程内缓存（key = 可执行文件绝对路径 + 参数）
var storeBinaryVersionCache sync.Map

// storeBinaryVersionRunner 命令执行入口（单测替换为桩，避免真的 spawn 子进程）
var storeBinaryVersionRunner = func(timeout int, name string, args ...string) gcsexec.Result {
	return gcsexec.Run(timeout, name, args...)
}

// storeBinaryProbeVersion 探测二进制应用的实际版本。
// workDir 为应用工作目录（相对路径按面板进程工作目录换算），binaryPath 是描述里
// 的可执行文件相对路径（支持 ${ARCH}），versionArg 为版本输出参数。
// 未声明参数 / 文件不存在 / 执行失败 / 输出无版本号时返回 ("", false)。
func storeBinaryProbeVersion(workDir, binaryPath, versionArg string) (string, bool) {
	versionArg = strings.TrimSpace(versionArg)
	workDir = absStorePath(workDir)
	if strings.Compare(workDir, ``) == 0 || strings.Compare(strings.TrimSpace(binaryPath), ``) == 0 || strings.Compare(versionArg, ``) == 0 {
		return ``, false
	}
	abs, err := pathguard.EntryPath(workDir, storeBinaryResolveArch(binaryPath))
	if err != nil {
		return ``, false
	}
	key := abs + `#` + versionArg
	if version, hit := storeBinaryVersionCached(key); hit {
		return version, strings.Compare(version, ``) != 0
	}
	version := storeBinaryRunVersionProbe(abs, versionArg)
	storeBinaryVersionCache.Store(key, storeBinaryVersionEntry{version: version, at: time.Now()})
	return version, strings.Compare(version, ``) != 0
}

// clearStoreBinaryVersionCache 失效指定二进制的探测缓存（含不同 version_arg）。
// 更新任务成功后调用：否则列表会沿用更新前的实际版本，与更新预览不一致。
func clearStoreBinaryVersionCache(workDir, binaryPath string) {
	workDir = absStorePath(workDir)
	if strings.Compare(workDir, ``) == 0 || strings.Compare(strings.TrimSpace(binaryPath), ``) == 0 {
		return
	}
	abs, err := pathguard.EntryPath(workDir, storeBinaryResolveArch(binaryPath))
	if err != nil {
		return
	}
	prefix := abs + `#`
	storeBinaryVersionCache.Range(func(key, _ any) bool {
		if text, ok := key.(string); ok && strings.HasPrefix(text, prefix) {
			storeBinaryVersionCache.Delete(text)
		}
		return true
	})
}

// storeBinaryRunVersionProbe 真正执行一次探测并解析输出（不读缓存）
func storeBinaryRunVersionProbe(abs, versionArg string) string {
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		return ``
	}
	res := storeBinaryVersionRunner(storeBinaryVersionTimeout, abs, versionArg)
	if res.Err != nil {
		return ``
	}
	return parseStoreBinaryVersionOutput(res.Output)
}

// parseStoreBinaryVersionOutput 从命令输出中提取版本号：逐行找第一个匹配，
// 兼容 `sshfs-go v0.4.2` / `v0.4.2` / `version: 1.2.3-beta.1` 等常见形态。
func parseStoreBinaryVersionOutput(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if match := storeBinaryVersionRe.FindString(strings.TrimSpace(line)); strings.Compare(match, ``) != 0 {
			return match
		}
	}
	return ``
}

// storeBinaryVersionCached 读取有效缓存（过期即删，返回未命中）。
// 失败条目用更短的负缓存 TTL，命中时返回空版本（hit=true 表示「已知探测失败」）。
func storeBinaryVersionCached(key string) (string, bool) {
	raw, ok := storeBinaryVersionCache.Load(key)
	if !ok {
		return ``, false
	}
	entry, _ := raw.(storeBinaryVersionEntry)
	ttl := storeBinaryVersionTTL
	if strings.Compare(entry.version, ``) == 0 {
		ttl = storeBinaryVersionFailTTL
	}
	if time.Since(entry.at) >= ttl {
		storeBinaryVersionCache.Delete(key)
		return ``, false
	}
	return entry.version, true
}
