// upgrade_task.go 主机节点批量检查更新 / 批量下发升级的后台任务化。
//
// 为什么任务化：批量操作要对每个节点发起一次 agent 请求（并发上限 8），
// 节点数量多或部分节点网络差时整体耗时可达分钟级；同步接口下用户要么盯着
// 转圈的按钮，要么刷新页面后结果就丢了。改为后台任务：接口立即返回任务 ID，
// 逐节点结果写入任务日志，摘要写入任务结果，事后可追溯。
//
// 注意：批量执行体不感知上下文取消，因此不开放强制终止；
// 检查与下发各自固定资源键，同时只允许一个批量任务。
package hostnode

import (
	"context"
	"fmt"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// logBatchResult 把批量结果逐节点写入任务日志，并生成摘要。
func logBatchResult(r *tasksvc.Runner, result *hostnodedata.BatchUpgradeResult) string {
	for _, item := range result.Items {
		if item.Success {
			r.Logf(`✔ %s：%s`, item.Name, item.Message)
			continue
		}
		r.Logf(`✘ %s：%s`, item.Name, item.Message)
	}
	return fmt.Sprintf(`共 %d 台：成功 %d 台，失败 %d 台`, result.Total, result.Succeeded, result.Failed)
}

// CheckUpgradeAllTask 创建「批量检查节点更新」后台任务，立即返回任务 ID。
func (s *Service) CheckUpgradeAllTask() (string, error) {
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeHostNode,
		Operate:      taskdata.OperateNodeUpgradeCheck,
		Name:         `批量检查节点更新`,
		ResourceUuid: `hostnode-upgrade-check`,
	}, tasksvc.Step{Name: `并发检查在线节点`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		result := s.checkUpgradeAll(r.SetStepProgress)
		r.SetResult(`检查完成，%s`, logBatchResult(r, result))
		return nil
	}})
}

// StartUpgradeBatchTask 创建「批量下发升级指令」后台任务，立即返回任务 ID。
// 目标筛选在创建任务前同步执行（读本地缓存，秒级）：没有符合条件的节点直接报错，
// 不必让用户去任务中心看失败原因。
func (s *Service) StartUpgradeBatchTask(in *hostnodedata.UpgradeInput) (string, error) {
	// 预检目标数量：复用 StartUpgradeBatch 的筛选口径但不执行下发
	if err := s.validateBatchTargets(in); err != nil {
		return ``, err
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeHostNode,
		Operate:      taskdata.OperateNodeUpgradePush,
		Name:         `批量下发节点升级指令`,
		ResourceUuid: `hostnode-upgrade-push`,
	}, tasksvc.Step{Name: `并发下发升级指令`, Fn: func(ctx context.Context, r *tasksvc.Runner) error {
		result, err := s.startUpgradeBatch(in, r.SetStepProgress)
		if err != nil {
			return err
		}
		r.SetResult(`指令下发完成，%s；节点在后台自行下载升级包，状态可在节点列表查看`, logBatchResult(r, result))
		return nil
	}})
}

// validateBatchTargets 批量下发前的目标预检：口径与 StartUpgradeBatch 一致
// （显式 uuids 逐个存在性校验；未指定时要求「在线且可升级」的节点非空）。
func (s *Service) validateBatchTargets(in *hostnodedata.UpgradeInput) error {
	nodes, _, err := s.repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil {
		return err
	}
	if in != nil && len(in.Uuids) > 0 {
		return nil // 显式指定时逐台校验交给执行步骤如实报失败
	}
	count := 0
	for _, node := range onlineNodes(nodes) {
		if node.Upgradable {
			count++
		}
	}
	if count == 0 {
		return berrors.ErrInvalidInput
	}
	return nil
}
