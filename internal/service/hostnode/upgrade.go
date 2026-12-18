// upgrade.go 主节点侧：节点 agent 升级状态的检查与升级指令的下发。
//
// 职责边界（刻意如此划分）：
//   - 升级**执行**在节点侧（复用节点自己的升级服务），主节点不传升级包、
//     不碰节点的二进制；节点用自己的更新通道、代理与制品源下载，与「人在节点上
//     点升级」完全等价；
//   - 主节点只做「问状态 → 缓存到节点记录 → 批量下发指令 → 汇总结果」。
//
// 可升级性判定口径见 model/hostnode/Upgrade.go 顶部说明。
package hostnode

import (
	"errors"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// opCheckUpgrade / opPushUpgrade 批量操作名称（日志中标识这批在干什么）。
const (
	opCheckUpgrade = `检查更新`
	opPushUpgrade  = `下发升级`
)

// upgradeConcurrency 批量检查 / 批量升级的并发上限。
//
// 上限的必要性：每次检查都会让节点去访问一次发布源，节点数量多时全量并发
// 既打满出口带宽，也容易触发对端限流；升级下发同理（节点侧要立刻开始下载）。
const upgradeConcurrency = 8

// errNodeOffline 目标节点不在线（下发指令前的预判，不发起网络调用）。
var errNodeOffline = errors.New(`节点不在线，已跳过`)

// CheckUpgrade 检查单个节点的升级状态，并把结果缓存到节点记录。
func (s *Service) CheckUpgrade(uuid string) (*hostnodedata.UpgradeView, error) {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return nil, err
	}
	return s.fetchUpgrade(node)
}

// CheckUpgradeAll 并发检查全部在线节点的升级状态。
//
// 只查在线节点：离线节点的请求必然超时，白等一轮没有任何信息增量。
func (s *Service) CheckUpgradeAll() *hostnodedata.BatchUpgradeResult {
	return s.checkUpgradeAll(nil)
}

// checkUpgradeAll 带逐节点进度回调的批量检查更新（后台任务使用）。
func (s *Service) checkUpgradeAll(onProgress func(done, total int)) *hostnodedata.BatchUpgradeResult {
	nodes, _, err := s.repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil {
		logger.Error(`批量检查节点更新失败：读取节点列表出错`, zap.Error(err))
		return &hostnodedata.BatchUpgradeResult{Items: []hostnodedata.BatchUpgradeItem{}}
	}
	return runUpgradeBatchWithProgress(opCheckUpgrade, onlineNodes(nodes), func(node *hostnodedata.HostNode) error {
		_, err := s.fetchUpgrade(node)
		return err
	}, onProgress)
}

// StartUpgrade 向单个节点下发升级指令。
func (s *Service) StartUpgrade(uuid string, restart bool) (*hostnodedata.UpgradeView, error) {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return nil, err
	}
	return s.pushUpgrade(node, restart)
}

// StartUpgradeBatch 批量下发升级指令。
//
// 目标选择（in.Uuids 为空表示「自动挑选」）：
//   - 显式指定 uuids：按 uuid 逐个取；节点不存在或不在线都**如实报失败**，
//     不静默跳过——用户既然点名了这几台，就必须知道哪台没动；
//   - 未指定：只取「在线且缓存显示可升级」的节点。没检查过的节点不会被顺带升级，
//     避免「点一次批量更新，把一堆没验证过的机器全重启了」。
func (s *Service) StartUpgradeBatch(in *hostnodedata.UpgradeInput) (*hostnodedata.BatchUpgradeResult, error) {
	return s.startUpgradeBatch(in, nil)
}

// startUpgradeBatch 带逐节点进度回调的批量下发升级指令（后台任务使用）。
func (s *Service) startUpgradeBatch(in *hostnodedata.UpgradeInput, onProgress func(done, total int)) (*hostnodedata.BatchUpgradeResult, error) {
	restart := in != nil && in.Restart
	result := &hostnodedata.BatchUpgradeResult{Items: []hostnodedata.BatchUpgradeItem{}}
	targets := make([]*hostnodedata.HostNode, 0)
	if in != nil && len(in.Uuids) > 0 {
		for _, uuid := range in.Uuids {
			node, err := s.loadEntity(uuid)
			if err != nil {
				result.Items = append(result.Items, hostnodedata.BatchUpgradeItem{
					Uuid: uuid, Name: uuid, Success: false, Message: `节点不存在`,
				})
				continue
			}
			targets = append(targets, node)
		}
	} else {
		nodes, _, err := s.repo.List(&hostnodedata.QueryRequest{Size: -1})
		if err != nil {
			return nil, err
		}
		for _, node := range onlineNodes(nodes) {
			if node.Upgradable {
				targets = append(targets, node)
			}
		}
	}
	if len(targets) == 0 && len(result.Items) == 0 {
		// 没有目标不是「成功处理了 0 台」，而是前提未满足
		return nil, berrors.ErrInvalidInput
	}
	result.Items = append(result.Items, runUpgradeBatchWithProgress(opPushUpgrade, targets, func(node *hostnodedata.HostNode) error {
		if strings.Compare(node.Status, hostnodedata.StatusOnline) != 0 {
			return errNodeOffline
		}
		_, err := s.pushUpgrade(node, restart)
		return err
	}, onProgress).Items...)
	result.Total = len(result.Items)
	for _, item := range result.Items {
		if item.Success {
			result.Succeeded++
			continue
		}
		result.Failed++
	}
	return result, nil
}

