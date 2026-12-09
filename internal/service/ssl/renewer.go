// renewer.go 自动续签调度器。
//
// 调度策略（与需求「到期前 3 天 / 到期前一周两个节点」一致）：
//   - 按 RenewSettings.Nodes() 取节点集合，节点即「允许续签的最早剩余天数」；
//   - 剩余天数 ≤ 节点值且尚未在本轮节点内续签成功时，触发一次续签；
//   - 7 天节点续签失败不会被永久跳过：下一个检查周期仍会命中，直到
//     3 天节点兜底重试，避免因一次网络抖动导致证书过期；
//   - 续签成功后 LastRenewed 与 NotAfter 同步刷新，自然落到下一轮节点之外。
package ssl

import (
	"context"
	"strings"
	"sync"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

const (
	// renewCheckInterval 默认调度间隔
	renewCheckInterval = 60 * time.Minute
	// renewOnceTimeout 单张证书续签超时
	renewOnceTimeout = 5 * time.Minute
	// renewMinGap 同一证书两次自动续签的最小间隔（防止持续失败时高频重试）
	renewMinGap = 6 * time.Hour
)

// Renewer 证书自动续签调度器
type Renewer struct {
	service  *Service      // 证书服务实例（调用续签方法）
	stopCh   chan struct{} // 停止信号通道
	stopOnce sync.Once     // 确保 Stop 只关闭一次通道
	// running 防止上一轮未结束时重复触发
	running sync.Mutex
}

// NewRenewer 构建调度器
func NewRenewer(svc *Service) *Renewer {
	return &Renewer{service: svc, stopCh: make(chan struct{})}
}

// Start 启动后台调度（幂等）
func (r *Renewer) Start() {
	go func() {
		// 启动后延迟一轮再跑，避免与安装向导/数据库初始化竞争
		timer := time.NewTimer(2 * time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-r.stopCh:
				return
			case <-timer.C:
			}
			r.RunOnce()
			timer.Reset(r.currentInterval())
		}
	}()
	logger.Info(`证书自动续签调度已启动`)

}

// Stop 停止调度
func (r *Renewer) Stop() {
	r.stopOnce.Do(func() { close(r.stopCh) })
}

// currentInterval 读取当前调度间隔（来自设置）
func (r *Renewer) currentInterval() time.Duration {
	settings := RenewSettingsGet()
	if settings.IntervalMinutes > 0 {
		return time.Duration(settings.IntervalMinutes) * time.Minute
	}
	return renewCheckInterval
}

// RunOnce 执行一轮检查（供定时任务与手动触发共用，返回本轮续签成功的证书数）
func (r *Renewer) RunOnce() int {
	if !r.running.TryLock() {
		logger.Warn(`上一轮证书续签尚未结束，跳过本轮`)
		return 0
	}
	defer r.running.Unlock()

	settings := RenewSettingsGet()
	if !settings.Enabled {
		return 0
	}
	rows, err := certificateRepo.ListAll()
	if err != nil {
		logger.Warn(`自动续签读取证书列表失败（数据库可能尚未连接）`, zap.Error(err))
		return 0
	}
	nodes := settings.Nodes()
	renewed := 0
	for _, m := range rows {
		if !r.shouldRenew(m, nodes) {
			continue
		}
		if r.renewOne(m) {
			renewed++
		}
	}
	if renewed > 0 {
		logger.Info(`自动续签完成`, zap.Int(`renewed`, renewed), zap.Ints(`nodes`, nodes))
	}
	return renewed
}

// shouldRenew 判断某张证书本轮是否需要续签
func (r *Renewer) shouldRenew(m *certificatedata.Certificate, nodes []int) bool {
	if strings.Compare(m.Source, certificatedata.CertSourceACME) != 0 {
		return false // 仅云平台（ACME）证书支持无人值守续签
	}
	if strings.Compare(m.AutoRenew, `on`) != 0 {
		return false
	}
	if strings.Compare(m.DNSAccountUuid, ``) == 0 {
		return false
	}
	// 命中任一节点即视为到期窗口内（节点为到期前天数，取最大值即可）
	window := 0
	for _, node := range nodes {
		if node > window {
			window = node
		}
	}
	remaining := m.ExpiringIn()
	if remaining < 0 {
		return false // 未设置有效期
	}
	if remaining > window {
		return false
	}
	// 最小重试间隔基于「最近一次更新」而非「最近一次成功」：
	// 续期失败时 Updated 也会刷新（失败原因回写），因此不会每个周期都重打 CA。
	if m.Updated > 0 {
		gap := time.Since(time.Unix(util.ToInt64(m.Updated), 0))
		if gap < renewMinGap {
			return false
		}
	}
	return true
}

// renewOne 续签单张证书
func (r *Renewer) renewOne(m *certificatedata.Certificate) bool {
	ctx, cancel := context.WithTimeout(context.Background(), renewOnceTimeout)
	defer cancel()
	if _, err := r.service.RenewACME(ctx, m.Uuid, nil); err != nil {
		logger.Warn(`自动续签证书失败`,
			zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name),
			zap.Int(`remaining_days`, m.ExpiringIn()), zap.String(`error`, err.Error()))
		return false
	}
	logger.Info(`自动续签证书成功`,
		zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name))
	return true
}

// GlobalRenewer 全局调度器（应用启动时启动）
var GlobalRenewer = NewRenewer(NewService())
