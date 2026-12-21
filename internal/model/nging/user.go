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

// gopanel_user.go 用户体系框架表的 GORM 模型（替代 install.sql 建表）。
//
// 字段名与 webcore dbschema 保持一致（session 契约与 StructToForm 回填依赖），
// 表名/列名保留 nging_ 前缀与蛇形列名（webcore 框架层经桥接读写同表）。
// 原 MySQL DDL 的 enum 列统一用定长 string 表达（框架写入 'Y'/'N' 等枚举值）。

// User 用户（gopanel_user）
type User struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id"`                                         // 主键ID
	Username    string `gorm:"size:60;not null;uniqueIndex:idx_gopanel_user_username" json:"username"` // 用户名
	Email       string `gorm:"size:50;not null;default:''" json:"email"`                               // 邮箱地址
	Mobile      string `gorm:"size:15;not null;default:''" json:"mobile"`                              // 手机号
	Password    string `gorm:"size:64;not null;default:''" json:"-"`                                   // 登录密码（bcrypt 密文，json:- 不输出）
	SafePwd     string `gorm:"column:safe_pwd;size:64;not null;default:''" json:"-"`                   // 安全码（密文，json:- 不输出）
	SessionId   string `gorm:"column:session_id;size:64;not null;default:''" json:"-"`                 // 会话ID
	Avatar      string `gorm:"size:200;not null;default:''" json:"avatar"`                             // 头像URL
	Gender      string `gorm:"size:6;not null;default:'secret'" json:"gender"`                         // 性别（secret/male/female）
	LastLogin   uint   `gorm:"column:last_login;not null;default:0" json:"last_login"`                 // 最近登录时间（Unix 秒）
	LastIp      string `gorm:"column:last_ip;size:150;not null;default:''" json:"last_ip"`             // 最近登录IP
	LoginFails  uint   `gorm:"column:login_fails;not null;default:0" json:"login_fails"`               // 连续登录失败次数
	Disabled    string `gorm:"size:1;not null;default:'N'" json:"disabled"`                            // 是否禁用（Y/N）
	Online      string `gorm:"size:1;not null;default:'N'" json:"online"`                              // 是否在线（Y/N）
	AuthVersion uint   `gorm:"column:auth_version;not null;default:1" json:"-"`                        // 认证版本，改密/禁用时递增以吊销旧会话
	Created     uint   `gorm:"not null;default:0" json:"created"`                                      // 创建时间（Unix 秒）
	Updated     uint   `gorm:"not null;default:0" json:"updated"`                                      // 更新时间（Unix 秒）
	FileSize    uint64 `gorm:"column:file_size;not null;default:0" json:"file_size"`                   // 文件总大小（字节）
	FileNum     uint64 `gorm:"column:file_num;not null;default:0" json:"file_num"`                     // 文件数量
}

// TableName 表名
func (User) TableName() string { return `gopanel_user` }

// LoginLog 登录日志（gopanel_login_log；webcore 登录链写入）
type LoginLog struct {
	Id         uint   `gorm:"primaryKey;column:id" json:"id"`                                                                              // 主键ID
	OwnerType  string `gorm:"column:owner_type;size:30;not null;default:''" json:"owner_type"`                                             // 所有者类型
	OwnerId    uint64 `gorm:"column:owner_id;not null;default:0" json:"owner_id"`                                                          // 所有者ID
	SessionId  string `gorm:"column:session_id;size:64;not null;default:''" json:"-"`                                                      // 会话ID
	Username   string `gorm:"size:60;not null;default:'';index:idx_loginlog_username_created,priority:1" json:"username"`                  // 用户名
	AuthType   string `gorm:"column:auth_type;size:30;not null;default:''" json:"auth_type"`                                               // 认证方式（password/key）
	Errpwd     string `gorm:"column:errpwd;size:255;not null;default:''" json:"errpwd"`                                                    // 错误密码
	IpAddress  string `gorm:"column:ip_address;size:100;not null;default:'';index:idx_loginlog_ip_address" json:"ip_address"`              // IP地址
	IpLocation string `gorm:"column:ip_location;size:200;not null;default:''" json:"ip_location"`                                          // IP归属地
	UserAgent  string `gorm:"column:user_agent;type:text;not null" json:"user_agent"`                                                      // 用户代理（UA）
	Success    string `gorm:"size:1;not null;default:'Y'" json:"success"`                                                                  // 成功（Y/N）
	Failmsg    string `gorm:"column:failmsg;size:255;not null;default:''" json:"failmsg"`                                                  // 失败原因
	Day        string `gorm:"size:10;not null;default:'';index:idx_loginlog_day" json:"day"`                                               // 日期（YYYY-MM-DD）
	Created    uint   `gorm:"not null;default:0;index:idx_loginlog_created;index:idx_loginlog_username_created,priority:2" json:"created"` // 创建时间（Unix 秒）
}

// TableName 表名
func (LoginLog) TableName() string { return `gopanel_login_log` }
