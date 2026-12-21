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

// gopanel_operation_log.go 操作日志（gopanel_operation_log）的 GORM 模型。
//
// 与登录日志（gopanel_login_log 只回答「谁登录了」）分工不同，本表回答
// 「谁做了什么、从哪来、成没成」，覆盖三类事件：
//
//   - write  面板写操作（POST/PUT/PATCH/DELETE，由中间件自动采集）
//   - login  登录链路事件（成功 / 失败 / 登出）
//   - block  访问被拦截（IP 锁定、安全入口、未登录、白名单等）
//
// 表名沿用 nging_ 前缀，与其余框架表保持同一命名口径。
// 不落请求体：面板接口的载荷里常含口令、密钥与私钥，日志一旦带上这些
// 内容，日志本身就成了泄漏面（只保留路径、账号、来源、结果与耗时）。

// 事件分类（category 列取值）
const (
	OperationCategoryWrite = `write` // 面板写操作
	OperationCategoryLogin = `login` // 登录链路事件
	OperationCategoryBlock = `block` // 访问被拦截
)

// 动作标识（action 列取值，前端按此做筛选项与文案映射）
const (
	OperationActionLogin          = `login`           // 登录成功
	OperationActionLoginFail      = `login_fail`      // 登录失败
	OperationActionLogout         = `logout`          // 登出
	OperationActionCreate         = `create`          // 新增
	OperationActionUpdate         = `update`          // 修改
	OperationActionDelete         = `delete`          // 删除
	OperationActionBlockLock      = `block_lock`      // 登录失败锁定拦截
	OperationActionBlockEntry     = `block_entry`     // 安全入口拦截
	OperationActionBlockAuth      = `block_auth`      // 未登录 / 会话失效拦截
	OperationActionBlockOther     = `block_other`     // 其它拦截（IP 白名单、Host 白名单等）
	OperationActionDesktopSession = `desktop_session` // 远程桌面会话建立 / 断开
	OperationActionUnspecified    = `other`           // 未归类（兜底）
)

// OperationLog 操作日志（gopanel_operation_log）
type OperationLog struct {
	Id        uint   `gorm:"primaryKey;column:id" json:"id"`                                                                                   // 主键ID
	Category  string `gorm:"size:20;not null;default:'';index:idx_oplog_category;index:idx_oplog_category_created,priority:1" json:"category"` // 事件分类（write/login/block）
	Action    string `gorm:"size:30;not null;default:'';index:idx_oplog_action" json:"action"`                                                 // 动作标识
	Username  string `gorm:"size:60;not null;default:'';index:idx_oplog_username" json:"username"`                                             // 操作账号
	APIKeyID  string `gorm:"column:api_key_id;size:64;not null;default:'';index:idx_oplog_api_key" json:"api_key_id"`                          // API Key ID（API Key 调用时填写）
	Method    string `gorm:"size:10;not null;default:''" json:"method"`                                                                        // HTTP 方法
	Path      string `gorm:"size:200;not null;default:'';index:idx_oplog_path" json:"path"`                                                    // 请求路径（优先路由模板）
	Status    int    `gorm:"not null;default:0" json:"status"`                                                                                 // HTTP 状态码
	Success   string `gorm:"size:1;not null;default:'Y';index:idx_oplog_success" json:"success"`                                               // 成功（Y/N）
	Message   string `gorm:"size:255;not null;default:''" json:"message"`                                                                      // 结果说明 / 失败原因
	IpAddress string `gorm:"column:ip_address;size:100;not null;default:'';index:idx_oplog_ip" json:"ip_address"`                              // IP地址
	UserAgent string `gorm:"column:user_agent;size:255;not null;default:''" json:"user_agent"`                                                 // 用户代理（截断保存）
	RequestId string `gorm:"column:request_id;size:64;not null;default:''" json:"request_id"`                                                  // 请求ID（关联应用日志）
	CostMs    int64  `gorm:"column:cost_ms;not null;default:0" json:"cost_ms"`                                                                 // 耗时（毫秒）
	Day       string `gorm:"size:10;not null;default:'';index:idx_oplog_day" json:"day"`                                                       // 日期（YYYY-MM-DD）
	Created   uint   `gorm:"not null;default:0;index:idx_oplog_created;index:idx_oplog_category_created,priority:2" json:"created"`            // 创建时间（Unix 秒）
}

// TableName 表名
func (OperationLog) TableName() string { return `gopanel_operation_log` }
