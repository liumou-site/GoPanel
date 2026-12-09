// Package localsshkey 面板所在机器（宿主机）本机私钥清单。
//
// 场景：运维在面板所在机器上已经给目标主机做好了免密登录
// （~/.ssh/id_rsa 等私钥 + 远端 authorized_keys），此时新增受管主机
// 不应再要求粘贴一段私钥文本，而是直接从本机 ~/.ssh 里挑一个文件。
//
// 只做两件事：扫描候选目录列出私钥档案；按名称读取私钥原文（附带同名公钥）。
// 私钥内容仅用于填进堡垒机的主机凭据后加密落库，不回传给前端。
package localsshkey

import (
	"errors"
	"fmt"
	"os/user"
	"path/filepath"
	"strings"
)

// 业务错误哨兵（handler 依据 errors.Is 映射 HTTP 状态码）
var (
	// ErrInvalidInput 入参不合法
	ErrInvalidInput = errors.New(`参数不合法`)
	// ErrNotFound 私钥文件不存在
	ErrNotFound = errors.New(`本机私钥不存在`)
)

// 目标用户的家目录兜底值
const (
	defaultUser = `root`
	rootHome    = `/root`
	homePrefix  = `/home`
)

// 私钥文件名保留字：~/.ssh 下的功能性文件，不可能作为私钥使用
var reservedNames = map[string]struct{}{
	`authorized_keys`:  {},
	`authorized_keys2`: {},
	`known_hosts`:      {},
	`known_hosts.old`:  {},
	`config`:           {},
	`environment`:      {},
	`rc`:               {},
}

// 扫描时忽略的条目（目录、agent 等）
var skipNames = map[string]struct{}{
	`agent`: {},
}

const (
	// maxNameLen 私钥文件名长度上限
	maxNameLen = 64
	// maxFileSize 私钥文件大小上限（8MB），避免误读超大文件
	maxFileSize = 8 << 20
)

// 可被 ssh 客户端识别的私钥文件头（按行匹配）
var privateKeyHeaders = []string{
	`-----BEGIN OPENSSH PRIVATE KEY-----`,
	`-----BEGIN RSA PRIVATE KEY-----`,
	`-----BEGIN EC PRIVATE KEY-----`,
	`-----BEGIN DSA PRIVATE KEY-----`,
	`-----BEGIN PRIVATE KEY-----`,
	`-----BEGIN ENCRYPTED PRIVATE KEY-----`,
}

// Key 本机私钥档案（对外视图，不含私钥内容）
type Key struct {
	Name        string `json:"name"`        // 文件名（不含目录）
	Path        string `json:"path"`        // 绝对路径，如 /root/.ssh/id_ed25519
	Type        string `json:"type"`        // 算法类型 ssh-ed25519 / ssh-rsa …（无法解析时为 PEM 块类型）
	Fingerprint string `json:"fingerprint"` // SHA256 指纹（加密私钥且无同名 .pub 时为空）
	Comment     string `json:"comment"`     // 备注（取自同名公钥尾部）
	Encrypted   bool   `json:"encrypted"`   // 是否带口令
	HasPub      bool   `json:"has_pub"`     // 是否存在同名 .pub 公钥
	Size        int64  `json:"size"`        // 文件大小（字节）
	Updated     int64  `json:"updated"`     // 最近修改时间（Unix 秒）
}

// ListResult 私钥清单响应
type ListResult struct {
	List    []*Key `json:"list"`     // 私钥列表
	Total   int    `json:"total"`    // 总数
	User    string `json:"user"`     // 实际使用的系统用户
	Home    string `json:"home"`     // 该用户家目录
	SSHDir  string `json:"ssh_dir"`  // ~/.ssh 目录（目标环境绝对路径）
	Hint    string `json:"hint"`     // 目录不存在等情况的提示
	CanRead bool   `json:"can_read"` // 是否成功读取目录
}

// Detail 私钥详情（含私钥原文，仅内部使用）
type Detail struct {
	Key        *Key   // 档案
	PrivateKey string // PEM 私钥原文
	PublicKey  string // 同名公钥原文（可为空）
}

// Service 本机私钥清单服务
type Service struct {
	// resolveRoot 测试注入：把绝对路径重定向到临时目录，仅测试使用。
	resolveRoot string
}

// NewService 构建服务。
func NewService() *Service { return &Service{} }

// resolve 把「目标环境中的绝对路径」映射为当前进程可访问的路径。
func (s *Service) resolve(path string) string {
	if strings.Compare(s.resolveRoot, ``) != 0 && filepath.IsAbs(path) {
		return filepath.Join(s.resolveRoot, strings.TrimPrefix(path, `/`))
	}
	return path
}

// currentUser 面板进程所属用户名（用于默认定位本机私钥目录）。
// 二进制安装通常以 root 运行，即 /root/.ssh；取不到时回退 root。
func currentUser() string {
	if u, err := user.Current(); err == nil && validUserName(u.Username) {
		return u.Username
	}
	return defaultUser
}

// homeOf 解析目标用户家目录（userName 为空时取面板进程所属用户）。
func (s *Service) homeOf(userName string) (string, string, error) {
	name := strings.TrimSpace(userName)
	if strings.Compare(name, ``) == 0 {
		name = currentUser()
	}
	if !validUserName(name) {
		return ``, ``, fmt.Errorf(`%w: 非法的用户名 %q`, ErrInvalidInput, name)
	}
	if u, err := user.Lookup(name); err == nil && strings.Compare(strings.TrimSpace(u.HomeDir), ``) != 0 {
		return name, u.HomeDir, nil
	}
	home := rootHome
	if strings.Compare(name, defaultUser) != 0 {
		home = filepath.Join(homePrefix, name)
	}
	return name, home, nil
}

// validName 校验私钥文件名：字母数字与 _ - .，不以 . 开头、不以 .pub 结尾、避开保留字。
func validName(name string) bool {
	if strings.Compare(name, ``) == 0 || len(name) > maxNameLen {
		return false
	}
	if strings.HasPrefix(name, `.`) || strings.HasSuffix(name, `.pub`) {
		return false
	}
	if _, reserved := reservedNames[name]; reserved {
		return false
	}
	if _, skip := skipNames[name]; skip {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}

// validUserName 校验用户名（字母数字与 _ - . 组成）。
func validUserName(name string) bool {
	if strings.Compare(name, ``) == 0 || len(name) > 32 {
		return false
	}
	if strings.Compare(name, `.`) == 0 || strings.Compare(name, `..`) == 0 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}

// String 便于日志与错误提示
func (k *Key) String() string {
	return fmt.Sprintf(`%s(%s)`, k.Name, k.Type)
}
