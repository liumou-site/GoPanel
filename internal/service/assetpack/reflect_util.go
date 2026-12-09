// reflect_util.go 资产包导入导出的反射小工具：幂等键与字段取值。
package assetpack

import (
	"reflect"
	"strings"

	"gorm.io/gorm/clause"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
)

// identityKey 拼出幂等键（字段值以 | 连接）。
func identityKey(ptr reflect.Value, fields []string) string {
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		parts = append(parts, stringField(ptr, f))
	}
	return strings.Join(parts, `|`)
}

// conflictColumns 把分区的幂等列名转成 GORM 冲突键。
func conflictColumns(sec section) []clause.Column {
	cols := make([]clause.Column, 0, len(sec.id.cols))
	for _, c := range sec.id.cols {
		cols = append(cols, clause.Column{Name: c})
	}
	return cols
}

// toColumnSelect 把列名切片转为 GORM Select 参数字符串。
func toColumnSelect(cols []string) string {
	return strings.Join(cols, `, `)
}

// stringField 取指针元素结构体中某字符串字段值。
func stringField(ptr reflect.Value, name string) string {
	elem := ptr.Elem()
	if f := elem.FieldByName(name); f.IsValid() {
		return f.String()
	}
	return ``
}

// zeroId 将指针元素的自增主键 Id 置零。
func zeroId(ptr reflect.Value) {
	if f := ptr.Elem().FieldByName(`Id`); f.IsValid() && f.CanSet() {
		f.SetUint(0)
	}
}

// findStat 按分区键取统计项。
func findStat(report *assetpack.Report, key string) *assetpack.SectionStat {
	for _, st := range report.Sections {
		if strings.Compare(st.Key, key) == 0 {
			return st
		}
	}
	return nil
}
