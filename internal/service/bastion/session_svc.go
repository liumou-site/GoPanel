// session_svc.go 会话服务的包级入口（handler 层只与本层交互，不直接触碰仓储）。
package bastion

import (
	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	"go.uber.org/zap"
)

// SessionSvc 堡垒机会话服务（单例）
var SessionSvc = NewSessionService()

// BastionSessionList 分页查询历史会话。
func BastionSessionList(query *bastiondata.SessionQuery) ([]*SessionView, int64, error) {
	return SessionSvc.List(query)
}

// BastionSessionOnline 在线会话列表（来自内存注册表）。
func BastionSessionOnline() []*SessionView { return SessionSvc.Online() }

// BastionSessionGet 查询会话详情。
func BastionSessionGet(sessionID string) (*SessionView, error) {
	return SessionSvc.Get(sessionID)
}

// BastionSessionClose 管理员强制下线。
func BastionSessionClose(sessionID string) error {
	if err := SessionSvc.ForceClose(sessionID); err != nil {
		return err
	}
	logger.Info(`强制下线堡垒机会话成功`, zap.String(`session_id`, sessionID))
	return nil
}

// BastionSessionReplayPath 返回会话录制文件相对路径。
func BastionSessionReplayPath(sessionID string) (string, error) {
	return SessionSvc.ReplayPath(sessionID)
}

// BastionCloseStaleSessions 进程启动时清理残留的在线会话（服务启动流程调用）。
func BastionCloseStaleSessions() { SessionSvc.CloseStaleOnline() }

// BastionBootstrap 堡垒机启动初始化：
// 确保凭据主密钥可用（缺失时生成随机密钥文件），并清理上次异常退出残留的在线会话。
func BastionBootstrap() {
	if err := secret.EnsureMasterKey(); err != nil {
		logger.Error(`凭据主密钥初始化失败（堡垒机与 DNS 凭据加解密将不可用）`, zap.Error(err))
	} else {
		_, keyID := secret.ActiveKey()
		logger.Info(`凭据主密钥已就绪`, zap.String(`key_id`, keyID))
	}
	BastionCloseStaleSessions()
	// 预置敏感命令规则（仅首次启动播种，默认不启用）；功能关闭时不做无谓写入
	if FeatureEnabled() {
		CommandRuleSeed()
	}
}
