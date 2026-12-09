// ignore_api.go 忽略版本的对外操作入口。
package upgrade

import "strings"

// IgnoreVersion 忽略指定版本（不再提示该版本的更新）
func (s *Service) IgnoreVersion(version string) error {
	s.init()
	version = Normalize(version)
	if strings.Compare(version, ``) == 0 {
		return errVersionRequired
	}
	return s.ignore.ignore(version)
}

// ClearIgnoreVersion 取消忽略：version 为空表示清空全部忽略记录
func (s *Service) ClearIgnoreVersion(version string) error {
	s.init()
	return s.ignore.clear(version)
}

// IgnoredVersions 当前被忽略的版本清单
func (s *Service) IgnoredVersions() []string {
	s.init()
	return s.ignore.versions()
}

// HasPending 是否存在已下载待应用的升级包
func (s *Service) HasPending() bool {
	s.init()
	s.mu.RLock()
	pending := s.pendingPath
	s.mu.RUnlock()
	if strings.Compare(pending, ``) == 0 {
		pending = pendingFilePath()
	}
	return isUpgradePackage(pending)
}

// PendingPath 待应用升级包路径（供前端提示与排错）
func (s *Service) PendingPath() string { return pendingFilePath() }
