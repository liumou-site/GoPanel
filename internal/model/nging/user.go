/*
   GoPanel is a web hosting control panel (a fork of Nging)
   Copyright (C) 2018-present 坐公交也用券 <liumou.site@qq.com>

   This program is free software: you can redistribute it and/or modify
   it under the terms of the GNU Affero General Public License as published
   by the Free Software Foundation, either version 3 of the License, or
   (at your option) any later version.

   This program is distributed in the hope that it will be useful,
   but WITHOUT ANY WARRANTY; without even the implied warranty of
   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
   GNU Affero General Public License for more details.

   You should have received a copy of the GNU Affero General Public License
   along with this program.  If not, see <https://www.gnu.org/licenses/>.
*/

package nging

// nging_user.go 用户体系框架表的 GORM 模型（替代 install.sql 建表）。
//
// 字段名与 webcore dbschema 保持一致（session 契约与 StructToForm 回填依赖），
// 表名/列名保留 nging_ 前缀与蛇形列名（webcore 框架层经桥接读写同表）。
// 原 MySQL DDL 的 enum 列统一用定长 string 表达（框架写入 'Y'/'N' 等枚举值）。

// User 用户（nging_user）
type User struct {
	Id         uint   `gorm:"primaryKey;column:id" json:"id"`                                       // 主键ID
	Username   string `gorm:"size:60;not null;uniqueIndex:idx_nging_user_username" json:"username"` // 用户名
	Email      string `gorm:"size:50;not null;default:''" json:"email"`                             // 邮箱地址
	Mobile     string `gorm:"size:15;not null;default:''" json:"mobile"`                            // 手机号
	Password   string `gorm:"size:64;not null;default:''" json:"-"`                                 // 登录密码（bcrypt 密文，json:- 不输出）
	SafePwd    string `gorm:"column:safe_pwd;size:64;not null;default:''" json:"-"`                 // 安全码（密文，json:- 不输出）
	SessionId  string `gorm:"column:session_id;size:64;not null;default:''" json:"-"`               // 会话ID
	Avatar     string `gorm:"size:200;not null;default:''" json:"avatar"`                           // 头像URL
	Gender     string `gorm:"size:6;not null;default:'secret'" json:"gender"`                       // 性别（secret/male/female）
	LastLogin  uint   `gorm:"column:last_login;not null;default:0" json:"last_login"`               // 最近登录时间（Unix 秒）
	LastIp     string `gorm:"column:last_ip;size:150;not null;default:''" json:"last_ip"`           // 最近登录IP
	LoginFails uint   `gorm:"column:login_fails;not null;default:0" json:"login_fails"`             // 连续登录失败次数
	Disabled   string `gorm:"size:1;not null;default:'N'" json:"disabled"`                          // 是否禁用（Y/N）
	Online     string `gorm:"size:1;not null;default:'N'" json:"online"`                            // 是否在线（Y/N）
	RoleIds    string `gorm:"column:role_ids;type:text;not null" json:"role_ids"`                   // 角色ID列表
	Created    uint   `gorm:"not null;default:0" json:"created"`                                    // 创建时间（Unix 秒）
	Updated    uint   `gorm:"not null;default:0" json:"updated"`                                    // 更新时间（Unix 秒）
	FileSize   uint64 `gorm:"column:file_size;not null;default:0" json:"file_size"`                 // 文件总大小（字节）
	FileNum    uint64 `gorm:"column:file_num;not null;default:0" json:"file_num"`                   // 文件数量
}

// TableName 表名
func (User) TableName() string { return `nging_user` }

