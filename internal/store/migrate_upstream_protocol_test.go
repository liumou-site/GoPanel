// migrate_upstream_protocol_test.go 旧上游协议下沉迁移：复制到绑定节点且不覆盖已有值。
package store

import (
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"

	"gorm.io/gorm"
)

// newMigrationTestDB 创建最小历史表结构（upstream 带 protocol、node 无 protocol）。
func newMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "legacy.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	stmts := []string{
		`CREATE TABLE upstream (id integer PRIMARY KEY AUTOINCREMENT, uuid text, protocol text)`,
		`CREATE TABLE upstream_node (id integer PRIMARY KEY AUTOINCREMENT, uuid text, name text, protocol text)`,
		`CREATE TABLE upstream_node_bind (id integer PRIMARY KEY AUTOINCREMENT, upstream_uuid text, node_uuid text)`,
	}
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("建表失败: %v", err)
		}
	}
	return db
}

// 历史 https 上游绑定的空协议节点应被填为 https。
func TestMigrateLegacyNodeProtocolCopiesUpstreamValue(t *testing.T) {
	db := newMigrationTestDB(t)
	for _, stmt := range []string{
		`INSERT INTO upstream (uuid, protocol) VALUES ('u1', 'https')`,
		`INSERT INTO upstream_node (uuid, name, protocol) VALUES ('n1', 'node-1', '')`,
		`INSERT INTO upstream_node_bind (upstream_uuid, node_uuid) VALUES ('u1', 'n1')`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("写入历史数据失败: %v", err)
		}
	}
	if err := migrateLegacyNodeProtocol(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	var protocol string
	if err := db.Raw(`SELECT protocol FROM upstream_node WHERE uuid = 'n1'`).Scan(&protocol).Error; err != nil {
		t.Fatalf("读取节点协议失败: %v", err)
	}
	if strings.Compare(protocol, `https`) != 0 {
		t.Fatalf("节点协议 = %q, want https", protocol)
	}
}

// 已显式配置的节点协议不能被历史组协议覆盖。
func TestMigrateLegacyNodeProtocolKeepsConfiguredValue(t *testing.T) {
	db := newMigrationTestDB(t)
	for _, stmt := range []string{
		`INSERT INTO upstream (uuid, protocol) VALUES ('u1', 'http')`,
		`INSERT INTO upstream_node (uuid, name, protocol) VALUES ('n1', 'node-1', 'grpc')`,
		`INSERT INTO upstream_node_bind (upstream_uuid, node_uuid) VALUES ('u1', 'n1')`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("写入历史数据失败: %v", err)
		}
	}
	if err := migrateLegacyNodeProtocol(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	var protocol string
	if err := db.Raw(`SELECT protocol FROM upstream_node WHERE uuid = 'n1'`).Scan(&protocol).Error; err != nil {
		t.Fatalf("读取节点协议失败: %v", err)
	}
	if strings.Compare(protocol, `grpc`) != 0 {
		t.Fatalf("已有节点协议被覆盖: %q", protocol)
	}
}

// 新装环境没有历史 protocol 列时应直接跳过。
func TestMigrateLegacyNodeProtocolSkipsWithoutLegacyColumn(t *testing.T) {
	db := newMigrationTestDB(t)
	if err := db.Exec(`ALTER TABLE upstream DROP COLUMN protocol`).Error; err != nil {
		t.Skipf("SQLite 不支持 DROP COLUMN，跳过: %v", err)
	}
	if err := migrateLegacyNodeProtocol(db); err != nil {
		t.Fatalf("无历史列时不应报错: %v", err)
	}
}
