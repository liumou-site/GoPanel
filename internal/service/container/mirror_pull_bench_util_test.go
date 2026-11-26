//go:build mirrorbench

// mirror_pull_bench_util_test.go 镜像拉取基准的小工具（命令执行 / 镜像清理 /
// 环境变量解析）。与 mirror_pull_bench_test.go 同一构建标签，不参与常规测试。
package container

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// avgDuration 多轮耗时的平均值。
func avgDuration(runs []benchRun) time.Duration {
	if len(runs) == 0 {
		return 0
	}
	var total time.Duration
	for _, run := range runs {
		total += run.elapsed
	}
	return total / time.Duration(len(runs))
}

func imageID(ref string) string {
	out, err := exec.Command(`docker`, `image`, `inspect`, `--format`, `{{.Id}}`, ref).Output()
	if err != nil {
		return ``
	}
	return strings.TrimSpace(string(out))
}

// imageIDSet 本地全部镜像 ID（含无标签镜像），用于识别一轮拉取新增了哪些镜像。
func imageIDSet() map[string]bool {
	set := map[string]bool{}
	out, err := exec.Command(`docker`, `images`, `-aq`, `--no-trunc`).Output()
	if err != nil {
		return set
	}
	for _, id := range strings.Fields(string(out)) {
		set[id] = true
	}
	return set
}

// removeNewImages 删除 before 快照之后新增的镜像（含被 kill 站点留下的 dangling），
// 让下一轮拉取从真正的冷启动开始。测试期间环境应无其它并发拉取。
func removeNewImages(t *testing.T, before map[string]bool) {
	out, err := exec.Command(`docker`, `images`, `-aq`, `--no-trunc`).Output()
	if err != nil {
		t.Logf(`⚠ 枚举镜像失败，可能残留层缓存：%v`, err)
		return
	}
	removed := 0
	for _, id := range strings.Fields(string(out)) {
		if before[id] {
			continue
		}
		if exec.Command(`docker`, `rmi`, `-f`, id).Run() == nil {
			removed++
		}
	}
	if removed > 0 {
		t.Logf(`已清理本轮新增镜像 %d 个（保证下一轮冷启动）`, removed)
	}
}

// pruneDaemon 清空隔离 daemon 的全部镜像与层（MIRROR_BENCH_RESET=1 时使用）。
// 会删除该 daemon 内的所有镜像 —— 只能指向专为基准启动的隔离 daemon。
func pruneDaemon(t *testing.T) {
	host := envOr(`DOCKER_HOST`, `unix:///var/run/docker.sock`)
	out, err := exec.Command(`docker`, `system`, `prune`, `-a`, `-f`).CombinedOutput()
	if err != nil {
		t.Fatalf(`prune 失败（%s）：%v %s`, host, err, strings.TrimSpace(string(out)))
	}
	if ids, ierr := exec.Command(`docker`, `images`, `-aq`).Output(); ierr == nil {
		if n := len(strings.Fields(string(ids))); n > 0 {
			t.Logf(`⚠ prune 后仍有 %d 个镜像，本轮可能不是冷启动（daemon 侧拉取仍在收尾）`, n)
		}
	}
}

func imageSizeBytes(ref string) int64 {
	out, err := exec.Command(`docker`, `image`, `inspect`, `--format`, `{{.Size}}`, ref).Output()
	if err != nil {
		return 0
	}
	var size int64
	_, _ = fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &size)
	return size
}

func dockerStorageDriver() string {
	out, err := exec.Command(`docker`, `info`, `--format`, `{{.Driver}}`).Output()
	if err != nil {
		return `unknown`
	}
	return strings.TrimSpace(string(out))
}

func tailLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, ` | `)
}

func splitHosts(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != `` {
			out = append(out, p)
		}
	}
	return out
}

func dedupeHosts(hosts []string) []string {
	seen := make(map[string]bool, len(hosts))
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if h == `` || seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, h)
	}
	return out
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != `` {
		return v
	}
	return def
}

func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case `1`, `true`, `yes`, `on`:
		return true
	default:
		return false
	}
}

func envInt(key string) int {
	v := 0
	_, _ = fmt.Sscanf(strings.TrimSpace(os.Getenv(key)), "%d", &v)
	return v
}

func envDuration(key string) time.Duration {
	d, err := time.ParseDuration(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return 0
	}
	return d
}