// fetchUpgrade 向节点要一次升级状态并回写缓存列。
func (s *Service) fetchUpgrade(node *hostnodedata.HostNode) (*hostnodedata.UpgradeView, error) {
	remote := nodeagentdata.UpgradeView{}
	if err := s.agentGet(node, `/upgrade`, &remote); err != nil {
		return nil, err
	}
	checkedAt := util.ToUint(time.Now().Unix())
	s.cacheUpgrade(node, &remote, checkedAt)
	return upgradeViewOf(node, &remote, checkedAt), nil
}

// pushUpgrade 向节点下发升级指令并回写缓存列。
func (s *Service) pushUpgrade(node *hostnodedata.HostNode, restart bool) (*hostnodedata.UpgradeView, error) {
	remote := nodeagentdata.UpgradeView{}
	payload := nodeagentdata.UpgradeRequest{Restart: restart}
	if err := s.agentPost(node, `/upgrade`, payload, &remote); err != nil {
		return nil, err
	}
	checkedAt := util.ToUint(time.Now().Unix())
	s.cacheUpgrade(node, &remote, checkedAt)
	return upgradeViewOf(node, &remote, checkedAt), nil
}

// cacheUpgrade 把节点自报的升级状态回写到节点记录（下次判定的依据）。
//
// 回写失败不改变本次返回结果（本次结果来自节点实时响应），但**必须记日志**：
// 这一列是「批量升级自动挑目标」的数据源，写不进去会让「可升级」状态一直停留在
// 上一次的结论上，用户看到的是「检查过了但状态没变」，服务端却毫无线索。
func (s *Service) cacheUpgrade(node *hostnodedata.HostNode, remote *nodeagentdata.UpgradeView, checkedAt uint) {
	if err := s.repo.UpdateUpgrade(node.Uuid, remote.LatestVersion, remote.Upgradable, checkedAt); err != nil {
		logger.Warn(`节点升级状态缓存回写失败`,
			zap.String(`node_uuid`, node.Uuid),
			zap.String(`node_name`, node.Name),
			zap.Bool(`upgradable`, remote.Upgradable),
			zap.Error(err))
	}
}

// upgradeViewOf 把节点自报结果与本地节点信息拼成视图。
func upgradeViewOf(node *hostnodedata.HostNode, remote *nodeagentdata.UpgradeView, checkedAt uint) *hostnodedata.UpgradeView {
	return &hostnodedata.UpgradeView{
		Uuid:           node.Uuid,
		Name:           node.Name,
		CurrentVersion: remote.CurrentVersion,
		LatestVersion:  remote.LatestVersion,
		HasUpdate:      remote.HasUpdate,
		Ignored:        remote.Ignored,
		Upgradable:     remote.Upgradable,
		Method:         remote.Method,
		Message:        remote.Message,
		Restartable:    remote.Restartable,
		Pending:        remote.Pending,
		Running:        remote.Running,
		CheckedAt:      checkedAt,
	}
}

// onlineNodes 过滤出在线节点。
func onlineNodes(nodes []*hostnodedata.HostNode) []*hostnodedata.HostNode {
	out := make([]*hostnodedata.HostNode, 0, len(nodes))
	for _, node := range nodes {
		if strings.EqualFold(node.Status, hostnodedata.StatusOnline) {
			out = append(out, node)
		}
	}
	return out
}

// runUpgradeBatchWithProgress 并发对目标节点执行 action，汇总逐节点结果。
//
// 并发上限在**派发前**用信号量拦住（而不是启动后再排队），
// 保证任何时刻真正在跑的节点调用不超过 upgradeConcurrency。
//
// op 为操作名（检查更新 / 下发升级），用于日志归类：批量失败时前端只展示前几条
// 明细，服务端需要一份完整可检索的记录——「哪几台没成功、报的什么错」在用户关掉
// 页面之后就再也查不到了。
//
// 额外在每台节点处理完成后回调已完成数量，供后台任务驱动进度条。
func runUpgradeBatchWithProgress(op string, nodes []*hostnodedata.HostNode, action func(*hostnodedata.HostNode) error,
	onProgress func(done, total int)) *hostnodedata.BatchUpgradeResult {
	result := &hostnodedata.BatchUpgradeResult{
		Total: len(nodes),
		Items: make([]hostnodedata.BatchUpgradeItem, 0, len(nodes)),
	}
	if len(nodes) == 0 {
		return result
	}
	sem := make(chan struct{}, upgradeConcurrency)
	var mu sync.Mutex
	var wg sync.WaitGroup
	completed := 0
	total := len(nodes)
	for _, node := range nodes {
		wg.Add(1)
		sem <- struct{}{}
		go func(n *hostnodedata.HostNode) {
			defer wg.Done()
			defer func() { <-sem }()
			item := hostnodedata.BatchUpgradeItem{Uuid: n.Uuid, Name: n.Name, Success: true, Message: `已下发`}
			if err := action(n); err != nil {
				item.Success = false
				item.Message = err.Error()
			}
			mu.Lock()
			result.Items = append(result.Items, item)
			completed++
			done := completed
			mu.Unlock()
			if onProgress != nil {
				onProgress(done, total)
			}
		}(node)
	}
	wg.Wait()
	failedNames := make([]string, 0)
	for _, item := range result.Items {
		if item.Success {
			result.Succeeded++
			continue
		}
		result.Failed++
		failedNames = append(failedNames, item.Name)
	}
	if result.Failed > 0 {
		logger.Warn(`节点批量操作存在失败项`,
			zap.String(`op`, op),
			zap.Int(`total`, result.Total),
			zap.Int(`failed`, result.Failed),
			zap.Strings(`failed_nodes`, failedNames))
		return result
	}
	// 成功也留一行：事后要能回答「什么时候批量升级过哪几台」
	logger.Info(`节点批量操作完成`,
		zap.String(`op`, op), zap.Int(`succeeded`, result.Succeeded))
	return result
}
