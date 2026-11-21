// exec.go 宿主机配置域的命令执行辅助：本机 systemd/journalctl 探测与生效。
package hostconfig

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

// execTimeout 一次探测 / 生效命令的整体超时（restart journald 一般秒级，
// 给足余量但不至于挂死请求）。
const execTimeout = 30 * time.Second

// execOutput 执行命令并返回合并输出（stdout 优先，stderr 追加便于排障）。
func execOutput(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), execTimeout)
	defer cancel()
	out, err := execContext(ctx, name, args...)
	return out, err
}

// execContext 带超时执行命令，返回合并输出。
func execContext(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- 参数为固定命令与经校验的字面量
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return buf.String(), err
	}
	return buf.String(), nil
}
