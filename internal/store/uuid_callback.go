// uuid_callback.go 资产全局标识（UUIDv7）的统一生成回调。
//
// 设计要点：
//   - 每个资产除自增 id 外，另有一个独立的 uuid 字段（column:uuid，唯一索引）；
//   - uuid 只能在应用层生成（SQLite 无 uuid 函数、Postgres 仅提供 v4、MySQL 为 v1）；
//   - 通过 GORM Create 全局回调，在 SQL 执行前用反射找出名为 Uuid 的字符串字段，
//     为空则填充 UUIDv7（时间有序，索引无碎片）。因此任何写入路径都无需各自生成；
//   - 单条结构体与批量切片（[]T / []*T）均处理。
package store

import (
	"reflect"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// uuidFieldName 资产全局标识字段名。
const uuidFieldName = `Uuid`

// registerUUIDCallback 在 Create 链（gorm:create 之前）注册 uuid 填充回调。
func registerUUIDCallback(db *gorm.DB) error {
	return db.Callback().Create().Before(`gorm:create`).
		Register(`biz:uuid-v7`, func(tx *gorm.DB) {
			if tx.Statement == nil || tx.Statement.Dest == nil {
				return
			}
			fillUUID(tx.Statement.Dest)
		})
}

// fillUUID 对单条或批量目标填充 uuid。
func fillUUID(dest interface{}) {
	rv := reflect.ValueOf(dest)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Struct:
		fillOneUUID(rv)
	case reflect.Slice:
		for i := 0; i < rv.Len(); i++ {
			elem := rv.Index(i)
			if elem.Kind() == reflect.Pointer {
				elem = elem.Elem()
			}
			if elem.Kind() == reflect.Struct {
				fillOneUUID(elem)
			}
		}
	}
}

// fillOneUUID 给结构体的空 Uuid 字段填充 UUIDv7。
func fillOneUUID(rv reflect.Value) {
	field := rv.FieldByName(uuidFieldName)
	if !field.IsValid() || field.Kind() != reflect.String || strings.Compare(field.String(), ``) != 0 {
		return
	}
	value, err := uuid.NewV7()
	if err != nil {
		return
	}
	if field.CanSet() {
		field.SetString(value.String())
	}
}
