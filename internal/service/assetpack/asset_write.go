// asset_write.go 资产的落库：按分区幂等 upsert，新增走 DoNothing、
// 更新走 UpdateAll，冲突键为分区幂等键。
package assetpack

import (
	"reflect"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"

	"gorm.io/gorm/clause"
)

// sectionWrite 单个分区待写入的两批记录（新增 / 覆盖更新）。
type sectionWrite struct {
	create reflect.Value
	update reflect.Value
}

// importSection 写入单个分区。
func importSection(p assetpack.ImportSectionParams) error {
	w := splitSectionRows(p)
	if w.create.Len() > 0 {
		if err := p.DB.Clauses(clause.OnConflict{
			Columns:   p.Columns,
			DoNothing: true,
		}).Create(w.create.Interface()).Error; err != nil {
			return err
		}
		p.Stat.Created = w.create.Len()
	}
	if w.update.Len() > 0 {
		if err := p.DB.Clauses(clause.OnConflict{
			Columns:   p.Columns,
			UpdateAll: true,
		}).Create(w.update.Interface()).Error; err != nil {
			return err
		}
		p.Stat.Updated = w.update.Len()
	}
	return nil
}

// splitSectionRows 按库里是否已有同一幂等键，把记录分成新增 / 更新两批。
// 导入记录不带源库自增主键，先把 Id 置零，避免主键冲突。
func splitSectionRows(p assetpack.ImportSectionParams) sectionWrite {
	rows := p.Rows
	elemType := reflect.SliceOf(rows.Type().Elem())
	w := sectionWrite{
		create: reflect.MakeSlice(elemType, 0, rows.Len()),
		update: reflect.MakeSlice(elemType, 0, rows.Len()),
	}
	for i := 0; i < rows.Len(); i++ {
		elem := rows.Index(i) // *T
		ident := identityKey(elem, p.Fields)
		zeroId(elem)
		if !p.Existing[ident] {
			w.create = reflect.Append(w.create, elem)
			continue
		}
		if p.Overwrite {
			w.update = reflect.Append(w.update, elem)
			continue
		}
		p.Stat.Skipped++
	}
	return w
}
