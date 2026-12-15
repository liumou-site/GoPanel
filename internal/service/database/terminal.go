// terminal.go 数据库实例 Web 终端：一次性票据、命令行客户端选择与自动登录。
//
// 参考 1Panel 的「数据库 → 终端」入口：纳管的实例点一下就能进命令行，
// 用面板里保存的凭据自动登录，不用再手抄账号密码。
//
// 通道选择（以「凭据传得进去、不落 argv」为准）：
//   - 远程 TCP 实例：宿主机 PTY 直连。有对应命令行客户端（mysql/psql/redis-cli/
//     mongosh）时拉起客户端自动登录，密码经环境变量 / 临时配置文件传递；
//     客户端不可用时退化为 shell，密码仍只在环境变量里。
//   - 本机容器实例：docker exec 进容器（版本与实例一致、客户端随镜像自带），
//     密码经 exec 环境变量注入，不进 argv 也不在 `ps` 里出现。
//
// 宿主机安装（host）与远程实例走同一条 PTY 路径——对面板而言两者都只是
// 「一个可连的 TCP 地址」，区别仅在于前者固定连 127.0.0.1。
package database

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// 终端票据错误哨兵。
var (
	// ErrTerminalTicketInvalid 票据无效或已被使用
	ErrTerminalTicketInvalid = errors.New(`连接票据无效或已被使用`)
	// ErrTerminalTicketExpired 票据已过期
	ErrTerminalTicketExpired = errors.New(`连接票据已过期，请重新发起连接`)
)

const (
	// terminalTicketTTL 票据有效期（签发到建立 WS 的窗口期）
	terminalTicketTTL = 60 * time.Second
	// terminalTicketBytes 随机票据字节数（hex 编码后 64 字符）
	terminalTicketBytes = 32
)

// terminalTicket 票据内容（凭据在签发时已解好，WS 建连时不再回库解密）。
type terminalTicket struct {
	Expires   time.Time // 过期时刻
	Params    terminalParams
	SessionID string // 非空=重连附着到该会话；空=新建会话
}

var (
	terminalTicketMu sync.Mutex
	terminalTickets  = map[string]terminalTicket{}
)

// IssueTerminalTicket 为实例签发一次性终端票据（新建会话），返回票据与过期时间（Unix 秒）。
func IssueTerminalTicket(p *terminalParams) (string, int64, error) {
	return IssueTerminalTicketForSession(p, ``)
}

