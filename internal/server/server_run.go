// server_run.go HTTP 服务的启动与优雅退出（信号处理 + 连接排空）。
// 与 server.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 引擎装配与路由注册见 server.go。
package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
)

// Run 启动 HTTP 服务并等待优雅退出信号。
// 收到 SIGINT/SIGTERM 后等待连接排空再退出。
//
// 超时说明：Read/Write/Idle 超时防慢连接耗尽资源（Slowloris）；
// WebSocket 终端升级后连接被 hijack，不受这三个超时约束，可安全配置。
func Run(s *Server, addr string) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       180 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Info("HTTP 服务启动", zap.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		return err
	case sig := <-quit:
		logger.Info("收到退出信号", zap.String("signal", sig.String()))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// healthz 健康检查（标准信封：探针只看 HTTP 200，前端 probe 额外校验 data.status）。
func healthz(c *gin.Context) {
	response.OK(c, gin.H{"status": "ok", "time": time.Now().Unix()})
}
