// server_run.go HTTP 服务的启动与优雅退出（信号处理 + 连接排空）。
// 与 server.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 引擎装配与路由注册见 server.go。
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/response"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"
)

// Run 启动 HTTP 服务并等待优雅退出信号。
// 收到 SIGINT/SIGTERM 后等待连接排空再退出。
//
// tlsConfig 非-nil 时端口以 HTTPS 直出（ListenAndServeTLS + GetCertificate
// 热加载，证书切换无需重启）；连接被 hijack 后不受超时约束，可安全配置。
func Run(s *Server, addr string, tlsConfig *tls.Config) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       180 * time.Second,
	}
	useTLS := tlsConfig != nil
	if useTLS {
		srv.TLSConfig = tlsConfig
	}
	errCh := make(chan error, 1)
	go func() {
		scheme := "HTTP"
		var serveErr error
		if useTLS {
			scheme = "HTTPS"
			// 证书与私钥由 TLSConfig.GetCertificate 提供（空文件名走内存回调）
			serveErr = srv.ListenAndServeTLS(``, ``)
		} else {
			serveErr = srv.ListenAndServe()
		}
		logger.Info(scheme+" 服务启动", zap.String("addr", addr))
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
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
	shutdownErr := srv.Shutdown(ctx)
	// 连接已排空：等「创建节点后立即探活」这类后台写入收尾——它们落库在
	// 上游节点表，库先关就会报 database is closed / 库锁没放。
	if s.Upstream != nil && !s.Upstream.WaitAsync(upsvc.AsyncProbeDrainTimeout) {
		logger.Warn(`上游异步探活未在超时内结束，直接退出`)
	}
	// 等审计日志把最后几条异步写入落库（操作日志尽力而为，
	// 但「关机前后的那次改动没留痕」恰恰是事后最想查的）
	operationlog.Svc().Close()
	return shutdownErr
}

// healthz 健康检查（标准信封：探针只看 HTTP 200，前端 probe 额外校验 data.status）。
func healthz(c *gin.Context) {
	response.OK(c, gin.H{"status": "ok", "time": time.Now().Unix()})
}
