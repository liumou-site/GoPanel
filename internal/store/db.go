// 默认数据库连接（替代旧 backend/databases.GetDB 单例）。
package store

import (
	"errors"

	"gorm.io/gorm"
)

var defaultDB *gorm.DB

// SetDefault 注册默认连接。cmd/gopanel 与安装向导在 Open 成功后调用。
func SetDefault(db *gorm.DB) {
	defaultDB = db
}

// GetDB 返回默认连接；未初始化时返回错误。
// repository 层统一经此获取连接，不直接持有全局 DB。
func GetDB() (*gorm.DB, error) {
	if defaultDB == nil {
		return nil, errors.New("数据库尚未初始化")
	}
	return defaultDB, nil
}
