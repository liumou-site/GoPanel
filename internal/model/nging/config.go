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

// nging_config.go 系统设置与验证码表的 GORM 模型（替代 install.sql 建表）。

// Config 系统设置（nging_config；复合主键 key+group，webcore settings 读写）
type Config struct {
	Key         string `gorm:"primaryKey;column:key;size:60" json:"key"`        // 配置键名
	Group       string `gorm:"primaryKey;column:group;size:60" json:"group"`    // 配置分组
	Label       string `gorm:"size:100;not null;default:''" json:"label"`       // 展示名称
	Value       string `gorm:"type:text" json:"value"`                          // 配置值
	Description string `gorm:"size:255;not null;default:''" json:"description"` // 描述说明
	Type        string `gorm:"size:30;not null;default:''" json:"type"`         // 配置类型（text/number/boolean/...）
	Sort        uint   `gorm:"not null;default:0" json:"sort"`                  // 排序（越小越靠前）
	Disabled    string `gorm:"size:1;not null;default:'N'" json:"disabled"`     // 是否禁用（Y/N）
	Encrypted   string `gorm:"size:1;not null;default:'N'" json:"encrypted"`    // 是否加密存储（Y/N）
	Updated     uint   `gorm:"not null;default:0" json:"updated"`               // 更新时间（Unix 秒）
}

// TableName 表名
func (Config) TableName() string { return `nging_config` }

// CodeVerification 验证码（nging_code_verification）
type CodeVerification struct {
	Id         uint64 `gorm:"primaryKey;column:id" json:"id"`                                    // 主键ID
	Code       string `gorm:"column:code;size:20;not null;default:''" json:"code"`               // 验证码
	Created    uint   `gorm:"not null;default:0" json:"created"`                                 // 创建时间（Unix 秒）
	OwnerId    uint64 `gorm:"column:owner_id;not null;default:0" json:"owner_id"`                // 所有者ID
	OwnerType  string `gorm:"column:owner_type;size:30;not null;default:''" json:"owner_type"`   // 所有者类型
	Used       uint   `gorm:"not null;default:0" json:"used"`                                    // 是否已使用（0/1）
	Purpose    string `gorm:"size:60;not null;default:''" json:"purpose"`                        // 用途
	Start      uint   `gorm:"column:start;not null;default:0" json:"start"`                      // 生效开始时间（Unix 秒）
	End        uint   `gorm:"column:end;not null;default:0" json:"end"`                          // 有效期结束时间（Unix 秒）
	Disabled   string `gorm:"size:1;not null;default:'N'" json:"disabled"`                       // 是否禁用（Y/N）
	SendMethod string `gorm:"column:send_method;size:60;not null;default:''" json:"send_method"` // 发送方式（邮件/短信）
	SendTo     string `gorm:"column:send_to;size:200;not null;default:''" json:"send_to"`        // 发送目标（邮箱/手机号）
}

// TableName 表名
func (CodeVerification) TableName() string { return `nging_code_verification` }

// SendingLog 发信日志（nging_sending_log）
type SendingLog struct {
	Id              uint64 `gorm:"primaryKey;column:id" json:"id"`                                     // 主键ID
	Created         uint   `gorm:"not null;default:0" json:"created"`                                  // 创建时间（Unix 秒）
	SentAt          uint   `gorm:"column:sent_at;not null;default:0" json:"sent_at"`                   // 发送时间（Unix 秒）
	SourceId        uint64 `gorm:"column:source_id;not null;default:0" json:"source_id"`               // 来源ID
	SourceType      string `gorm:"column:source_type;size:60;not null;default:''" json:"source_type"`  // 来源类型
	Method          string `gorm:"size:60;not null;default:''" json:"method"`                          // 发送方式（邮件/短信）
	To              string `gorm:"size:255;not null;default:''" json:"to"`                             // 收件人地址
	Provider        string `gorm:"size:60;not null;default:''" json:"provider"`                        // 服务商
	Result          string `gorm:"type:text;not null" json:"result"`                                   // 发送结果
	Status          string `gorm:"size:30;not null;default:''" json:"status"`                          // 状态（success/fail）
	Retries         uint   `gorm:"column:retries;not null;default:0" json:"retries"`                   // 重试次数
	Content         string `gorm:"type:text;not null" json:"content"`                                  // 邮件内容
	Params          string `gorm:"type:text;not null" json:"params"`                                   // 模板参数（JSON）
	AppointmentTime uint   `gorm:"column:appointment_time;not null;default:0" json:"appointment_time"` // 预约发送时间（Unix 秒，0=立即）
}

// TableName 表名
func (SendingLog) TableName() string { return `nging_sending_log` }
