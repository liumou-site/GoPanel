// join.go 本机「接入哪台主节点」的编排（只填地址，不再粘贴令牌）。
//
// 两个入口做的是同一件事，共用这里的一套语义：
//
//	面板「本机接入」表单          PUT /api/nodeagent/self
//	子节点上执行的接入命令         gopanel -node-join=<地址>
//
// 存储：地址（明文）与申请信息（申请凭据加密）落在 gopanel_kv 的 nodeagent 组下，
// 见 internal/model/nodeagent 的 KVKey* 常量。API Key 由主节点审批通过后下发。
package nodeagent

import (
	"net/url"
	"strings"

	"go.uber.org/zap"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
)

// SetJoin 保存主节点访问地址并返回规范化后的地址（后续据此提交接入申请）。
//
// 地址必须是 http/https 且带主机：一旦写进来一个不可用的地址，节点会静默地
// 一直连不上主节点，因此这里严格拒收。
func (s *Service) SetJoin(master string) (string, error) {
	normalized, err := normalizeMaster(master)
	if err != nil {
		logger.Warn(`本机接入被拒：主节点地址非法`,
			zap.String(`master`, master), zap.Error(err))
		return ``, err
	}
	if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyMaster, normalized, `text`); err != nil {
		return ``, err
	}
	logger.Info(`已保存主节点地址`, zap.String(`master`, normalized))
	return normalized, nil
}

// Master 已配置的主节点访问地址；未配置返回空串。
func (s *Service) Master() (string, error) {
	value, ok, err := s.kv.GetValue(nodeagentdata.KVType, nodeagentdata.KVKeyMaster)
	if err != nil {
		return ``, err
	}
	if !ok {
		return ``, nil
	}
	return strings.TrimSpace(value), nil
}

// Leave 解除接入：清除 API Key、节点 UUID、申请信息与主节点地址（幂等）。
//
// 清除后本机立即停止响应任何主节点的 /api/agent/* 请求。
// 注意：主节点侧对应的节点记录与 API Key 不会被本动作删除，
// 需要主节点管理员删除节点（Key 随节点一并失效）。
func (s *Service) Leave() error {
	if err := s.dropCredentials(); err != nil {
		return err
	}
	// 主动断开出站隧道：凭据已清，不留半挂的连接在主节点侧继续为它服务
	s.closeTunnel()
	for _, key := range []string{
		nodeagentdata.KVKeyApplyUuid,
		nodeagentdata.KVKeyApplySecret,
		nodeagentdata.KVKeyApplyStatus,
		nodeagentdata.KVKeyMaster,
	} {
		if err := s.kv.DeleteValue(nodeagentdata.KVType, key); err != nil {
			return err
		}
	}
	return nil
}

// normalizeMaster 规范化并校验主节点地址：补 protocol 判断、去掉尾部斜杠。
func normalizeMaster(master string) (string, error) {
	value := strings.TrimSpace(master)
	if strings.Compare(value, ``) == 0 {
		return ``, berrors.ErrInvalidInput
	}
	parsed, err := url.Parse(value)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return ``, berrors.ErrInvalidInput
	}
	switch strings.ToLower(parsed.Scheme) {
	case `http`, `https`:
	default:
		return ``, berrors.ErrInvalidInput
	}
	return strings.TrimRight(value, `/`), nil
}
