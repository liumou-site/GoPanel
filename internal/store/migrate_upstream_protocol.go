// migrate_upstream_protocol.go 旧数据兼容：协议从上游组下沉到后端节点。
//
// 历史版本把 protocol 存在 upstream 表；新模型只允许后端节点持有协议。
// AutoMigrate 会新增 upstream_node.protocol，本步骤把旧上游协议复制到其
// 绑定的节点（仅填空值，不覆盖用户已配置的节点协议），复制后可安全忽略
// upstream.protocol 历史列。
package store

import (
	"strings"

	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	"gorm.io/gorm"
)

// legacyUpstreamProtocolRow 历史 upstream 表的最小读取结构（不进入模型层）。
type legacyUpstreamProtocolRow struct {
	Uuid     string `gorm:"column:uuid"`     // 上游 UUID
	Protocol string `gorm:"column:protocol"` // 历史组级协议
}

// TableName 固定读取历史 upstream 表。
func (legacyUpstreamProtocolRow) TableName() string { return `upstream` }

// legacyUpstreamNodeBindRow 历史绑定关系的最小读取结构。
type legacyUpstreamNodeBindRow struct {
	UpstreamUuid string `gorm:"column:upstream_uuid"` // 上游 UUID
	NodeUuid     string `gorm:"column:node_uuid"`     // 节点 UUID
}

// TableName 固定读取历史绑定表。
func (legacyUpstreamNodeBindRow) TableName() string { return `upstream_node_bind` }

// migrateLegacyNodeProtocol 把旧 upstream.protocol 复制到绑定节点。
// 新装环境没有历史列时直接跳过；已有节点协议不会被覆盖。
func migrateLegacyNodeProtocol(db *gorm.DB) error {
	if !db.Migrator().HasTable(`upstream`) ||
		!db.Migrator().HasColumn(&legacyUpstreamProtocolRow{}, `Protocol`) {
		return nil
	}
	var upstreams []legacyUpstreamProtocolRow
	if err := db.Table(`upstream`).Select(`uuid, protocol`).Scan(&upstreams).Error; err != nil {
		return err
	}
	if len(upstreams) == 0 {
		return nil
	}
	var binds []legacyUpstreamNodeBindRow
	if err := db.Table(`upstream_node_bind`).
		Select(`upstream_uuid, node_uuid`).Scan(&binds).Error; err != nil {
		return err
	}
	protocolOf := make(map[string]string, len(upstreams))
	for _, row := range upstreams {
		protocolOf[row.Uuid] = normalizeLegacyProtocol(row.Protocol)
	}
	for _, bind := range binds {
		protocol, ok := protocolOf[bind.UpstreamUuid]
		if !ok {
			protocol = string(upstreamdata.NodeProtocolHTTP)
		}
		if err := db.Table(`upstream_node`).
			Where(`uuid = ? AND (protocol IS NULL OR protocol = '')`, bind.NodeUuid).
			Update(`protocol`, protocol).Error; err != nil {
			return err
		}
	}
	return nil
}

// normalizeLegacyProtocol 历史协议归一化：非法值按 HTTP 处理。
func normalizeLegacyProtocol(value string) string {
	protocol := upstreamdata.NodeProtocol(strings.ToLower(strings.TrimSpace(value))).Normalize()
	if !protocol.Valid() {
		return string(upstreamdata.NodeProtocolHTTP)
	}
	return string(protocol)
}
