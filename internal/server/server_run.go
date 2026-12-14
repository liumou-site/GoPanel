// server_run.go HTTP 服务的启动与优雅退出（信号处理 + 连接排空）。
// 与 server.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 引擎装配与路由注册见 server.go。
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"
	"cnb.cool/liuyi178/library/response"
)

// Run 启动 HTTP 服务并等待优雅退出信号。
// 收到 SIGINT/SIGTERM 后等待连接排空再退出。
//
// tlsConfig 非-nil 时端口以 HTTPS 直出（ListenAndServeTLS + GetCertificate
// 热加载，证书切换无需重启）；连接被 hijack 后不受超时约束，可安全配置。
func Run(s *Server, addr string, tlsConfig *tls.Config) error {
	srv := &http.Server{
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
	// 先绑定再 Serve：端口被占用 / 无权限绑定时当场报错并写日志。
	// 旧写法把「服务启动」日志放在 ListenAndServe 之后（那是阻塞调用，返回即意味着
	// 已经不再服务），容器里因此既看不到启动成功、也看不出绑定失败的原因。
	ln, err := net.Listen(`tcp`, addr)
	if err != nil {
		logger.Error(`HTTP 监听失败`,
			zap.String(`addr`, addr),
			zap.Error(err),
			zap.String(`hint`, "端口已被占用或当前用户无权绑定（容器内请用 1024 以上端口，并确认 ports 映射与进程内端口一致）"),
		)
		return err
	}
	scheme := "HTTP"
	if useTLS {
		scheme = "HTTPS"
	}
	logger.Info(scheme+` 服务已监听`, zap.String(`addr`, ln.Addr().String()))

	errCh := make(chan error, 1)
	go func() {
		var serveErr error
		if useTLS {
			// 证书与私钥由 TLSConfig.GetCertificate 提供（空文件名走内存回调）
			serveErr = srv.ServeTLS(ln, ``, ``)
		} else {
			serveErr = srv.Serve(ln)
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Error(`HTTP 服务异常退出`, zap.String(`addr`, ln.Addr().String()), zap.Error(serveErr))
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
	if shutdownErr != nil {
		logger.Warn(`HTTP 连接排空超时，仍有请求未结束`, zap.Error(shutdownErr))
	}
	logger.Info(`HTTP 服务已停止`, zap.String(`addr`, ln.Addr().String()))
	// 连接已排空：等「创建节点后立即探活」这类后台写入收尾——它们落库在
	// 上游节点表，库先关就会报 database is closed / 库锁没放。
	if s.Upstream != nil && !s.Upstream.WaitAsync(upsvc.AsyncProbeDrainTimeout) {
		logger.Warn(`上游异步探活未在超时内结束，直接退出`)
	}
	// GitHub 加速站点巡检同样可能写库：先停循环、再等单站异步探测收尾
	storesvc.StopSiteHealthLoop()
	if !storesvc.WaitSiteAsync(upsvc.AsyncProbeDrainTimeout) {
		logger.Warn(`加速站点异步探测未在超时内结束，直接退出`)
	}
	// 等审计日志把最后几条异步写入落库（操作日志尽力而为，
	// 但「关机前后的那次改动没留痕」恰恰是事后最想查的）
	operationlog.Svc().Close()
	return shutdownErr
}

// healthz 健康检查（标准信封：探针只看 HTTP 200，前端 probe 额外校验 data.status）。
func healthz(c *gin.Context) {
	response.Success(c, "操作成功", gin.H{"status": "ok", "time": time.Now().Unix()})
}