// LoginLog 登录日志（nging_login_log；webcore 登录链写入）
type LoginLog struct {
	Id         uint   `gorm:"primaryKey;column:id" json:"id"`                                     // 主键ID
	OwnerType  string `gorm:"column:owner_type;size:30;not null;default:''" json:"owner_type"`    // 所有者类型
	OwnerId    uint64 `gorm:"column:owner_id;not null;default:0" json:"owner_id"`                 // 所有者ID
	SessionId  string `gorm:"column:session_id;size:64;not null;default:''" json:"-"`             // 会话ID
	Username   string `gorm:"size:60;not null;default:''" json:"username"`                        // 用户名
	AuthType   string `gorm:"column:auth_type;size:30;not null;default:''" json:"auth_type"`      // 认证方式（password/key）
	Errpwd     string `gorm:"column:errpwd;size:255;not null;default:''" json:"errpwd"`           // 错误密码
	IpAddress  string `gorm:"column:ip_address;size:100;not null;default:''" json:"ip_address"`   // IP地址
	IpLocation string `gorm:"column:ip_location;size:200;not null;default:''" json:"ip_location"` // IP归属地
	UserAgent  string `gorm:"column:user_agent;type:text;not null" json:"user_agent"`             // 用户代理（UA）
	Success    string `gorm:"size:1;not null;default:'Y'" json:"success"`                         // 成功（Y/N）
	Failmsg    string `gorm:"column:failmsg;size:255;not null;default:''" json:"failmsg"`         // 失败原因
	Day        string `gorm:"size:10;not null;default:''" json:"day"`                             // 日期（YYYY-MM-DD）
	Created    uint   `gorm:"not null;default:0" json:"created"`                                  // 创建时间（Unix 秒）
}

// TableName 表名
func (LoginLog) TableName() string { return `nging_login_log` }

// UserRole 用户角色（nging_user_role）
type UserRole struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id"`                       // 主键ID
	Name        string `gorm:"size:60;not null" json:"name"`                         // 名称
	Description string `gorm:"size:255;not null" json:"description"`                 // 描述
	Created     uint   `gorm:"not null;default:0" json:"created"`                    // 创建时间（Unix 秒）
	Updated     uint   `gorm:"not null;default:0" json:"updated"`                    // 更新时间（Unix 秒）
	Disabled    string `gorm:"size:1;not null;default:'N'" json:"disabled"`          // 是否禁用（Y/N）
	ParentId    uint   `gorm:"column:parent_id;not null;default:0" json:"parent_id"` // 父级角色ID
}

// TableName 表名
func (UserRole) TableName() string { return `nging_user_role` }

// UserRolePermission 角色权限（nging_user_role_permission；复合主键 role_id+type）
type UserRolePermission struct {
	RoleId     uint   `gorm:"primaryKey;column:role_id" json:"role_id"`               // 角色ID
	Type       string `gorm:"primaryKey;column:type;size:30" json:"type"`             // 权限类型（menu/api/...）
	Permission string `gorm:"column:permission;type:text;not null" json:"permission"` // 权限列表
}

// TableName 表名
func (UserRolePermission) TableName() string { return `nging_user_role_permission` }

// UserOauth 第三方登录绑定（nging_user_oauth）
type UserOauth struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id"`                                // 主键ID
	Uid          uint   `gorm:"column:uid;not null;default:0" json:"uid"`                      // 用户ID
	Name         string `gorm:"size:30;not null;default:''" json:"name"`                       // 名称
	NickName     string `gorm:"column:nick_name;size:30;not null;default:''" json:"nick_name"` // 昵称
	UnionId      string `gorm:"column:union_id;size:100;not null;default:''" json:"union_id"`  // UnionID
	OpenId       string `gorm:"column:open_id;size:100;not null;default:''" json:"open_id"`    // OpenID
	Type         string `gorm:"size:30;not null;default:'nging'" json:"type"`                  // OAuth 提供商（github/wechat/...）
	Avatar       string `gorm:"size:200;not null;default:''" json:"avatar"`                    // 头像URL
	Email        string `gorm:"size:100;not null;default:''" json:"email"`                     // 邮箱地址
	Mobile       string `gorm:"size:20;not null;default:''" json:"mobile"`                     // 手机号
	AccessToken  string `gorm:"column:access_token;size:2000;not null;default:''" json:"-"`    // 访问令牌（密文）
	RefreshToken string `gorm:"column:refresh_token;size:2000;not null;default:''" json:"-"`   // 刷新令牌（密文）
	Expired      uint   `gorm:"not null;default:0" json:"expired"`                             // 过期时间（Unix 秒）
	Created      uint   `gorm:"not null;default:0" json:"created"`                             // 创建时间（Unix 秒）
	Updated      uint   `gorm:"not null;default:0" json:"updated"`                             // 更新时间（Unix 秒）
}

// TableName 表名
func (UserOauth) TableName() string { return `nging_user_oauth` }
