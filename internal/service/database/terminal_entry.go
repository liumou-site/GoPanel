// terminal_entry.go 实例终端的对外入口：可用性探测与票据签发。
//
// 与 terminal.go（票据与参数）分开：这里回答的是「点这个按钮会发生什么」，
// 前端据此决定按钮可点、以及提示文案里写哪个客户端名。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// TerminalProbe 探测实例终端可用性与将使用的客户端。
//
// 本机容器：容器在运行即视为可用（客户端随镜像自带，无需在宿主机安装）。
// 宿主机/远程：宿主机装了对应客户端就自动登录，没装也能进 Shell
// （提示里说明「未找到客户端，已进入 Shell」）。
func (s *Service) TerminalProbe(uuid string) (*database.DBTerminalProbe, error) {
	item, err := s.repo.GetBy(&database.QueryRequest{Uuid: uuid})
	if err != nil || strings.Compare(item.Uuid, ``) == 0 {
		return nil, ErrNotFound
	}
	dbType := database.NormalizeType(item.Type)
	out := &database.DBTerminalProbe{Available: true}
	if !ValidTerminalType(dbType) {
		out.Available = false
		out.Message = `该数据库类型暂不支持终端`
		return out, nil
	}
	if strings.Compare(item.From, database.FromLocal) == 0 {
		out.Cli = containerCliName(dbType)
		return out, nil
	}
	if cli := hostCliPath(dbType); strings.Compare(cli, ``) != 0 {
		out.Cli = cli
		return out, nil
	}
	out.Message = `宿主机未安装 ` + containerCliName(dbType) + ` 客户端，将直接进入 Shell`
	return out, nil
}

// IssueTerminal 签发实例终端票据（凭据在此解密并随票据短暂保存）。
//
// req 里的 session_id 用于断线重连附着到既有 PTY；会话不存在、已结束或
// 属于别的实例时静默降级为新建会话（前端从首帧 session 控制消息拿新 ID）。
func (s *Service) IssueTerminal(uuid string, req *database.DBTerminalTicketRequest) (*database.DBTerminalTicket, error) {
	item, err := s.repo.GetBy(&database.QueryRequest{Uuid: uuid})
	if err != nil || strings.Compare(item.Uuid, ``) == 0 {
		return nil, ErrNotFound
	}
	dbType := database.NormalizeType(item.Type)
	if !ValidTerminalType(dbType) {
		return nil, ErrUnsupportedType
	}
	sessionID := ``
	if req != nil {
		sessionID = strings.TrimSpace(req.SessionID)
	}
	if strings.Compare(sessionID, ``) != 0 {
		live, ok := terminalSessions.Get(sessionID)
		if !ok || live == nil || strings.Compare(live.InstanceUuid, item.Uuid) != 0 || live.IsClosed() {
			sessionID = ``
		}
	}
	// 附着既有会话时凭据已保存在会话里，但仍需解出参数以完成实例校验与类型判定
	params, err := s.BuildTerminalParams(item)
	if err != nil {
		return nil, err
	}
	ticket, expires, err := IssueTerminalTicketForSession(params, sessionID)
	if err != nil {
		return nil, err
	}
	return &database.DBTerminalTicket{
		Ticket: ticket, Uuid: item.Uuid, Name: item.Name,
		Type: dbType, Cli: params.CliPath, ExpiresAt: expires, SessionID: sessionID,
	}, nil
}

// ValidTerminalType 该类型是否支持终端。
func ValidTerminalType(dbType string) bool {
	switch database.NormalizeType(dbType) {
	case database.TypeMySQL, database.TypePostgresql, database.TypeRedis, database.TypeMongodb:
		return true
	default:
		return false
	}
}
