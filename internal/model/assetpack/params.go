// params.go 导入导出的函数参数聚合（参数超过 4 个的函数统一收在这里）。
package assetpack

import (
	"reflect"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ImportSectionParams 单个资产分区的写入参数。
//
// 「冲突键」用列名 + 对应 Go 字段名两套表示：GORM 的 OnConflict 要列名，
// 判断「库里是否已有这条记录」要按字段取值拼键，两者无法互推。
type ImportSectionParams struct {
	DB        *gorm.DB        // 数据库连接
	Rows      reflect.Value   // 包内该分区的记录（[]*T）
	Stat      *SectionStat    // 统计项（写入后回填新增 / 更新 / 跳过数）
	Existing  map[string]bool // 库内已有幂等键集合
	Columns   []clause.Column // 冲突键列
	Fields    []string        // 冲突键对应的 Go 字段名
	Overwrite bool            // 幂等键冲突时是否覆盖更新
}
