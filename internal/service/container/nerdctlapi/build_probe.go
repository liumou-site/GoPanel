package nerdctlapi

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// BuildAvailable 探测 nerdctl build 的运行时依赖。nerdctl build 需要
// buildkitd 与 buildctl；缺少任一项时让能力矩阵提前降级，避免用户点构建
// 后才看到难以理解的 CLI 报错。
func BuildAvailable() error {
	path, err := exec.LookPath(`buildctl`)
	if err != nil || strings.Compare(strings.TrimSpace(path), ``) == 0 {
		return fmt.Errorf(`未安装 buildctl`)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// #nosec G204 G702 -- 固定 buildctl 二进制，参数仅用于本地探测。
	out, err := exec.CommandContext(ctx, path, `debug`, `workers`).CombinedOutput()
	if err != nil {
		text := strings.TrimSpace(string(out))
		if strings.Compare(text, ``) == 0 {
			text = err.Error()
		}
		if len(text) > 200 {
			text = text[:200]
		}
		return fmt.Errorf(`buildkitd 未运行: %s`, text)
	}
	return nil
}
