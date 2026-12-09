// fields.go 按数据库类型声明「连接配置」字段要求。
//
// 前后端共用同一口径：前端据此渲染/校验新建实例表单（见
// frontend/management/src/views/Database/instanceFormShared.ts），后端据此
// 校验创建请求，避免对缓存类实例强要管理账号或密码。
package database

import "strings"

// ConnectionFields 某类型实例连接表单的字段定义。
//
// 缓存类（Redis / Valkey）只有地址、端口与访问密码（requirepass，可为空），
// 没有管理账号与初始库概念，面板侧也未实现其 TLS 配置；SQL / MongoDB 类
// 需要管理账号，远程实例默认必须提供密码。
type ConnectionFields struct {
	Username                  bool // 管理账号是否显示且必填
	InitialDB                 bool // 初始库是否显示
	PasswordRequiredForRemote bool // 远程实例是否必须提供访问密码
	TLS                       bool // 是否显示 TLS / 客户端证书选项
}

// FieldsOf 返回指定类型的连接字段定义。
// mariadb 归 mysql 组、valkey 归 redis 组；未知类型按 SQL 类保守处理。
func FieldsOf(dbType string) ConnectionFields {
	if strings.Compare(NormalizeType(dbType), TypeRedis) == 0 {
		return ConnectionFields{}
	}
	return ConnectionFields{
		Username:                  true,
		InitialDB:                 true,
		PasswordRequiredForRemote: true,
		TLS:                       true,
	}
}
