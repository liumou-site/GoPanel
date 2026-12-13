// disk_util.go LXC 磁盘容量采集与宿主机命令执行。
package lxcapi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func directoryUsedBytes(path string) int64 {
	out, err := runHostFixed(30*time.Second, `du`, []string{`-sb`, path}, 0)
	if err != nil {
		return 0
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return 0
	}
	n, _ := strconv.ParseInt(fields[0], 10, 64)
	return n
}

func loopDiskUsage(path string) (capacity, used, available int64) {
	if fi, err := os.Stat(path); err == nil {
		capacity = fi.Size()
	}
	out, err := runHostFixed(30*time.Second, `dumpe2fs`, []string{`-h`, path}, 0)
	if err != nil {
		return capacity, 0, 0
	}
	var blockCount, freeBlocks, blockSize int64
	for _, line := range strings.Split(out, "\n") {
		key, val, ok := strings.Cut(line, `:`)
		if !ok {
			continue
		}
		n, _ := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		switch strings.TrimSpace(key) {
		case `Block count`:
			blockCount = n
		case `Free blocks`:
			freeBlocks = n
		case `Block size`:
			blockSize = n
		}
	}
	if blockSize > 0 {
		used = (blockCount - freeBlocks) * blockSize
		available = freeBlocks * blockSize
	}
	return capacity, used, available
}

func freeBytes(path string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0
	}
	blocks := float64(st.Bavail) * float64(st.Bsize)
	if blocks > float64(math.MaxInt64) {
		return math.MaxInt64
	}
	return int64(blocks)
}

func runHostFixed(timeout time.Duration, name string, args []string, allowedCodes ...int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	bin, err := exec.LookPath(name)
	if err != nil {
		return ``, fmt.Errorf(`宿主机缺少命令 %s: %w`, name, err)
	}
	// #nosec G204 -- 命令名来自固定白名单，参数来自已校验的容器路径 / 容量。
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		for _, code := range allowedCodes {
			if exitErr.ExitCode() == code {
				return string(out), nil
			}
		}
	}
	return string(out), fmt.Errorf(`%s %s: %w: %s`, name, strings.Join(args, ` `), err, strings.TrimSpace(string(out)))
}

func formatDiskBytes(n int64) string {
	if n <= 0 {
		return `0 B`
	}
	units := []string{`B`, `KiB`, `MiB`, `GiB`, `TiB`}
	value := float64(n)
	i := 0
	for value >= 1024 && i < len(units)-1 {
		value /= 1024
		i++
	}
	text := strconv.FormatFloat(value, 'f', 2, 64)
	text = strings.TrimRight(strings.TrimRight(text, `0`), `.`)
	return text + ` ` + units[i]
}
