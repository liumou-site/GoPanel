// session.go 会话服务：把「在线注册表」与「持久化留痕」编排在一起。
//
// 分层约定：本层只调用仓储（repository）访问数据库，绝不直接持有 DB 实例；
// LiveSession 的运行态读写在内存注册表中完成。
package bastion

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sesrepo "cnb.cool/liumou178/GoPanel/internal/repository/bastionsession"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// 会话相关错误哨兵
var (
	// ErrSessionNotFound 会话记录不存在
	ErrSessionNotFound = errors.New(`会话记录不存在`)
	// ErrSessionOffline 会话已结束或不在线
	ErrSessionOffline = errors.New(`会话已结束`)
)

// sessionErrMsgMax 会话失败原因落库长度上限（与模型列宽一致）
const sessionErrMsgMax = 500

// SessionOpenInput 会话建立入参（由终端流程组装，不含任何凭据）。
type SessionOpenInput struct {
	HostUuid string // 受管主机 UUID
	HostName string // 主机显示名称
	HostAddr string // 主机连接地址
	Account  string // 面板登录账号
	Username string // 远端 SSH 登录用户名
	ClientIP string // 发起连接的客户端 IP
	Protocol string // 接入协议（ssh / telnet）
}

// SessionService 会话服务。
type SessionService struct{}

// NewSessionService 构建会话服务。
func NewSessionService() *SessionService { return &SessionService{} }

// Open 建立会话：生成会话号 → 落库（online）→ 注册到内存注册表。
func (s *SessionService) Open(in *SessionOpenInput) (*LiveSession, error) {
	if in == nil || strings.Compare(in.HostUuid, ``) == 0 {
		return nil, ErrInvalidInput
	}
	sessionID, err := newSessionID()
	if err != nil {
		return nil, err
	}
	live := NewLiveSession(sessionID, in)
	m := &bastiondata.Session{
		SessionId: sessionID,
		HostUuid:  in.HostUuid,
		HostName:  in.HostName,
		HostAddr:  in.HostAddr,
		Account:   in.Account,
		Username:  in.Username,
		ClientIp:  in.ClientIP,
		Protocol:  live.Protocol,
		Status:    bastiondata.SessionStatusOnline,
		StartAt:   util.ToUint(live.StartedAt.Unix()),
	}
	if err := sesrepo.New().Create(m); err != nil {
		logger.Error(`登记堡垒机会话失败`,
			zap.String(`host_uuid`, in.HostUuid), zap.String(`username`, in.Username), zap.Error(err))
		return nil, err
	}
	onlineSessions.Add(live)
	logger.Info(`堡垒机会话已建立`,
		zap.String(`session_id`, sessionID), zap.String(`host_uuid`, in.HostUuid),
		zap.String(`host`, in.HostAddr), zap.String(`username`, in.Username))
	return live, nil
}

// Finish 结束会话：注销内存 → 关闭录制 → 回写数据库。
// 幂等：重复结束同一条记录不报错；会话记录不存在时返回 ErrSessionNotFound。
func (s *SessionService) Finish(sessionID, closeBy, errMsg string) error {
	id := strings.TrimSpace(sessionID)
	if strings.Compare(id, ``) == 0 {
		return ErrInvalidInput
	}
	live := onlineSessions.Remove(id)
	m := &bastiondata.Session{
		SessionId: id,
		Status:    bastiondata.SessionStatusClosed,
		CloseBy:   closeBy,
		ErrMsg:    truncateText(errMsg, sessionErrMsgMax),
		EndAt:     util.ToUint(time.Now().Unix()),
	}
	if live != nil {
		if rec := live.Recorder(); rec != nil {
			if err := rec.Close(); err != nil {
				logger.Warn(`关闭会话录制器失败`, zap.String(`session_id`, id), zap.Error(err))
			}
			m.ReplayPath = rec.Path()
			m.ReplaySize = rec.Size()
		}
		// 通知旁观者与终端主循环
		live.Close(closeBy)
	}
	if err := sesrepo.New().Finish(m); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return ErrSessionNotFound
		}
		logger.Error(`回写堡垒机会话结束信息失败`, zap.String(`session_id`, id), zap.Error(err))
		return err
	}
	logger.Info(`堡垒机会话已结束`, zap.String(`session_id`, id),
		zap.String(`close_by`, closeBy), zap.Int64(`replay_size`, m.ReplaySize))
	return nil
}

// CloseStaleOnline 进程启动时清理上次异常退出残留的在线会话。
func (s *SessionService) CloseStaleOnline() {
	onlineSessions.Reset()
	affected, err := sesrepo.New().CloseAllOnline(bastiondata.CloseByError, `服务重启，会话已中断`)
	if err != nil {
		logger.Warn(`清理残留在线会话失败`, zap.Error(err))
		return
	}
	if affected > 0 {
		logger.Info(`已清理残留在线会话`, zap.Int64(`count`, affected))
	}
}

// newSessionID 生成 32 位十六进制会话号。
func newSessionID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ``, err
	}
	return hex.EncodeToString(buf), nil
}

// truncateText 按字节上限截断文本（避免落库超长被数据库拒绝）。
func truncateText(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	runes := []rune(s)
	for len(string(runes)) > max && len(runes) > 0 {
		runes = runes[:len(runes)-1]
	}
	return string(runes)
}
