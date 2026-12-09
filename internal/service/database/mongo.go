// mongo.go MongoDB 客户端（mongo-driver v2）。
//
// 参考 1Panel agent/app/service/mongodb_client.go：
// 建库并绑定账号、删库、列库、账号密码/权限管理。
// 本地容器模式经映射端口直连（Address 为 127.0.0.1），无需容器 exec。
package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// mongoClient MongoDB 客户端包装。
type mongoClient struct {
	cli     *mongo.Client // MongoDB 驱动客户端
	timeout uint          // 超时（秒）
}

// ctx 返回带超时的 context。
func (m *mongoClient) ctx() (context.Context, context.CancelFunc) {
	timeout := m.timeout
	if timeout == 0 {
		timeout = 30
	}
	return context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
}

// ListDatabases 列出全部业务库。
func (m *mongoClient) ListDatabases() ([]string, error) {
	ctx, cancel := m.ctx()
	defer cancel()
	names, err := m.cli.ListDatabaseNames(ctx, bson.D{})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if mongoSkipDB(n) {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

// mongoSkipDB 系统库过滤。
func mongoSkipDB(name string) bool {
	switch name {
	case `admin`, `local`, `config`:
		return true
	default:
		return false
	}
}

// CreateDatabase 创建数据库（写入空集合确保库实际存在）。
func (m *mongoClient) CreateDatabase(name string) error {
	ctx, cancel := m.ctx()
	defer cancel()
	return m.cli.Database(name).CreateCollection(ctx, `init`)
}

// DropDatabase 删除数据库。
func (m *mongoClient) DropDatabase(name string) error {
	ctx, cancel := m.ctx()
	defer cancel()
	return m.cli.Database(name).Drop(ctx)
}

// CreateUser 创建账号并授予库权限。
func (m *mongoClient) CreateUser(database, username, password, permission string) error {
	if !validMongoPermission(permission) {
		return errors.New(`不支持的权限类型`)
	}
	return m.runCommand(database, bson.D{
		{Key: `createUser`, Value: username},
		{Key: `pwd`, Value: password},
		{Key: `roles`, Value: bson.A{bson.D{{Key: `role`, Value: permission}, {Key: `db`, Value: database}}}},
	})
}

// ChangePassword 修改账号密码。
func (m *mongoClient) ChangePassword(database, username, password string) error {
	return m.runCommand(database, bson.D{
		{Key: `updateUser`, Value: username},
		{Key: `pwd`, Value: password},
	})
}

// ChangePrivileges 变更账号对库的权限。
func (m *mongoClient) ChangePrivileges(database, username, permission string) error {
	if !validMongoPermission(permission) {
		return errors.New(`不支持的权限类型`)
	}
	return m.runCommand(database, bson.D{
		{Key: `updateUser`, Value: username},
		{Key: `roles`, Value: bson.A{bson.D{{Key: `role`, Value: permission}, {Key: `db`, Value: database}}}},
	})
}

// Close 释放 MongoDB 连接。
func (m *mongoClient) Close() {
	if m.cli != nil {
		_ = m.cli.Disconnect(context.Background())
	}
}

// mongoStatusPaths serverStatus 中需要采集的字段（点号路径，便于按层取值）。
var mongoStatusPaths = []string{
	`version`, `uptime`,
	`connections.current`, `connections.available`, `connections.totalCreated`,
	`opcounters.insert`, `opcounters.query`, `opcounters.update`,
	`opcounters.delete`, `opcounters.command`, `opcounters.getmore`,
	`mem.resident`, `mem.virtual`,
	`network.bytesIn`, `network.bytesOut`,
}

// ServerStatus 读取 serverStatus 关键指标（扁平化为「点号路径 → 字符串」）。
func (m *mongoClient) ServerStatus() (map[string]string, error) {
	ctx, cancel := m.ctx()
	defer cancel()
	var raw bson.M
	if err := m.cli.Database(`admin`).RunCommand(ctx, bson.D{{Key: `serverStatus`, Value: 1}}).Decode(&raw); err != nil {
		return nil, mongoCommandError(err)
	}
	out := make(map[string]string, len(mongoStatusPaths))
	for _, path := range mongoStatusPaths {
		if v, ok := mongoLookup(raw, path); ok {
			out[path] = fmt.Sprintf(`%v`, v)
		}
	}
	return out, nil
}

// mongoLookup 按点号路径在嵌套文档中取值（兼容 bson.M / bson.D 两种解码形态）。
func mongoLookup(doc bson.M, path string) (interface{}, bool) {
	var cur interface{} = doc
	for _, part := range strings.Split(path, `.`) {
		switch v := cur.(type) {
		case bson.M:
			next, ok := v[part]
			if !ok {
				return nil, false
			}
			cur = next
		case bson.D:
			found := false
			for _, e := range v {
				if strings.Compare(e.Key, part) == 0 {
					cur = e.Value
					found = true
					break
				}
			}
			if !found {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return cur, true
}

// runCommand 执行库级命令。
func (m *mongoClient) runCommand(database string, cmd bson.D) error {
	ctx, cancel := m.ctx()
	defer cancel()
	res := m.cli.Database(database).RunCommand(ctx, cmd)
	if err := res.Err(); err != nil {
		return mongoCommandError(err)
	}
	return nil
}

// mongoCommandError 将 mongo 命令错误转为友好文案。
func mongoCommandError(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, `already exists`):
		return errors.New(`用户已存在`)
	case strings.Contains(msg, `UserNotFound`):
		return errors.New(`用户不存在`)
	case strings.Contains(msg, `Authentication failed`):
		return errors.New(`认证失败，请检查账号密码`)
	default:
		return err
	}
}

// validMongoPermission 校验 MongoDB 权限类型。
func validMongoPermission(p string) bool {
	switch p {
	case `dbOwner`, `read`, `readWrite`, `userAdmin`:
		return true
	default:
		return false
	}
}

// LoadUserPrivileges 读取账号对库的权限。
func (m *mongoClient) LoadUserPrivileges(database, username string) (string, error) {
	ctx, cancel := m.ctx()
	defer cancel()
	res := m.cli.Database(database).RunCommand(ctx, bson.D{
		{Key: `usersInfo`, Value: bson.A{bson.D{{Key: `user`, Value: username}, {Key: `db`, Value: database}}}},
	})
	var doc struct {
		Users []struct {
			Roles []struct {
				Role string `bson:"role"` // 角色名（权限类型）
				DB   string `bson:"db"`   // 角色归属的库
			} `bson:"roles"` // 账号拥有的角色列表
		} `bson:"users"` // usersInfo 返回的账号列表
	}
	if err := res.Decode(&doc); err != nil {
		return ``, err
	}
	for _, u := range doc.Users {
		for _, r := range u.Roles {
			if strings.Compare(r.DB, database) == 0 && validMongoPermission(r.Role) {
				return r.Role, nil
			}
		}
	}
	return ``, nil
}

// DropUser 删除账号。
func (m *mongoClient) DropUser(database, username string) error {
	return m.runCommand(database, bson.D{{Key: `dropUser`, Value: username}})
}
