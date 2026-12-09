// ignore.go 「忽略此版本」的持久化。
//
// 用户选择忽略某个版本后，本地不再提示该版本的更新（存于配置目录的
// upgrade_ignore.json，删除该文件即可重置）。
package upgrade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// ignoreFileName 忽略版本清单文件名（位于配置目录内）
const ignoreFileName = `upgrade_ignore.json`

// ignoreStore 忽略版本存储（并发安全）
type ignoreStore struct {
	mu   sync.RWMutex    // 读写锁
	dir  string          // 配置目录（空=仅内存不落盘）
	list map[string]bool // 被忽略的版本集合
}

// newIgnoreStore 创建忽略版本存储；dir 为空时仅使用内存（不落盘）
func newIgnoreStore(dir string) *ignoreStore {
	store := &ignoreStore{dir: dir, list: make(map[string]bool)}
	store.load()
	return store
}

// path 忽略清单文件路径
func (s *ignoreStore) path() string {
	if strings.Compare(s.dir, ``) == 0 {
		return ``
	}
	return filepath.Join(s.dir, ignoreFileName)
}

// load 读取忽略清单（文件不存在或损坏时视为空清单，不影响升级检查）
func (s *ignoreStore) load() {
	file := s.path()
	if strings.Compare(file, ``) == 0 {
		return
	}
	// #nosec G304 -- 忽略清单文件名固定，目录来自 upgrade.ConfigDir（面板配置目录）
	raw, err := os.ReadFile(file)
	if err != nil {
		return
	}
	versions := []string{}
	if err := json.Unmarshal(raw, &versions); err != nil {
		return
	}
	s.mu.Lock()
	for _, version := range versions {
		s.list[Normalize(version)] = true
	}
	s.mu.Unlock()
}

// save 写回忽略清单（目录不可写时返回错误，由调用方决定是否提示）
func (s *ignoreStore) save() error {
	file := s.path()
	if strings.Compare(file, ``) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return err
	}
	raw, err := json.Marshal(s.versions())
	if err != nil {
		return err
	}
	return os.WriteFile(file, raw, 0o600)
}

// versions 当前忽略的版本列表（已排序，便于展示与落盘）
func (s *ignoreStore) versions() []string {
	s.mu.RLock()
	list := make([]string, 0, len(s.list))
	for version := range s.list {
		list = append(list, version)
	}
	s.mu.RUnlock()
	sort.Strings(list)
	return list
}

// isIgnored 判断版本是否被忽略
func (s *ignoreStore) isIgnored(version string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.list[Normalize(version)]
}

// ignore 添加忽略版本
func (s *ignoreStore) ignore(version string) error {
	s.mu.Lock()
	s.list[Normalize(version)] = true
	s.mu.Unlock()
	return s.save()
}

// clear 取消忽略指定版本（版本为空表示清空全部）
func (s *ignoreStore) clear(version string) error {
	s.mu.Lock()
	if strings.Compare(Normalize(version), ``) == 0 {
		s.list = make(map[string]bool)
	} else {
		delete(s.list, Normalize(version))
	}
	s.mu.Unlock()
	return s.save()
}
