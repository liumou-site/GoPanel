// model.go KV 域的落库实体与领域说明。
//
// 由 GORM 直读，字段与框架生成的表结构保持一致。
//
// 字段说明：
//   - type='root' 的行为「类型定义行」，其余行的 type 指向某个类型行的 key
//   - description / help 为展示用说明文案（管理后台「元数据」页面）
//   - sort 用于类型定义的排序（repository 的 TypeList 按其升序返回）
//
// 注意：JSON 标签为小写（与 hostnode / upstream 等新四层模型一致），
// 前端 SPA 按小写字段名读取；Go 模板直接访问结构体字段，互不影响。
package kv

// KV 系统键值对（对应框架 gopanel_kv 数据表，IP 白名单、安全入口等配置存于此）。
type KV struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id"`                      // 主键ID
	Key          string `gorm:"column:key;size:60;index" json:"key"`                 // 公钥记录
	Value        string `gorm:"column:value;type:text" json:"value"`                 // 档位
	Type         string `gorm:"column:type;size:30;index" json:"type"`               // 密钥类型
	ChildKeyType string `gorm:"column:child_key_type;size:30" json:"child_key_type"` // 子键类型
	Description  string `gorm:"column:description;size:255" json:"description"`      // 描述
	Help         string `gorm:"column:help;type:text" json:"help"`                   // 帮助说明
	Sort         uint   `gorm:"column:sort;index" json:"sort"`                       // 排序（越小越靠前）
	Created      uint   `gorm:"column:created" json:"created"`                       // 创建时间（Unix 秒）
	Updated      uint   `gorm:"column:updated" json:"updated"`                       // 更新时间（Unix 秒）
}

// TableName 表名
func (KV) TableName() string { return `gopanel_kv` }
