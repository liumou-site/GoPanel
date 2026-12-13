package lxcapi

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	pathOnce sync.Once
	pathVal  string
)

// lxcPath 返回 lxc.lxcpath。优先 LXC_PATH 环境变量（测试/非标准安装），
// 其次 lxc-config，最后退回 Debian/Ubuntu 默认 /var/lib/lxc。
func lxcPath() string {
	pathOnce.Do(func() {
		if v := strings.TrimSpace(os.Getenv(`LXC_PATH`)); strings.Compare(v, ``) != 0 {
			pathVal = v
			return
		}
		if out, err := exec.Command(`lxc-config`, `lxc.lxcpath`).Output(); err == nil {
			if v := strings.TrimSpace(string(out)); strings.Compare(v, ``) != 0 {
				pathVal = v
				return
			}
		}
		pathVal = `/var/lib/lxc`
	})
	return pathVal
}

// lxcDownloadCacheBase 返回 LXC download 模板需要的缓存基目录。
//
// 面板镜像实际保存在 /opt/gopanel/data/lxc/images，而 LXC 模板固定追加
// /download/<dist>/...；ensureImageStorage 会在同级建立 download 符号链接，
// 这里把 LXC_CACHE_PATH 指到该父目录，创建容器时直接命中面板下载的缓存。
func lxcDownloadCacheBase() string {
	if strings.Compare(remoteImageRoot(), defaultLXCImageRoot) == 0 {
		return filepath.Dir(defaultLXCImageRoot)
	}
	return ``
}

// runLXC 执行一条 lxc-* 命令，并统一补上 -P <lxcpath>。
// LXC 的全局选项允许放在子命令之后；不同版本都接受 -P。
// lxcActions 仅允许本包使用的 lxc-* 子命令，避免 action 变成任意可执行名。
var lxcActions = map[string]bool{
	`ls`: true, `info`: true, `start`: true, `stop`: true, `freeze`: true,
	`unfreeze`: true, `copy`: true, `destroy`: true, `create`: true, `cgroup`: true,
}

func runLXC(ctx context.Context, action string, args ...string) (string, error) {
	if !lxcActions[action] {
		return ``, fmt.Errorf(`不支持的 LXC 操作: %s`, action)
	}
	bin := `lxc-` + action
	all := append([]string{`-P`, lxcPath()}, args...)
	// #nosec G204 G702 -- action 已限制在白名单；exec.Command 不经过 shell。
	cmd := exec.CommandContext(ctx, bin, all...)
	if base := lxcDownloadCacheBase(); strings.Compare(base, ``) != 0 {
		cmd.Env = append(os.Environ(), `LXC_CACHE_PATH=`+base)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if strings.Compare(detail, ``) == 0 {
			detail = strings.TrimSpace(stdout.String())
		}
		return stdout.String(), fmt.Errorf(`%s %s: %w: %s`, bin, strings.Join(args, ` `), err, detail)
	}
	return stdout.String(), nil
}

func runLXCTimeout(action string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return runLXC(ctx, action, args...)
}

// listNames 列出 LXC 容器名。all=true 列已定义（含停止），false 只列运行/冻结。
func listNames(all bool) ([]string, error) {
	if !all {
		running, err := runLXCTimeout(`ls`, 10*time.Second, `-1`, `--running`)
		if err != nil {
			return nil, err
		}
		frozen, _ := runLXCTimeout(`ls`, 10*time.Second, `-1`, `--frozen`)
		names := append(splitNames(running), splitNames(frozen)...)
		return uniqueNames(names), nil
	}
	out, err := runLXCTimeout(`ls`, 10*time.Second, `-1`)
	if err != nil {
		return nil, err
	}
	return splitNames(out), nil
}

func splitNames(out string) []string {
	var names []string
	for _, line := range strings.Split(out, "\n") {
		name := strings.TrimSpace(line)
		if strings.Compare(name, ``) != 0 {
			names = append(names, name)
		}
	}
	return names
}

func uniqueNames(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, name := range in {
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

// containerState 返回 Docker 语义状态（running / paused / exited）、PID 和暂停标记。
func containerState(name string) (string, bool, bool, int) {
	out, err := runLXCTimeout(`info`, 10*time.Second, `-n`, name, `-s`)
	if err != nil {
		return `exited`, false, false, 0
	}
	state := `exited`
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(strings.ToUpper(line), `STATE:`) {
			continue
		}
		v := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(strings.ToUpper(line), `STATE:`)))
		switch v {
		case `RUNNING`:
			state = `running`
		case `FROZEN`:
			state = `paused`
		case `STOPPED`:
			state = `exited`
		}
	}
	pid := 0
	if out, err := runLXCTimeout(`info`, 10*time.Second, `-n`, name, `-p`); err == nil {
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(strings.ToUpper(line), `PID:`) {
				pid, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(strings.ToUpper(line), `PID:`)))
			}
		}
	}
	return state, strings.EqualFold(state, `running`), strings.EqualFold(state, `paused`), pid
}

func containerIPs(name string) []string {
	out, err := runLXCTimeout(`info`, 10*time.Second, `-n`, name, `-i`)
	if err != nil {
		return nil
	}
	var ips []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if len(line) < 3 || !strings.EqualFold(line[:3], `IP:`) {
			continue
		}
		line = strings.TrimSpace(line[3:])
		if strings.Compare(line, ``) != 0 && !strings.Contains(line, ` `) {
			ips = append(ips, line)
		}
	}
	return ips
}

// containerConfig 是 /var/lib/lxc/<name>/config 的轻量解析结果。
type containerConfig struct {
	values map[string]string
	env    []string
	mounts []string
	nets   []map[string]string
}

func readContainerConfig(name string) containerConfig {
	// #nosec G304 G703 -- 路径由固定 LXC 目录与容器名拼接，调用方来自 lxc-ls/已校验引用。
	b, err := os.ReadFile(filepath.Join(lxcPath(), name, `config`))
	if err != nil {
		return containerConfig{values: map[string]string{}}
	}
	return parseContainerConfig(b)
}

// memoryLimit 读取 cgroup 内存限制；LXC 的配置键随 cgroup 版本不同。
func (c containerConfig) memoryLimit() int64 {
	for _, key := range []string{`lxc.cgroup2.memory.max`, `lxc.cgroup.memory.limit_in_bytes`} {
		if v := c.values[key]; strings.Compare(v, ``) != 0 {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
				return n
			}
			if n := parseLXCSize(v); n > 0 {
				return n
			}
		}
	}
	return 0
}

// parseLXCSize 把 lxc-info 的人类可读大小（22.03 MiB / 1.5 GiB）转成字节。
func parseLXCSize(s string) int64 {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return 0
	}
	n, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	unit := `B`
	if len(fields) > 1 {
		unit = strings.ToUpper(fields[1])
	}
	mult := float64(1)
	switch unit {
	case `B`, `BYTES`:
	case `K`, `KB`, `KIB`:
		mult = 1024
	case `M`, `MB`, `MIB`:
		mult = 1024 * 1024
	case `G`, `GB`, `GIB`:
		mult = 1024 * 1024 * 1024
	case `T`, `TB`, `TIB`:
		mult = 1024 * 1024 * 1024 * 1024
	}
	return int64(n * mult)
}

// parseLXCDuration 解析 “1.27 seconds”。
func parseLXCDuration(s string) float64 {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return 0
	}
	n, _ := strconv.ParseFloat(fields[0], 64)
	return n
}
