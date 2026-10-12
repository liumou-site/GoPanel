// Package assetpack 资产包服务：导出全部资产、引用校验、按 uuid 幂等 upsert。
package assetpack

import (
	"encoding/json"
	"reflect"
	"time"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/model/assetpack"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"

	"gorm.io/gorm/clause"
)

// Service 资产包服务。
type Service struct{}

// New 创建资产包服务。
func New() *Service { return &Service{} }

// Export 导出全部资产为资产包。
func (s *Service) Export() (*assetpack.Package, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	pkg := &assetpack.Package{
		Kind:       assetpack.PackageKind,
		Version:    assetpack.PackageVersion,
		ExportedAt: time.Now().Unix(),
		Assets:     map[string]json.RawMessage{},
	}
	for _, sec := range sections() {
		slice := sec.seed()
		if err := dbx.Order(`id ASC`).Find(slice).Error; err != nil {
			return nil, err
		}
		raw, err := json.Marshal(slice)
		if err != nil {
			return nil, err
		}
		pkg.Assets[sec.key] = raw
	}
	return pkg, nil
}

// Validate 校验资产包引用完整性（不落库）。
func (s *Service) Validate(pkg *assetpack.Package) (*assetpack.Report, error) {
	decoded, err := s.decode(pkg)
	if err != nil {
		return nil, err
	}
	dbSets, err := s.dbIdentitySets()
	if err != nil {
		return nil, err
	}
	return s.check(decoded, dbSets), nil
}

// Import 校验并按 uuid 幂等导入资产包。
func (s *Service) Import(pkg *assetpack.Package, opts *assetpack.ImportOptions) (*assetpack.Report, error) {
	if opts == nil {
		opts = &assetpack.ImportOptions{}
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	decoded, err := s.decode(pkg)
	if err != nil {
		return nil, err
	}
	dbSets, err := s.dbIdentitySets()
	if err != nil {
		return nil, err
	}
	report := s.check(decoded, dbSets)
	if !report.Ok || opts.DryRun {
		return report, nil
	}
	for _, sec := range sections() {
		rows := decoded[sec.key]
		stat := findStat(report, sec.key)
		createVals := reflect.MakeSlice(reflect.SliceOf(rows.Type().Elem()), 0, rows.Len())
		updateVals := reflect.MakeSlice(reflect.SliceOf(rows.Type().Elem()), 0, rows.Len())
		for i := 0; i < rows.Len(); i++ {
			elem := rows.Index(i) // *T
			ident := identityKey(elem, sec.idFields)
			zeroId(elem) // 导入记录不带源库自增主键，避免主键冲突
			if dbSets[sec.key][ident] {
				if opts.Overwrite {
					updateVals = reflect.Append(updateVals, elem)
				} else {
					stat.Skipped++
				}
			} else {
				createVals = reflect.Append(createVals, elem)
			}
		}
		conflictCols := make([]clause.Column, 0, len(sec.idCols))
		for _, c := range sec.idCols {
			conflictCols = append(conflictCols, clause.Column{Name: c})
		}
		if createVals.Len() > 0 {
			if err := dbx.Clauses(clause.OnConflict{
				Columns:   conflictCols,
				DoNothing: true,
			}).Create(createVals.Interface()).Error; err != nil {
				return nil, err
			}
			stat.Created = createVals.Len()
		}
		if updateVals.Len() > 0 {
			if err := dbx.Clauses(clause.OnConflict{
				Columns:   conflictCols,
				UpdateAll: true,
			}).Create(updateVals.Interface()).Error; err != nil {
				return nil, err
			}
			stat.Updated = updateVals.Len()
		}
	}
	return report, nil
}

// decode 解析各分区原始 JSON 为切片，返回 key → []*T 的反射值。
func (s *Service) decode(pkg *assetpack.Package) (map[string]reflect.Value, error) {
	if pkg == nil || pkg.Kind != assetpack.PackageKind {
		return nil, ErrInvalidPackage
	}
	result := map[string]reflect.Value{}
	for _, sec := range sections() {
		slice := sec.seed()
		if raw, ok := pkg.Assets[sec.key]; ok && len(raw) > 0 {
			if err := json.Unmarshal(raw, slice); err != nil {
				return nil, err
			}
		}
		result[sec.key] = reflect.ValueOf(slice).Elem()
	}
	return result, nil
}

// check 校验引用，构造报告。
func (s *Service) check(decoded map[string]reflect.Value, dbSets map[string]map[string]bool) *assetpack.Report {
	pkgSets := map[string]map[string]bool{}
	for _, sec := range sections() {
		rows := decoded[sec.key]
		set := map[string]bool{}
		for i := 0; i < rows.Len(); i++ {
			set[identityKey(rows.Index(i), sec.idFields)] = true
		}
		pkgSets[sec.key] = set
	}
	report := &assetpack.Report{Ok: true, Issues: []assetpack.ValidationIssue{}}
	for _, sec := range sections() {
		rows := decoded[sec.key]
		stat := &assetpack.SectionStat{Key: sec.key, Total: rows.Len()}
		report.Sections = append(report.Sections, stat)
		for _, ref := range sec.refs {
			for i := 0; i < rows.Len(); i++ {
				elem := rows.Index(i)
				val := stringField(elem, ref.field)
				if val == `` {
					continue // 允许空引用
				}
				if pkgSets[ref.target][val] || dbSets[ref.target][val] {
					continue
				}
				report.Ok = false
				report.Issues = append(report.Issues, assetpack.ValidationIssue{
					Section: sec.key, Field: ref.field, Uuid: val,
				})
			}
		}
	}
	return report
}

// dbIdentitySets 读取库内各分区已有幂等键集合（普通表为 uuid，联结表为列组合）。
func (s *Service) dbIdentitySets() (map[string]map[string]bool, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	result := map[string]map[string]bool{}
	for _, sec := range sections() {
		rows := sec.seed()
		if err := dbx.Select(toColumnSelect(sec.idCols)).Find(rows).Error; err != nil {
			return nil, err
		}
		rv := reflect.ValueOf(rows).Elem()
		set := map[string]bool{}
		for i := 0; i < rv.Len(); i++ {
			set[identityKey(rv.Index(i), sec.idFields)] = true
		}
		result[sec.key] = set
	}
	return result, nil
}
