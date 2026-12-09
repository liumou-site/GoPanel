// installed_db.go 安装记录的数据库关联清单：安装时创建的库 / 账号记录
// （JSON 存于 store_installed.databases 列），卸载时按此展示并支持勾选
// 同步删除（Redis 关联只确认连通不建库，不入清单）。
package store

import (
	"encoding/json"
	"strings"
)

// InstalledDBLink 安装时创建的数据库关联记录。
type InstalledDBLink struct {
	InstanceUuid string `json:"instance_uuid"` // 实例UUID
	InstanceName string `json:"instance_name"` // 实例名称
	Type         string `json:"type"`          // 实例类型（mysql / mariadb / postgresql）
	Name         string `json:"name"`          // 库名
	Username     string `json:"username"`      // 专属账号
	DBUuid       string `json:"db_uuid"`       // 库记录UUID（卸载精准删除）
	UserUuid     string `json:"user_uuid"`     // 账号记录UUID
}

// ParseInstalledDBLinks 解析安装记录的数据库关联清单（空 / 解析失败返回 nil）。
func ParseInstalledDBLinks(raw string) []*InstalledDBLink {
	raw = strings.TrimSpace(raw)
	if strings.Compare(raw, ``) == 0 {
		return nil
	}
	var links []*InstalledDBLink
	if err := json.Unmarshal([]byte(raw), &links); err != nil {
		return nil
	}
	return links
}

// MarshalInstalledDBLinks 序列化数据库关联清单（空清单返回空串，不占存储）。
func MarshalInstalledDBLinks(links []*InstalledDBLink) string {
	if len(links) == 0 {
		return ``
	}
	raw, err := json.Marshal(links)
	if err != nil {
		return ``
	}
	return string(raw)
}
