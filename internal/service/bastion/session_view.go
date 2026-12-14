// session_view.go 会话记录对外视图（统一历史记录与在线会话两种来源的字段）。
package bastion

import (
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// SessionView 会话记录视图。
type SessionView struct {
	SessionId  string `json:"session_id"`  // 会话唯一编号（32 位十六进制）
	HostUuid   string `json:"host_uuid"`   // 受管主机 UUID
	HostName   string `json:"host_name"`   // 主机显示名称
	HostAddr   string `json:"host_addr"`   // 主机连接地址
	Account    string `json:"account"`     // 面板登录账号
	Username   string `json:"username"`    // 远端 SSH 用户名
	ClientIP   string `json:"client_ip"`   // 客户端 IP
	Protocol   string `json:"protocol"`    // 接入协议
	Status     string `json:"status"`      // 会话状态 online / closed
	CloseBy    string `json:"close_by"`    // 关闭方式（user / admin / error）
	ErrMsg     string `json:"err_msg"`     // 异常结束原因
	HasReplay  bool   `json:"has_replay"`  // 是否存在录制回放文件
	ReplaySize int64  `json:"replay_size"` // 录制文件大小（字节）
	StartAt    uint   `json:"start_at"`    // 开始时间戳（秒）
	EndAt      uint   `json:"end_at"`      // 结束时间戳（秒）
	Duration   int64  `json:"duration"`    // 会话时长（秒）
	Online     bool   `json:"online"`      // 是否仍在线（来自内存注册表）
	Monitors   int    `json:"monitors"`    // 旁观人数（仅在线会话有意义）
	IdleSec    int64  `json:"idle_sec"`    // 空闲秒数（仅在线会话有意义）
}

// NewSessionView 由持久化记录构建视图。
func NewSessionView(m *bastiondata.Session) *SessionView {
	if m == nil {
		return nil
	}
	return &SessionView{
		SessionId:  m.SessionId,
		HostUuid:   m.HostUuid,
		HostName:   m.HostName,
		HostAddr:   m.HostAddr,
		Account:    m.Account,
		Username:   m.Username,
		ClientIP:   m.ClientIp,
		Protocol:   m.Protocol,
		Status:     m.Status,
		CloseBy:    m.CloseBy,
		ErrMsg:     m.ErrMsg,
		HasReplay:  strings.Compare(m.ReplayPath, ``) != 0,
		ReplaySize: m.ReplaySize,
		StartAt:    m.StartAt,
		EndAt:      m.EndAt,
		Duration:   m.Duration(),
		Online:     m.IsOnline(),
	}
}

// NewSessionViews 批量转换视图。
func NewSessionViews(rows []*bastiondata.Session) []*SessionView {
	out := make([]*SessionView, 0, len(rows))
	for _, m := range rows {
		out = append(out, NewSessionView(m))
	}
	return out
}

// NewLiveSessionView 由在线会话构建视图（含旁观人数与空闲时长）。
func NewLiveSessionView(live *LiveSession) *SessionView {
	if live == nil {
		return nil
	}
	return &SessionView{
		SessionId: live.SessionID,
		HostUuid:  live.HostUuid,
		HostName:  live.HostName,
		HostAddr:  live.HostAddr,
		Account:   live.Account,
		Username:  live.Username,
		ClientIP:  live.ClientIP,
		Protocol:  live.Protocol,
		Status:    bastiondata.SessionStatusOnline,
		StartAt:   util.ToUint(live.StartedAt.Unix()),
		Duration:  int64(live.Duration().Seconds()),
		Online:    true,
		Monitors:  live.MonitorCount(),
		IdleSec:   int64(live.IdleFor().Seconds()),
	}
}

// NewLiveSessionViews 批量转换在线会话视图。
func NewLiveSessionViews(items []*LiveSession) []*SessionView {
	out := make([]*SessionView, 0, len(items))
	for _, live := range items {
		out = append(out, NewLiveSessionView(live))
	}
	return out
}

// SessionOnlineListResult 在线会话列表响应。
type SessionOnlineListResult struct {
	List []*SessionView `json:"list"` // 在线会话
}
