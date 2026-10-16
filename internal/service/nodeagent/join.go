// join.go 本机「接入哪台主节点」的编排（地址 + 令牌）。
//
// 两个入口做的是同一件事，共用这里的一套语义：
//
//	面板「本机接入」表单          PUT /api/nodeagent/self
//	子节点上执行的注册命令         gopanel -node-join=<地址> -node-token=<令牌>
//
// 存储：地址（明文）与令牌（密文）分别落在 nging_kv 的 nodeagent 组下，
// 见 internal/model/nodeagent 的 KVKey / KVKeyMaster。
package nodeagent

import (
	"net/url"
	"strings"

	"go.uber.org/zap"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"
)

// SetJoin 保存主节点接入信息（地址 + 令牌），覆盖既有接入。
//
// 地址必须是 http/https 且带主机：注册命令把浏览器当前访问地址直接写进命令，
// 一旦写进来一个不可用的地址，节点会静默地一直连不上主节点，因此这里严格拒收。
func (s *Service) SetJoin(master, token string) error {
	normalized, err := normalizeMaster(master)
	if err != nil {
		logger.Warn(`本机接入被拒：主节点地址非法`,
			zap.String(`master`, master), zap.Error(err))
		return err
	}
	if err := s.saveToken(token); err != nil {
		return err
	}
	if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyMaster, normalized, `text`); err != nil {
		return err
	}
	// 接入是「本机开始接受某台主节点管理」的状态变更：此后 /api/agent/* 的放行
	// 依据全部来自这一刻写入的令牌，必须留痕。地址不是凭据，可以记；**令牌明文不记**。
	logger.Info(`本机已接入主节点`, zap.String(`master`, normalized))
	return nil
}

// Master 已接入的主节点访问地址；未接入返回空串。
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

// Leave 解除接入：清除令牌与主节点地址（幂等）。
// 清除后本机立即停止响应任何主节点的 /api/agent/* 请求。
func (s *Service) Leave() error {
	if err := s.dropToken(); err != nil {
		return err
	}
	return s.kv.DeleteValue(nodeagentdata.KVType, nodeagentdata.KVKeyMaster)
}

// normalizeMaster 规范化并校验主节点地址：补 protocol 判断、去掉尾部斜杠。
func normalizeMaster(master string) (string, error) {
	value := strings.TrimSpace(master)
	if value == `` {
		return ``, berrors.ErrInvalidInput
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == `` {
		return ``, berrors.ErrInvalidInput
	}
	switch strings.ToLower(parsed.Scheme) {
	case `http`, `https`:
	default:
		return ``, berrors.ErrInvalidInput
	}
	return strings.TrimRight(value, `/`), nil
}
