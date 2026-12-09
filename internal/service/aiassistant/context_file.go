package aiassistant

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
)

const (
	maxFileContextBytes = 64 << 10 // 单次读取上限 64KB
	defaultContextLines = 200
	maxContextLines     = 500
)

// 允许作为 AI 上下文的目录白名单（只读）。系统日志与配置是运维分析的主要来源，
// 面板自身目录取工作目录下的 log/data/config，另外复用项目已有的 pathguard 围栏。
func contextRoots() []string {
	roots := []string{`/var/log`, `/etc`}
	for _, name := range []string{`log`, `data`, `config`} {
		if abs, err := filepath.Abs(name); err == nil {
			roots = append(roots, abs)
		}
	}
	return roots
}

// 敏感文件一律拒绝：凭据、私钥、数据库文件、面板配置（含数据库口令）等。
var (
	sensitiveNames = []string{
		`shadow`, `gshadow`, `master.key`, `id_rsa`, `id_ed25519`,
		`authorized_keys`, `known_hosts`, `.env`, `config.toml`,
	}
	sensitiveExts = []string{`.key`, `.pem`, `.p12`, `.pfx`, `.kdbx`, `.db`, `.sqlite`, `.sqlite3`}
)

// ReadFileContext 受控读取日志/配置文件末尾内容（tail 语义）。
//
// 防护：绝对路径 + EvalSymlinks 解析真实路径 + 目录白名单 + 敏感文件黑名单 +
// 64KB 字节上限 + 行数上限 + 二进制检测，任何一环不过都不读文件。
func (s *Service) ReadFileContext(req *aidata.FileContextRequest) (*aidata.FileContextView, error) {
	if req == nil || strings.Compare(strings.TrimSpace(req.Path), ``) == 0 {
		return nil, fmt.Errorf(`%w：文件路径不能为空`, ErrInvalidInput)
	}
	abs, err := filepath.Abs(strings.TrimSpace(req.Path))
	if err != nil {
		return nil, fmt.Errorf(`%w：路径解析失败`, ErrInvalidInput)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf(`%w：文件不存在或路径无法解析`, ErrInvalidInput)
	}
	if !allowedContextPath(resolved) {
		return nil, fmt.Errorf(`%w：仅允许读取 /var/log、/etc 与面板受控目录下的文件`, ErrInvalidInput)
	}
	if denySensitiveFile(resolved) {
		return nil, fmt.Errorf(`%w：该文件可能包含凭据或私钥，禁止作为 AI 上下文`, ErrInvalidInput)
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return nil, fmt.Errorf(`%w：目标不是可读的普通文件`, ErrInvalidInput)
	}
	return readTail(resolved, info.Size(), req.Lines)
}

// readTail 只读取文件末尾一段时间的内容，避免把整份日志塞给模型。
func readTail(path string, size int64, lines int) (*aidata.FileContextView, error) {
	file, err := os.Open(path) // #nosec G304 -- 路径已过白名单 + 符号链接 + 敏感文件校验
	if err != nil {
		return nil, fmt.Errorf(`打开文件失败：%w`, err)
	}
	defer func() { _ = file.Close() }()
	readSize := size
	if readSize > maxFileContextBytes {
		readSize = maxFileContextBytes
	}
	if readSize == 0 {
		return &aidata.FileContextView{Path: path, Content: ``, Truncated: false}, nil
	}
	if _, err = file.Seek(-readSize, io.SeekEnd); err != nil {
		return nil, fmt.Errorf(`定位文件末尾失败：%w`, err)
	}
	buf := make([]byte, readSize)
	if _, err = io.ReadFull(file, buf); err != nil {
		return nil, fmt.Errorf(`读取文件失败：%w`, err)
	}
	if bytes.IndexByte(buf, 0) >= 0 {
		return nil, fmt.Errorf(`%w：二进制文件不能作为 AI 上下文`, ErrInvalidInput)
	}
	all := strings.Split(string(buf), "\n")
	if size > readSize && len(all) > 1 {
		all = all[1:] // 截断处首行可能不完整
	}
	keep := lines
	if keep <= 0 {
		keep = defaultContextLines
	}
	if keep > maxContextLines {
		keep = maxContextLines
	}
	truncated := size > readSize || len(all) > keep
	if len(all) > keep {
		all = all[len(all)-keep:]
	}
	return &aidata.FileContextView{
		Path: path, Content: strings.TrimRight(strings.Join(all, "\n"), "\r"),
		Truncated: truncated,
	}, nil
}

// allowedContextPath 目录白名单校验（词法层面，真实路径已由 EvalSymlinks 得到）。
func allowedContextPath(abs string) bool {
	for _, root := range contextRoots() {
		if withinRoot(root, abs) {
			return true
		}
	}
	return pathguard.Within(abs)
}

func withinRoot(root, abs string) bool {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return false
	}
	return strings.Compare(rel, `..`) != 0 && !strings.HasPrefix(rel, `..`+string(filepath.Separator))
}

func denySensitiveFile(path string) bool {
	lower := strings.ToLower(path)
	if strings.Contains(lower, `/ssl/keys/`) || strings.Contains(lower, `/.ssh/`) {
		return true
	}
	name := strings.ToLower(filepath.Base(path))
	for _, keyword := range sensitiveNames {
		if strings.Contains(name, keyword) {
			return true
		}
	}
	for _, ext := range sensitiveExts {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}