// IssueTerminalTicketForSession 签发一次性票据，可指定重连附着的会话号。
//
// WS 无法携带登录头，因此断线重连时由登录态票据端点重新签发一张新票据，
// 把 session_id 塞进票据；WS 侧凭它附着到保留的 PTY，票据仍是一次性 60s。
func IssueTerminalTicketForSession(p *terminalParams, sessionID string) (string, int64, error) {
	buf := make([]byte, terminalTicketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(terminalTicketTTL)
	terminalTicketMu.Lock()
	terminalTickets[token] = terminalTicket{
		Expires: expires, Params: *p, SessionID: strings.TrimSpace(sessionID),
	}
	// 顺带清理过期票据，避免长期运行下的内存增长
	now := time.Now()
	for key, ticket := range terminalTickets {
		if now.After(ticket.Expires) {
			delete(terminalTickets, key)
		}
	}
	terminalTicketMu.Unlock()
	return token, expires.Unix(), nil
}

// ConsumeTerminalTicket 核销票据（单次有效），返回终端启动参数。
func ConsumeTerminalTicket(token string) (*terminalParams, error) {
	params, _, err := ConsumeTerminalTicketFull(token)
	return params, err
}

// ConsumeTerminalTicketFull 核销票据并返回启动参数与重连目标会话号。
// 票据里带着明文密码，因此无论校验成败都会从表里摘掉，不留二次可用窗口。
func ConsumeTerminalTicketFull(token string) (*terminalParams, string, error) {
	token = strings.TrimSpace(token)
	if strings.Compare(token, ``) == 0 {
		return nil, ``, ErrTerminalTicketInvalid
	}
	terminalTicketMu.Lock()
	ticket, ok := terminalTickets[token]
	delete(terminalTickets, token)
	terminalTicketMu.Unlock()
	if !ok {
		return nil, ``, ErrTerminalTicketInvalid
	}
	if time.Now().After(ticket.Expires) {
		return nil, ``, ErrTerminalTicketExpired
	}
	return &ticket.Params, ticket.SessionID, nil
}

// cliConfigFile 临时客户端配置文件（密钥文件用 0600，退出时删除）。
type cliConfigFile struct {
	Path    string // 绝对路径（宿主 PTY 下直接写文件；容器内先探明 HOME 再拼）
	Content string // 文件内容
}

// terminalParams 一次终端会话的完整启动参数（签发时解出，随票据传递）。
//
// 聚成结构体而非散参数：宿主 PTY 与容器 exec 两条通道共用同一份「进去跑什么」，
// 拆开会让票据签发与两条泵接路径各持一套字段，改一处忘一处。
type terminalParams struct {
	Uuid      string         // 实例 UUID（日志留痕）
	Name      string         // 实例名称（终端标题）
	Type      string         // 归一化后的数据库类型
	From      string         // 实例来源
	Container string         // 容器名（local 来源）
	Endpoint  string         // 容器所属引擎端点（local 来源）
	ShellPath string         // 实例 Shell（客户端不可用时的兜底）
	CliPath   string         // 客户端路径或名字（空表示没有可用客户端）
	CliArgs   []string       // 客户端参数（不含密码）
	CliEnv    []string       // 客户端环境变量（含密码）
	CliFile   *cliConfigFile // 临时客户端配置（宿主侧已带路径；容器侧只带内容）
	Password  string         // 管理密码明文（仅容器通道用环境变量注入，不落 argv）
}

// shellCandidates 实例 Shell 候选（与容器终端同口径：sh 到处都有）。
var shellCandidates = []string{`/bin/bash`, `/bin/sh`, `/usr/bin/bash`, `/usr/bin/sh`}

// terminalShell 返回宿主机侧可用的实例 Shell。
func terminalShell() string {
	for _, p := range shellCandidates {
		if strings.Compare(gcsexec.LookPath(p), ``) != 0 {
			return p
		}
	}
	return `sh`
}

// shell 容器内可用的实例 Shell（镜像未必有 bash，sh 最稳）。
func (p *terminalParams) shell() string {
	for _, name := range []string{`bash`, `sh`} {
		if strings.Compare(gcsexec.LookPath(name), ``) != 0 {
			return name
		}
	}
	return `sh`
}

// BuildTerminalParams 由实例记录构造终端参数（解出明文密码并按类型挑客户端）。
func (s *Service) BuildTerminalParams(item *database.Database) (*terminalParams, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return nil, err
	}
	dbType := database.NormalizeType(item.Type)
	p := &terminalParams{
		Password:  pass,
		Uuid:      item.Uuid,
		Name:      item.Name,
		Type:      dbType,
		From:      item.From,
		ShellPath: terminalShell(),
	}
	if strings.Compare(item.From, database.FromLocal) == 0 {
		// 容器内客户端随镜像自带（版本与实例一致），凭据走 exec 环境变量
		p.Container = item.Address
		p.Endpoint = item.EngineEndpoint
		p.CliPath = containerCliName(dbType)
	} else {
		applyHostCli(p, item, dbType, pass)
	}
	return p, nil
}

// terminalSize 终端初始尺寸。
type terminalSize struct {
	Rows uint // 行数
	Cols uint // 列数
}

// containerCliName 容器内客户端名（随镜像自带，无需探测）。
func containerCliName(dbType string) string {
	switch dbType {
	case database.TypeMySQL:
		return `mysql`
	case database.TypePostgresql:
		return `psql`
	case database.TypeRedis:
		return `redis-cli`
	case database.TypeMongodb:
		return `mongosh`
	default:
		return ``
	}
}
