package server

import (
	"net"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestRunReportsBindFailure 端口已被占用时 Run 必须立即返回错误，
// 而不是抛出「服务启动」日志后再退出（容器里因此看不出绑定失败的原因）。
func TestRunReportsBindFailure(t *testing.T) {
	hold, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf("准备占用端口失败: %v", err)
	}
	defer func() { _ = hold.Close() }()

	gin.SetMode(gin.TestMode)
	if err := Run(&Server{Engine: gin.New()}, hold.Addr().String(), nil); err == nil {
		t.Fatal("端口被占用时应返回绑定错误")
	}
}
