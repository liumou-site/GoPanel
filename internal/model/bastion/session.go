// session.go 堡垒机会话记录实体与领域枚举。
//
// 一条记录对应一次「面板代用户发起」的 SSH 会话：
//   - 终端建立时登记（Status=online，EndAt=0）；
//   - 断开时回写结束时间、结束方式与失败原因；
//   - 录制文件路径与大小一并记录，供回放与清理任务使用。
//
// 会话记录只保存「谁、何时、连了哪台机、用了哪个账号」，不保存任何凭据。
package bastion

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/pagination"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// 会话状态取值
const (
	// SessionStatusOnline 会话进行中
	SessionStatusOnline = `online`
	// SessionStatusClosed 会话已结束
	SessionStatusClosed = `closed`
)

// 会话结束方式取值（CloseBy）
const (
	// CloseBySelf 用户主动断开（关闭浏览器标签 / 终端退出）
	CloseBySelf = `self`
	// CloseByAdmin 管理员强制下线
	CloseByAdmin = `admin`
	// CloseByIdle 空闲超时自动断开
	CloseByIdle = `idle`
	// CloseByError 连接异常中断
	CloseByError = `error`
)

// 会话协议取值（当前仅支持 SSH）
const (
	// ProtocolSSH SSH 协议
	ProtocolSSH = `ssh`
)

// Session 堡垒机会话记录。
type Session struct {
	Id         uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                  // 主键ID
	SessionId  string `gorm:"column:session_id;size:64;uniqueIndex" json:"session_id" xml:"session_id"` // 会话唯一标识（随机 hex）
	HostUuid   string `gorm:"column:host_uuid;size:36;index" json:"host_uuid" xml:"host_uuid"`          // 目标主机 UUID
	HostName   string `gorm:"column:host_name;size:100" json:"host_name" xml:"host_name"`               // 目标主机名称（冗余，便于主机删除后仍可读）
	HostAddr   string `gorm:"column:host_addr;size:255" json:"host_addr" xml:"host_addr"`               // 目标地址 host:port
	Account    string `gorm:"column:account;size:100" json:"account" xml:"account"`                     // 目标机登录账号
	Username   string `gorm:"column:username;size:100;index" json:"username" xml:"username"`            // 面板操作者
	ClientIp   string `gorm:"column:client_ip;size:64" json:"client_ip" xml:"client_ip"`                // 发起连接的客户端 IP
	Protocol   string `gorm:"column:protocol;size:20" json:"protocol" xml:"protocol"`                   // 协议（当前固定 ssh）
	Status     string `gorm:"column:status;size:20;index" json:"status" xml:"status"`                   // online / closed
	CloseBy    string `gorm:"column:close_by;size:20" json:"close_by" xml:"close_by"`                   // 结束方式：self / admin / idle / error
	ErrMsg     string `gorm:"column:err_msg;size:500" json:"err_msg" xml:"err_msg"`                     // 异常结束原因
	ReplayPath string `gorm:"column:replay_path;size:500" json:"replay_path" xml:"replay_path"`         // 录制文件相对路径（空表示未录制）
	ReplaySize int64  `gorm:"column:replay_size" json:"replay_size" xml:"replay_size"`                  // 录制文件字节数
	StartAt    uint   `gorm:"column:start_at;index" json:"start_at" xml:"start_at"`                     // 会话开始时间（Unix 秒）
	EndAt      uint   `gorm:"column:end_at" json:"end_at" xml:"end_at"`                                 // 会话结束时间（Unix 秒，0 表示未结束）
	Created    uint   `gorm:"column:created" json:"created" xml:"created"`                              // 创建时间（Unix 秒）
	Updated    uint   `gorm:"column:updated" json:"updated" xml:"updated"`                              // 更新时间（Unix 秒）
}

// TableName 表名
func (Session) TableName() string { return `bastion_session` }

// Duration 会话时长（秒）；未结束时返回 0
func (m *Session) Duration() int64 {
	if m.StartAt == 0 || m.EndAt < m.StartAt {
		return 0
	}
	return util.ToInt64(m.EndAt - m.StartAt)
}

// IsOnline 会话是否仍在进行中
func (m *Session) IsOnline() bool { return strings.EqualFold(m.Status, SessionStatusOnline) }

// SessionQuery 会话记录查询参数
type SessionQuery struct {
	SessionId string `json:"session_id" form:"session_id"` // 会话ID
	HostUuid  string `json:"host_uuid" form:"host_uuid"`   // 主机UUID
	Username  string `json:"username" form:"username"`     // 用户名
	Status    string `json:"status" form:"status"`         // 状态
	Keyword   string `json:"keyword" form:"keyword"`       // 主机名 / 地址 / 账号 / 操作者 模糊匹配
	From      uint   `json:"from" form:"from"`             // 开始时间下限（Unix 秒，含）
	To        uint   `json:"to" form:"to"`                 // 开始时间上限（Unix 秒，含）
	Page      int    `json:"page" form:"page"`             // 页
	Size      int    `json:"size" form:"size"`             // 大小
}

// Normalize 规范化分页参数（Size<0 表示不分页）
func (q *SessionQuery) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	q.Size = pagination.ClampSize(q.Size, 20)
}
