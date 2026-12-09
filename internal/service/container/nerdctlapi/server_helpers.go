package nerdctlapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set(`Content-Type`, `application/json`)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeDockerError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{`message`: message})
}

// run 执行 nerdctl 子命令。默认命名空间 / containerd 地址由 nerdctl 自身环境决定，
// 如需覆盖可通过 NERDCTL_NAMESPACE / CONTAINERD_ADDRESS 环境变量（与 CLI 一致）。
func run(ctx context.Context, args ...string) ([]byte, error) {
	return runTimeout(ctx, 60*time.Second, args...)
}

func runTimeout(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	full := make([]string, 0, len(args)+4)
	if ns := strings.TrimSpace(os.Getenv(`NERDCTL_NAMESPACE`)); strings.Compare(ns, ``) != 0 {
		full = append(full, `--namespace`, ns)
	}
	if addr := strings.TrimSpace(os.Getenv(`CONTAINERD_ADDRESS`)); strings.Compare(addr, ``) != 0 {
		full = append(full, `--address`, addr)
	}
	full = append(full, args...)
	// #nosec G204 G702 -- 固定 nerdctl 二进制，参数由适配层按 Docker API 组装，不经过 shell。
	cmd := exec.CommandContext(ctx, `nerdctl`, full...)
	out, err := cmd.Output()
	if err != nil {
		// 使用 Output 而不是 CombinedOutput：nerdctl 成功时也可能向 stderr
		// 输出 buildctl 缺失等 warning，混入 stdout 会污染 /version 等 JSON 字段。
		text := ``
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			text = strings.TrimSpace(string(exitErr.Stderr))
		}
		if strings.Compare(text, ``) == 0 {
			text = err.Error()
		}
		return out, fmt.Errorf(`nerdctl %s: %s`, strings.Join(args, ` `), text)
	}
	return out, nil
}

// runStream 执行 nerdctl 并把 stdout/stderr 直接写入调用方的 writer。
func runStream(ctx context.Context, stdout, stderr io.Writer, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	full := make([]string, 0, len(args)+4)
	if ns := strings.TrimSpace(os.Getenv(`NERDCTL_NAMESPACE`)); strings.Compare(ns, ``) != 0 {
		full = append(full, `--namespace`, ns)
	}
	if addr := strings.TrimSpace(os.Getenv(`CONTAINERD_ADDRESS`)); strings.Compare(addr, ``) != 0 {
		full = append(full, `--address`, addr)
	}
	full = append(full, args...)
	// #nosec G204 G702 -- 固定 nerdctl 二进制，参数由适配层按 Docker API 组装，不经过 shell。
	cmd := exec.CommandContext(ctx, `nerdctl`, full...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
