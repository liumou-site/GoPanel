// egress.go 容器主动出站隔离策略（仅落库“已开启”的策略）。
//
// 规则本身属于宿主机防火墙状态，数据库只保存用户意图与最近一次容器身份；
// 面板启动、容器重建或防火墙重启后由服务层按该表重新下发规则。
package container

import "time"

// EgressPolicyTable 容器出站隔离策略表名。
const EgressPolicyTable = `container_egress_policy`

// EgressPolicy 一个已开启“禁止主动出站”的容器策略。
//
// 以 (engine, container_name) 作为稳定标识：容器重建后 ID 会变化，但同名容器
// 仍应继承策略；container_id 仅用于当前运行实例的定位与排障。
type EgressPolicy struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Engine        string    `gorm:"size:32;not null;uniqueIndex:idx_container_egress_identity" json:"engine"`
	ContainerName string    `gorm:"size:255;not null;uniqueIndex:idx_container_egress_identity" json:"container_name"`
	ContainerID   string    `gorm:"size:64;index" json:"container_id"`
	RuleTag       string    `gorm:"size:64;not null;index" json:"rule_tag"`
	IPv4          string    `gorm:"size:64" json:"ipv4"`
	IPv6          string    `gorm:"size:128" json:"ipv6"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TableName 实现 gorm 表名接口。
func (EgressPolicy) TableName() string { return EgressPolicyTable }
