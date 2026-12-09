// replay_store.go 会话录制文件存储（本地磁盘实现 + 可替换接口）。
//
// 目录布局：<root>/<YYYY-MM-DD>/<session_id>.cast
// 按日期分层，避免单目录文件数爆炸；接口保持最简三方法，
// 将来接入对象存储时只需新增一个实现并替换 defaultReplayStore。
package bastion

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// ReplayStore 录制文件存储抽象。
type ReplayStore interface {
	// Create 创建录制写入器，返回写入器与相对路径（用于落库与回放定位）。
	Create(sessionID string, at time.Time) (io.WriteCloser, string, error)
	// Open 按相对路径打开录制文件（调用方负责 Close）。
	Open(rel string) (io.ReadCloser, error)
	// Delete 删除录制文件；文件不存在视为成功。
	Delete(rel string) error
}

// LocalReplayStore 本地磁盘实现。
type LocalReplayStore struct {
	root string // 录制文件根目录（按日期分子目录）
}

// NewLocalReplayStore 创建本地录制存储（root 为录制根目录）。
func NewLocalReplayStore(root string) *LocalReplayStore {
	return &LocalReplayStore{root: strings.TrimSpace(root)}
}

// Root 录制根目录
func (s *LocalReplayStore) Root() string { return s.root }

// Create 创建 <root>/<日期>/<sessionID>.cast
func (s *LocalReplayStore) Create(sessionID string, at time.Time) (io.WriteCloser, string, error) {
	if strings.Compare(s.root, ``) == 0 {
		return nil, ``, fmt.Errorf(`录制根目录未配置`)
	}
	name, err := safeSessionFileName(sessionID)
	if err != nil {
		return nil, ``, err
	}
	day := at.Format(`2006-01-02`)
	dir := filepath.Join(s.root, day)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, ``, err
	}
	full := filepath.Join(dir, name)
	// #nosec G304 -- 路径为回放目录内按会话标识派生的文件名
	f, err := os.OpenFile(full, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, ``, err
	}
	return f, path.Join(day, name), nil
}

// Open 打开录制文件。
func (s *LocalReplayStore) Open(rel string) (io.ReadCloser, error) {
	full, err := s.resolve(rel)
	if err != nil {
		return nil, err
	}
	// #nosec G304 -- 路径已由 safeJoin 越界校验（回放目录内）
	return os.Open(full)
}

// Delete 删除录制文件。
func (s *LocalReplayStore) Delete(rel string) error {
	full, err := s.resolve(rel)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// resolve 把相对路径解析为绝对路径，并拦截越权路径。
func (s *LocalReplayStore) resolve(rel string) (string, error) {
	if strings.Compare(s.root, ``) == 0 {
		return ``, fmt.Errorf(`录制根目录未配置`)
	}
	clean := strings.TrimSpace(rel)
	if strings.Compare(clean, ``) == 0 {
		return ``, fmt.Errorf(`录制路径为空`)
	}
	clean = filepath.ToSlash(clean)
	// 只允许「日期目录/文件名」两级相对路径，杜绝 ../ 与绝对路径穿越
	if strings.HasPrefix(clean, `/`) || strings.Contains(clean, `..`) {
		return ``, fmt.Errorf(`非法的录制路径`)
	}
	if strings.Compare(path.Clean(clean), clean) != 0 {
		return ``, fmt.Errorf(`非法的录制路径`)
	}
	return filepath.Join(s.root, filepath.FromSlash(clean)), nil
}

// safeSessionFileName 校验会话号并拼出文件名（会话号只允许 hex/字母数字与短横线）。
func safeSessionFileName(sessionID string) (string, error) {
	id := strings.TrimSpace(sessionID)
	if strings.Compare(id, ``) == 0 {
		return ``, fmt.Errorf(`会话号为空`)
	}
	for _, ch := range id {
		ok := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '-' || ch == '_'
		if !ok {
			return ``, fmt.Errorf(`会话号含非法字符`)
		}
	}
	return id + `.cast`, nil
}

// defaultReplayRoot 录制根目录（相对进程工作目录，已随 .gitignore 排除）
const defaultReplayRoot = `data/bastion/replay`

// defaultReplayStore 全局录制存储（测试可替换）
var defaultReplayStore ReplayStore = NewLocalReplayStore(defaultReplayRoot)

// SetReplayStore 替换全局录制存储（仅供测试与将来接入对象存储使用）。
func SetReplayStore(s ReplayStore) {
	if s != nil {
		defaultReplayStore = s
	}
}

// ReplayStoreInstance 返回当前全局录制存储。
func ReplayStoreInstance() ReplayStore { return defaultReplayStore }
