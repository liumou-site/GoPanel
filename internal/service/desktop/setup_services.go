// setup_services.go 一键配置的服务就绪等待：显示 socket 与 guacd 端口探测。
//
// 安装完成后不能立刻判定成功，显示管理器（lightdm）拉起 X 会话、guacd 监听端口
// 都需要一点时间，这里用带超时的轮询兜底，避免「步骤显示成功但自检仍报错」。
package desktop

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// waitDisplay 轮询目标显示的 X11 socket 是否出现（lightdm 拉起会话后会创建）。
func waitDisplay(ctx context.Context, display string, timeout time.Duration) error {
	path := displaySocketPath(display)
	if strings.Compare(path, ``) == 0 {
		return fmt.Errorf(`无法推导显示 %s 的 socket 路径`, display)
	}
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf(`%s 在 %s 内未出现`, path, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// waitPort 轮询 TCP 端口是否可连（只建连不读写）。
func waitPort(ctx context.Context, addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		conn, err := net.DialTimeout(`tcp`, addr, 800*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf(`%s 在 %s 内不可连`, addr, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
