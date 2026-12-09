// apply_watch.go 子节点侧审批结果的后台轮询。
//
// 审批结果靠子节点拉取：管理员在主节点点「同意」后，子节点要拿到 API Key
// 才算完成纳管（探测 / 隧道 / 反代全依赖它）。此前领取动作只发生在
// 「本机接入」页被打开时——无人值守的子节点永远等不到结果：主节点探测 401
// 显示离线、隧道建立不起来，纳管闭环断在最后一环。
//
// 本循环在存在未领取申请期间周期领取，拿到结论（approved / rejected）后
// 收敛退出；面板重启后仍有未领取的申请时同样恢复轮询。没有申请时零流量
// 待机（与隧道客户端的静默扫描同一口径）。
package nodeagent

import (
	"strings"
	"time"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
)

// applyPollInterval 审批结果轮询间隔。审批是低频事件，15s 足够「点完同意
// 半分钟内子节点自动上线」；做成变量供单测缩短。
var applyPollInterval = 15 * time.Second

// StartApplyWatcher 启动审批结果后台轮询（幂等，单例；同一进程内多次装配
// 面板实例时只保留最后一份，与 StartTunnel 同口径）。
func (s *Service) StartApplyWatcher() {
	s.applyOnce.Do(func() {
		go s.applyWatchLoop()
	})
}

// applyWatchLoop 轮询主循环：有未领取申请时周期调 RefreshApply，
// approved（Key 已落库，隧道客户端下一轮扫描即建连）或 rejected 后退出。
func (s *Service) applyWatchLoop() {
	for {
		time.Sleep(applyPollInterval)
		if strings.Compare(s.kvString(nodeagentdata.KVKeyApplyUuid), ``) == 0 {
			continue // 没有进行中的申请：待机
		}
		state, err := s.RefreshApply()
		if err != nil {
			// 主节点暂不可达属常态（网络抖动 / 主节点重启），告警留痕后继续等
			logger.Warn(`领取节点接入审批结果失败，稍后重试`, zap.Error(err))
			continue
		}
		if state == nil {
			continue
		}
		switch state.Status {
		case `approved`:
			// 状态值为主节点下发的协议串（单点定义见 hostnode 域 Apply 状态）
			logger.Info(`已领取节点接入审批结果，API Key 就绪，隧道将自动建立`)
			return
		case `rejected`:
			logger.Warn(`节点接入申请被主节点拒绝，停止轮询（可在本页重新提交申请）`)
			return
		}
		// pending：继续等下一轮
	}
}
