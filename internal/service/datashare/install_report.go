// install_report.go 安装期一次性上报：把「安装状态」发给统计端。
//
// 触发点：-install 服务注册成功后调用一次（默认行为）。与常规上报（Reporter）
// 的差别：安装分支刻意不做完整启动——不读数据库、不初始化主日志、不启动
// 上报循环，所以这里不复用 Reporter，只发**最小安装状态**：
//
//	设备 ID（硬件指纹）+ install 事件 + 版本 / 通道 / 系统 / 架构 / 发行包
//
// 不带应用清单：安装期数据库尚未就绪（面板服务可能还没跑过首次迁移），
// 带空清单反而会把统计端已有的应用记录覆盖掉。时间不由客户端上报——
// 统计端以收到请求的时间记 first_at / last_seen。
//
// 可靠性口径：异步执行 + 5 秒超时——统计端不可达不能拖住安装命令，
// 也不能让 goroutine 长时间挂着；失败只写 service.log，不影响安装结果。
package datashare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	"go.uber.org/zap"
)

// installReportTimeout 安装期上报超时（包级 var 仅为可测性：单测调到毫秒级，
// 生产恒为 5 秒——比 Reporter 的 requestTimeout 短，因为安装命令要尽快结束）。
var installReportTimeout = 5 * time.Second

// ReportInstall 异步上报一次安装状态（install 事件，5 秒超时）。
//
// remote 为上报地址（调用方从进程配置 [statistics].remote_url 取；空串回落
// 官方统计端）；info 为构建期事实（版本 / 通道 / 发行包，由调用方注入——
// 本包不能 import bootstrap，见 runtime.go 的循环依赖说明）。
//
// 静默跳过的情形（都不影响安装结果）：
//   - 设备 ID 不可用（硬件标识全部读不到，见 install_id.go）；
//   - remote 解析后仍为空。
func ReportInstall(remote string, info BuildInfo) {
	installID := InstallID(DataDir)
	if strings.Compare(installID, ``) == 0 {
		logger.ServiceInfo(`安装状态上报跳过：设备 ID 不可用（硬件标识读取失败）`)
		return
	}
	remote = normalizeRemoteURL(remote)
	if strings.Compare(remote, ``) == 0 {
		remote = DefaultRemote()
	}
	if strings.Compare(remote, ``) == 0 {
		logger.ServiceInfo(`安装状态上报跳过：统计端地址为空`)
		return
	}

	payload := &statdata.ReportRequest{
		InstallID: installID,
		AppKey:    DefaultAppKey,
		Event:     statdata.EventInstall,
		Version:   info.Version,
		Channel:   info.Channel,
		OS:        runtimeGOOS(),
		Arch:      runtimeGOARCH(),
		Package:   info.Package,
	}

	go func() {
		if err := postInstallStatus(remote, payload, installReportTimeout); err != nil {
			logger.ServiceWarn(`安装状态上报未完成（不影响安装结果）`,
				zap.String(`remote`, remote),
				zap.String(`install_id`, maskInstallID(installID)),
				zap.Error(err),
			)
			return
		}
		logger.ServiceInfo(`安装状态已上报`,
			zap.String(`remote`, remote),
			zap.String(`install_id`, maskInstallID(installID)),
			zap.String(`version`, info.Version),
		)
	}()
}

// postInstallStatus 同步执行一次安装状态上报（带超时；调用方决定异步与否）。
func postInstallStatus(remote string, payload *statdata.ReportRequest, timeout time.Duration) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf(`构造上报内容失败: %w`, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, remote+`/api/statistics/report`, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf(`构造上报请求失败: %w`, err)
	}
	req.Header.Set(`Content-Type`, `application/json`)
	req.Header.Set(`User-Agent`, `GoPanel/`+payload.Version)

	httpc := &http.Client{Timeout: timeout}
	resp, err := httpc.Do(req)
	if err != nil || resp == nil {
		if err == nil {
			err = fmt.Errorf(`空响应`)
		}
		return fmt.Errorf(`连接统计端失败: %w`, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(`统计端返回 %d`, resp.StatusCode)
	}
	return nil
}
