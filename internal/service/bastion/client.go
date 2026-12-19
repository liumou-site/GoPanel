package bastion

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// dialTimeout SSH 拨号超时
const dialTimeout = 10 * time.Second

// authMethods 依据凭据构造 SSH 认证方法
func authMethods(cred *Credentials) ([]ssh.AuthMethod, error) {
	switch cred.AuthType {
	case `password`:
		if strings.Compare(cred.Password, ``) == 0 {
			return nil, fmt.Errorf(`%w: 密码认证缺少密码`, ErrCredentialMissing)
		}
		return []ssh.AuthMethod{ssh.Password(cred.Password)}, nil
	case `key`:
		if strings.Compare(cred.PrivateKey, ``) == 0 {
			return nil, fmt.Errorf(`%w: 私钥认证缺少私钥`, ErrCredentialMissing)
		}
		var signer ssh.Signer
		var err error
		if strings.Compare(cred.Passphrase, ``) != 0 {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cred.PrivateKey), []byte(cred.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(cred.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf(`%w: 私钥解析失败（口令是否正确？）: %v`, ErrInvalidInput, err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	default:
		return nil, fmt.Errorf(`%w: 不支持的认证方式 %q`, ErrInvalidInput, cred.AuthType)
	}
}

// address 拼接 host:port
func address(host string, port int) string {
	if port <= 0 {
		port = 22
	}
	return net.JoinHostPort(strings.TrimSpace(host), strconv.Itoa(port))
}

// sshClientConfig 构造 SSH 客户端配置
func sshClientConfig(cred *Credentials) (*ssh.ClientConfig, error) {
	methods, err := authMethods(cred)
	if err != nil {
		return nil, err
	}
	user := cred.Username
	if strings.Compare(user, ``) == 0 {
		user = `root`
	}
	return &ssh.ClientConfig{
		User: user,
		Auth: methods,
		// 采用与 ssh CLI 一致的「首次信任」策略：不校验主机指纹。
		// 堡垒机以「可达性与凭据有效性」为核心诉求，此处按需再扩展 known_hosts。
		//nolint:gosec // 由使用者按需替换
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // #nosec G106 -- 由使用者按需替换
		Timeout:         dialTimeout,
	}, nil
}

// Dial 使用凭据建立 SSH 连接（调用方负责 Close）。
// 功能关闭时在拨号前直接拒绝，保证任何调用路径都无法绕过功能开关发起横向连接。
func Dial(cred *Credentials) (*ssh.Client, error) {
	if err := RequireFeatureEnabled(); err != nil {
		return nil, err
	}
	if cred == nil {
		return nil, fmt.Errorf(`%w: 凭据为空`, ErrCredentialMissing)
	}
	cfg, err := sshClientConfig(cred)
	if err != nil {
		return nil, err
	}
	client, err := ssh.Dial(`tcp`, address(cred.Host, cred.Port), cfg)
	if err != nil {
		return nil, fmt.Errorf(`%w: %v`, ErrDialFailed, friendlyDialError(err))
	}
	return client, nil
}

// CheckConnectivity 拨号并在目标机执行一次 echo 探活，返回服务端标识或错误
func CheckConnectivity(cred *Credentials) (*CheckResult, error) {
	client, err := Dial(cred)
	if err != nil {
		return nil, err
	}
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	session, err := client.NewSession()
	if err != nil {
		return nil, fmt.Errorf(`%w: 建立会话失败: %v`, ErrDialFailed, err)
	}
	defer func() { _ = session.Close() }()

	done := make(chan struct{})
	var out []byte
	var runErr error
	go func() {
		out, runErr = session.Output(`echo GoPanel-Bastion-OK`)
		close(done)
	}()
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf(`%w: 执行探活命令超时`, ErrDialFailed)
	case <-done:
	}
	if runErr != nil {
		return nil, fmt.Errorf(`%w: 执行探活命令失败: %v`, ErrDialFailed, runErr)
	}
	message := strings.TrimSpace(string(out))
	if strings.Compare(message, ``) == 0 {
		message = `连接成功`
	}
	return &CheckResult{Status: `online`, Message: message}, nil
}

// friendlyDialError 将底层拨号错误翻译为更易读的提示
func friendlyDialError(err error) string {
	msg := err.Error()
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return `连接超时（请检查地址/端口与网络连通性）`
	}
	switch {
	case strings.Contains(msg, `connection refused`):
		return `连接被拒绝（端口未开放或 SSH 服务未启动）`
	case strings.Contains(msg, `no route to host`):
		return `主机不可达（请检查地址与网络）`
	case strings.Contains(msg, `unable to authenticate`), strings.Contains(msg, `no supported methods remain`):
		return `认证失败（用户名、密码或私钥不正确）`
	case strings.Contains(msg, `i/o timeout`):
		return `连接超时（请检查地址/端口与网络连通性）`
	case strings.Contains(msg, `handshake failed`):
		return `SSH 握手失败（可能非 SSH 服务或协议不兼容）`
	case strings.Contains(msg, `host key verification failed`):
		return `主机指纹校验失败`
	}
	return msg
}
