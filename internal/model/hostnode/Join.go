// Join.go 节点注册令牌（注册命令）模型。
//
// 与 HostNode 的分工：主节点**不添加节点**，只签发注册令牌（一枚一行）；
// 节点自己执行注册命令时携带令牌向主节点自报身份，主节点校验通过后才
// 创建对应的 host_node 记录（见 service/hostnode.Register）。因此
// node_join 的行是「待领取的入场券」，不是节点。
package hostnode

// NodeJoin 节点注册令牌（表 node_join）。
type NodeJoin struct {
	Id       uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                   // 主键ID
	Uuid     string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`    // 全局标识（UUIDv7）
	Token    string `gorm:"column:token;size:128" json:"token" xml:"token"`            // 注册令牌密文（ContextHostNodeToken）
	Remark   string `gorm:"column:remark;size:255" json:"remark" xml:"remark"`         // 备注（签发时填写，便于区分多枚令牌）
	UsedAt   uint   `gorm:"column:used_at" json:"used_at" xml:"used_at"`               // 首次注册时间（Unix 秒，0=尚未被任何节点使用）
	NodeUuid string `gorm:"column:node_uuid;size:36" json:"node_uuid" xml:"node_uuid"` // 注册成功后创建的节点 UUID
	Created  uint   `gorm:"column:created" json:"created" xml:"created"`               // 创建时间（Unix 秒）
	Updated  uint   `gorm:"column:updated" json:"updated" xml:"updated"`               // 更新时间（Unix 秒）
}

// TableName 表名
func (NodeJoin) TableName() string { return `node_join` }
