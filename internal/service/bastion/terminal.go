// 终端连接票据：一次性、短时效的内存票据，用于浏览器 WebSocket 终端鉴权
// （WebSocket 无法携带 Authorization 头，且不应把长期 Bearer 令牌放进 URL）。
package bastion

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshhrepo "cnb.cool/liumou178/GoPanel/internal/repository/sshhost"

	"go.uber.org/zap"
)

// 票据错误哨兵
var (
	// ErrTicketInvalid 票据无效或已被使用
	ErrTicketInvalid = errors.New(`连接票据无效或已被使用`)
	// ErrTicketExpired 票据已过期
	ErrTicketExpired = errors.New(`连接票据已过期，请重新发起连接`)
)

const (
	// connectTicketTTL 票据有效期（签发到建立 WS 的窗口期）
	connectTicketTTL = 60 * time.Second
	// connectTicketBytes 随机票据字节数（hex 编码后 64 字符）
	connectTicketBytes = 32
)

// connectTicket 票据内容
type connectTicket struct {
	HostUuid   string       // 目标受管主机 UUID
	Expires    time.Time    // 过期时刻
	Credential *Credentials // 非空表示连接时临时输入的凭据（不读托管凭据）
	Meta       ConnectMeta  // 会话元信息（操作者与来源 IP），随票据带入会话记录
}

// ConnectMeta 连接票据携带的会话元信息（由鉴权后的 HTTP 层采集）。
type ConnectMeta struct {
	Username string // 面板操作者
	ClientIP string // 客户端 IP
}

var (
	ticketMu       sync.Mutex
	connectTickets = map[string]connectTicket{}
)

// IssueConnectTicket 为指定主机签发一次性连接票据，返回票据与过期时间（Unix 秒）。
// cred 非空时随票据保存连接时临时输入的凭据；meta 用于填充会话记录。
func IssueConnectTicket(hostUuid string, cred *Credentials, meta ConnectMeta) (string, int64, error) {
	if err := RequireFeatureEnabled(); err != nil {
		return ``, 0, err
	}
	buf := make([]byte, connectTicketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(connectTicketTTL)
	ticketMu.Lock()
	connectTickets[token] = connectTicket{HostUuid: hostUuid, Expires: expires, Credential: cred, Meta: meta}
	// 顺带清理过期票据，避免长期运行下的内存增长
	now := time.Now()
	for k, t := range connectTickets {
		if now.After(t.Expires) {
			delete(connectTickets, k)
		}
	}
	ticketMu.Unlock()
	return token, expires.Unix(), nil
}

// ConsumeConnectTicket 核销票据（单次有效），返回目标主机 UUID、临时凭据（可能为 nil）与会话元信息
func ConsumeConnectTicket(token string) (string, *Credentials, ConnectMeta, error) {
	if err := RequireFeatureEnabled(); err != nil {
		return ``, nil, ConnectMeta{}, err
	}
	token = strings.TrimSpace(token)
	if strings.Compare(token, ``) == 0 {
		return ``, nil, ConnectMeta{}, ErrTicketInvalid
	}
	ticketMu.Lock()
	t, ok := connectTickets[token]
	if ok {
		delete(connectTickets, token)
	}
	ticketMu.Unlock()
	if !ok {
		return ``, nil, ConnectMeta{}, ErrTicketInvalid
	}
	if time.Now().After(t.Expires) {
		return ``, nil, ConnectMeta{}, ErrTicketExpired
	}
	return t.HostUuid, t.Credential, t.Meta, nil
}

// BastionHostConnectTicket 校验主机可连接后签发连接票据。
//
//   - 主机已托管凭据：直接签发，忽略 req 中的字段；
//   - 主机未托管凭据（配置为「不记住」或缺凭据）：必须在 req 中临时输入
//     密码 / 私钥，校验通过后凭据随票据保存，不落库。
func BastionHostConnectTicket(hostUuid string, req *bastiondata.ConnectRequest, meta ConnectMeta) (*bastiondata.ConnectTicket, error) {
	if err := RequireFeatureEnabled(); err != nil {
		return nil, err
	}
	m, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: hostUuid})
	if err != nil {
		if err == berrors.ErrNotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var cred *Credentials
	if !m.HasCredential() {
		cred, err = connectCredentialFromRequest(m, req)
		if err != nil {
			return nil, err
		}
	}
	token, expires, err := IssueConnectTicket(hostUuid, cred, meta)
	if err != nil {
		return nil, err
	}
	logger.Info(`签发堡垒机连接票据`, zap.String(`uuid`, hostUuid), zap.String(`name`, m.Name),
		zap.Bool(`temporary_credential`, cred != nil))
	return &bastiondata.ConnectTicket{Ticket: token, Name: m.Name, ExpiresAt: expires}, nil
}

// connectCredentialFromRequest 校验并组装连接时临时输入的凭据
func connectCredentialFromRequest(m *bastiondata.Host, req *bastiondata.ConnectRequest) (*Credentials, error) {
	if req == nil || !req.HasCredential() {
		return nil, ErrCredentialMissing
	}
	username := strings.TrimSpace(req.Username)
	if strings.Compare(username, ``) == 0 {
		username = m.Username
	}
	cred := &Credentials{
		AuthType:   m.AuthType,
		Username:   username,
		Password:   req.Password,
		PrivateKey: req.PrivateKey,
		Passphrase: req.Passphrase,
		Host:       m.Host,
		Port:       m.Port,
	}
	if _, err := authMethods(cred); err != nil {
		return nil, err
	}
	return cred, nil
}

// BastionHostCredentials 读取主机并解密托管凭据（供终端连接使用，禁止外传）
func BastionHostCredentials(hostUuid string) (*Credentials, error) {
	m, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: hostUuid})
	if err != nil {
		if err == berrors.ErrNotFound {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return DecryptHostCredentials(m)
}

// BastionHostTerminalContext 一次查库同时给出「连接凭据」与「会话展示信息」，
// 供终端建立流程使用（避免重复查库）。凭据仅在本进程内存中使用，禁止外传。
func BastionHostTerminalContext(hostUuid string, meta ConnectMeta) (*Credentials, *SessionOpenInput, error) {
	m, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: hostUuid})
	if err != nil {
		if err == berrors.ErrNotFound {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}
	cred, err := DecryptHostCredentials(m)
	if err != nil {
		return nil, nil, err
	}
	in := &SessionOpenInput{
		HostUuid: m.Uuid,
		HostName: m.Name,
		HostAddr: address(m.Host, m.Port),
		Account:  cred.Username,
		Username: meta.Username,
		ClientIP: meta.ClientIP,
		Protocol: bastiondata.ProtocolSSH,
	}
	return cred, in, nil
}
