// command_rule.go 堡垒机命令规则（敏感命令库）。
//
// 规则在会话建立时一次性加载并编译成正则，命中即在输入侧拦截：
// 命中命令**不会**写入目标机 SSH 通道，只落一条拦截审计。
//
// 定位声明：命令拦截是「尽力而为」——base64 解码执行、脚本内命令、
// 全屏程序内部命令都可能绕过。产品口径是「审计为主、拦截为辅」。
package bastion

import "strings"

// 命令规则匹配方式取值
const (
	// MatchContains 子串匹配（默认）：`rm -rf` 可命中 `sudo rm -rf /tmp/x`
	MatchContains = `contains`
	// MatchRegex 正则匹配（全大写等写法无法覆盖时用）
	MatchRegex = `regex`
)

// CommandRule 敏感命令规则。
type CommandRule struct {
	Id      uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`           // 主键ID
	Cmd     string `gorm:"column:cmd;size:255" json:"cmd" xml:"cmd"`          // 命令或正则表达式
	Match   string `gorm:"column:match;size:20" json:"match" xml:"match"`     // 匹配方式：contains / regex
	Action  string `gorm:"column:action;size:20" json:"action" xml:"action"`  // 处置方式：block（当前固定）
	Remark  string `gorm:"column:remark;size:255" json:"remark" xml:"remark"` // 备注（为什么禁）
	Enable  bool   `gorm:"column:enable" json:"enable" xml:"enable"`          // 是否启用
	Builtin bool   `gorm:"column:builtin" json:"builtin" xml:"builtin"`       // 是否系统预置
	Created uint   `gorm:"column:created" json:"created" xml:"created"`       // 创建时间（Unix 秒）
	Updated uint   `gorm:"column:updated" json:"updated" xml:"updated"`       // 更新时间（Unix 秒）
}

// TableName 表名
func (CommandRule) TableName() string { return `bastion_command_rule` }

// Normalize 规范化：去空白、匹配方式与处置方式回落默认值
func (r *CommandRule) Normalize() {
	r.Cmd = strings.TrimSpace(r.Cmd)
	r.Remark = strings.TrimSpace(r.Remark)
	r.Match = strings.TrimSpace(r.Match)
	if strings.Compare(r.Match, ``) == 0 {
		r.Match = MatchContains
	}
	r.Action = `block`
}

// ValidMatch 匹配方式是否合法
func ValidMatch(v string) bool {
	return strings.Compare(v, MatchContains) == 0 || strings.Compare(v, MatchRegex) == 0
}

// Touch 写入时间戳
func (r *CommandRule) Touch(now uint) {
	if r.Created == 0 {
		r.Created = now
	}
	r.Updated = now
}

// CommandHit 命令审计记录（命中/拦截/普通执行都会留痕）。
type CommandHit struct {
	Id        uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                            // 主键ID
	SessionId string `gorm:"column:session_id;size:64;index" json:"session_id" xml:"session_id"` // 所属会话号
	Username  string `gorm:"column:username;size:100;index" json:"username" xml:"username"`      // 面板操作者
	HostUuid  string `gorm:"column:host_uuid;size:36;index" json:"host_uuid" xml:"host_uuid"`    // 目标主机 UUID
	HostName  string `gorm:"column:host_name;size:100" json:"host_name" xml:"host_name"`         // 目标主机名称
	Command   string `gorm:"column:command;size:1000" json:"command" xml:"command"`              // 命令行（超长截断）
	Blocked   bool   `gorm:"column:blocked" json:"blocked" xml:"blocked"`                        // 是否被拦截
	RuleId    uint   `gorm:"column:rule_id;index" json:"rule_id" xml:"rule_id"`                  // 命中规则 ID（0 表示未命中）
	RuleCmd   string `gorm:"column:rule_cmd;size:255" json:"rule_cmd" xml:"rule_cmd"`            // 命中规则原文（便于事后复核）
	ClientIp  string `gorm:"column:client_ip;size:64" json:"client_ip" xml:"client_ip"`          // 客户端 IP
	Created   uint   `gorm:"column:created;index" json:"created" xml:"created"`                  // 记录时间（Unix 秒）
}

// TableName 表名
func (CommandHit) TableName() string { return `bastion_command_hit` }
