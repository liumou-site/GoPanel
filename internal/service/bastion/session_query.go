// session_query.go 会话的查询与干预（列表 / 详情 / 强制下线 / 录制定位）。
package bastion

import (
	"errors"
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sesrepo "cnb.cool/liumou178/GoPanel/internal/repository/bastionsession"

	"go.uber.org/zap"
)

// ErrReplayNotFound 会话没有可回放的录制文件
var ErrReplayNotFound = errors.New(`该会话没有录制文件`)

// List 分页查询历史会话记录。
func (s *SessionService) List(query *bastiondata.SessionQuery) ([]*SessionView, int64, error) {
	if query == nil {
		query = &bastiondata.SessionQuery{}
	}
	query.Normalize()
	rows, total, err := sesrepo.New().List(query)
	if err != nil {
		return nil, 0, err
	}
	return NewSessionViews(rows), total, nil
}

// Online 在线会话视图（来源为内存注册表，天然实时）。
func (s *SessionService) Online() []*SessionView {
	return NewLiveSessionViews(onlineSessions.List())
}

// Get 会话详情：优先读内存（在线会话），否则回落数据库留痕。
func (s *SessionService) Get(sessionID string) (*SessionView, error) {
	id := strings.TrimSpace(sessionID)
	if strings.Compare(id, ``) == 0 {
		return nil, ErrInvalidInput
	}
	if live, ok := onlineSessions.Get(id); ok {
		return NewLiveSessionView(live), nil
	}
	m, err := sesrepo.New().GetBySessionID(id)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}
	return NewSessionView(m), nil
}

// ForceClose 管理员强制下线：向在线会话投递关闭信号（结束流程仍由终端主循环统一收尾）。
func (s *SessionService) ForceClose(sessionID string) error {
	id := strings.TrimSpace(sessionID)
	if strings.Compare(id, ``) == 0 {
		return ErrInvalidInput
	}
	live, ok := onlineSessions.Get(id)
	if !ok {
		if _, err := sesrepo.New().GetBySessionID(id); err != nil {
			if errors.Is(err, berrors.ErrNotFound) {
				return ErrSessionNotFound
			}
			return err
		}
		return ErrSessionOffline
	}
	live.Close(bastiondata.CloseByAdmin)
	logger.Info(`管理员强制下线堡垒机会话`, zap.String(`session_id`, id))
	return nil
}

// ReplayPath 返回会话录制文件的相对路径；无录制时返回 ErrReplayNotFound。
func (s *SessionService) ReplayPath(sessionID string) (string, error) {
	id := strings.TrimSpace(sessionID)
	if strings.Compare(id, ``) == 0 {
		return ``, ErrInvalidInput
	}
	m, err := sesrepo.New().GetBySessionID(id)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return ``, ErrSessionNotFound
		}
		return ``, err
	}
	if strings.Compare(strings.TrimSpace(m.ReplayPath), ``) == 0 {
		return ``, ErrReplayNotFound
	}
	return m.ReplayPath, nil
}
