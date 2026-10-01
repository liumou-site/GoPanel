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

// nging_task.go 定时任务域框架表的 GORM 模型（替代 install.sql 建表）。

// Task 定时任务（nging_task）
type Task struct {
	Id            uint   `gorm:"primaryKey;column:id" json:"id"`                                           // 主键ID
	Uid           uint   `gorm:"column:uid;not null;default:0" json:"uid"`                                 // 所属用户ID
	GroupId       uint   `gorm:"column:group_id;not null;default:0" json:"group_id"`                       // 任务分组ID
	Name          string `gorm:"size:100;not null;default:''" json:"name"`                                 // 任务名称
	Type          int    `gorm:"not null;default:0" json:"type"`                                           // 任务类型（0=shell脚本 1=URL请求）
	Description   string `gorm:"size:255;not null;default:''" json:"description"`                          // 任务描述
	CronSpec      string `gorm:"column:cron_spec;size:64;not null;default:''" json:"cron_spec"`            // Cron 表达式
	Concurrent    uint   `gorm:"not null;default:0" json:"concurrent"`                                     // 是否允许并发执行（0/1）
	Command       string `gorm:"type:text;not null" json:"command"`                                        // 执行命令
	WorkDirectory string `gorm:"column:work_directory;size:255;not null;default:''" json:"work_directory"` // 工作目录
	Env           string `gorm:"type:text;not null" json:"env"`                                            // 环境变量（KEY=VALUE 每行一个）
	Disabled      string `gorm:"size:1;not null;default:'N'" json:"disabled"`                              // 是否禁用（Y/N）
	EnableNotify  uint   `gorm:"column:enable_notify;not null;default:0" json:"enable_notify"`             // 失败时是否通知（0/1）
	NotifyEmail   string `gorm:"column:notify_email;size:255;not null;default:''" json:"notify_email"`     // 通知接收邮箱
	Timeout       uint64 `gorm:"not null;default:0" json:"timeout"`                                        // 超时时间（秒，0=不限）
	ExecuteTimes  uint   `gorm:"column:execute_times;not null;default:0" json:"execute_times"`             // 已执行次数
	PrevTime      uint   `gorm:"column:prev_time;not null;default:0" json:"prev_time"`                     // 上次执行时间（Unix 秒）
	Created       uint   `gorm:"not null;default:0" json:"created"`                                        // 创建时间（Unix 秒）
	Updated       uint   `gorm:"not null;default:0" json:"updated"`                                        // 更新时间（Unix 秒）
	ClosedLog     string `gorm:"column:closed_log;size:1;not null;default:'N'" json:"closed_log"`          // 是否关闭执行日志（Y/N）
}

// TableName 表名
func (Task) TableName() string { return `nging_task` }

// TaskGroup 任务分组（nging_task_group）
type TaskGroup struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id"`                         // 主键ID
	Uid         uint   `gorm:"column:uid;not null;default:0" json:"uid"`               // 用户ID
	Name        string `gorm:"size:100;not null;default:''" json:"name"`               // 名称
	Description string `gorm:"size:255;not null;default:''" json:"description"`        // 描述
	Created     uint   `gorm:"not null;default:0" json:"created"`                      // 创建时间（Unix 秒）
	Updated     uint   `gorm:"not null;default:0" json:"updated"`                      // 更新时间（Unix 秒）
	CmdPrefix   string `gorm:"column:cmd_prefix;type:text;not null" json:"cmd_prefix"` // 命令前缀
	CmdSuffix   string `gorm:"column:cmd_suffix;type:text;not null" json:"cmd_suffix"` // 命令后缀
}

// TableName 表名
func (TaskGroup) TableName() string { return `nging_task_group` }

// TaskLog 任务执行日志（nging_task_log）
type TaskLog struct {
	Id      uint64 `gorm:"primaryKey;column:id" json:"id"`                   // 主键ID
	TaskId  uint   `gorm:"column:task_id;not null;default:0" json:"task_id"` // 关联任务ID
	Output  string `gorm:"column:output;type:text;not null" json:"output"`   // 标准输出内容
	Error   string `gorm:"column:error;type:text;not null" json:"error"`     // 标准错误内容
	Status  string `gorm:"size:30;not null;default:''" json:"status"`        // 执行状态（success/fail）
	Elapsed uint   `gorm:"column:elapsed;not null;default:0" json:"elapsed"` // 耗时（毫秒）
	Created uint   `gorm:"not null;default:0" json:"created"`                // 执行时间（Unix 秒）
}

// TableName 表名
func (TaskLog) TableName() string { return `nging_task_log` }
