// asset_validate.go 导入前的解码与校验：把包内 JSON 解成分区反射切片，
// 检查引用是否都能在包内或库里找到，产出报告。
package assetpack

import (
	"encoding/json"
	"reflect"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// decode 解析各分区原始 JSON 为切片，返回 key → []*T 的反射值。
func (s *Service) decode(pkg *assetpack.Package) (map[string]reflect.Value, error) {
	if pkg == nil || strings.Compare(pkg.Kind, assetpack.PackageKind) != 0 {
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

// Validate 只校验不落库：解析包内引用，返回报告（scope 按包内是否带快照标注）。
//
// handler 的 /assetpack/validate 走这条路 —— 与 Import 共用同一套解码与校验，
// 差别只在「校验完就返回」。
func (s *Service) Validate(pkg *assetpack.Package) (*assetpack.Report, error) {
	decoded, err := s.decode(pkg)
	if err != nil {
		return nil, err
	}
	dbSets, err := s.dbIdentitySets()
	if err != nil {
		return nil, err
	}
	return s.report(decoded, dbSets, pkg), nil
}

// check 校验引用，构造报告。
func (s *Service) check(decoded map[string]reflect.Value, dbSets map[string]map[string]bool) *assetpack.Report {
	sets := refSetLookup{pkg: packageIdentitySets(decoded), db: dbSets}
	report := &assetpack.Report{Ok: true, Issues: []assetpack.ValidationIssue{}}
	for _, sec := range sections() {
		rows := decoded[sec.key]
		report.Sections = append(report.Sections,
			&assetpack.SectionStat{Key: sec.key, Total: rows.Len()})
		if !collectIssues(report, sec, rows, sets) {
			report.Ok = false
		}
	}
	return report
}

// report 校验并标注包范围：带库快照的包按全量处理，否则仅资产。
func (s *Service) report(decoded map[string]reflect.Value, dbSets map[string]map[string]bool,
	pkg *assetpack.Package) *assetpack.Report {
	report := s.check(decoded, dbSets)
	report.Scope = assetpack.ScopeAssets
	if pkg.Database != nil && strings.Compare(pkg.Database.TmpPath, ``) != 0 {
		report.Scope = assetpack.ScopeFull
	}
	return report
}

// collectIssues 逐行检查某分区的引用字段，把找不到目标的写进报告。
// 返回该分区是否全部引用都能解析。
func collectIssues(report *assetpack.Report, sec section, rows reflect.Value, sets refSetLookup) bool {
	ok := true
	for _, ref := range sec.refs {
		for i := 0; i < rows.Len(); i++ {
			val := stringField(rows.Index(i), ref.field)
			if strings.Compare(val, ``) == 0 {
				continue // 允许空引用
			}
			if sets.has(ref.target, val) {
				continue
			}
			ok = false
			report.Issues = append(report.Issues, assetpack.ValidationIssue{
				Section: sec.key, Field: ref.field, Uuid: val,
			})
		}
	}
	return ok
}

// refSetLookup 判断「某分区的某个幂等键是否已存在」：先看包内，再看库里。
type refSetLookup struct {
	pkg, db map[string]map[string]bool
}

// has 目标分区里是否已有该幂等键。
func (l refSetLookup) has(section, key string) bool {
	return l.pkg[section][key] || l.db[section][key]
}

// packageIdentitySets 包内各分区已有的幂等键集合。
func packageIdentitySets(decoded map[string]reflect.Value) map[string]map[string]bool {
	sets := map[string]map[string]bool{}
	for _, sec := range sections() {
		sets[sec.key] = identitySetOf(decoded[sec.key], sec.id.fields)
	}
	return sets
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
		if err := dbx.Select(toColumnSelect(sec.id.cols)).Find(rows).Error; err != nil {
			return nil, err
		}
		result[sec.key] = identitySetOf(reflect.ValueOf(rows).Elem(), sec.id.fields)
	}
	return result, nil
}

// identitySetOf 把切片里每条记录的幂等键收进集合。
func identitySetOf(rows reflect.Value, fields []string) map[string]bool {
	set := map[string]bool{}
	for i := 0; i < rows.Len(); i++ {
		set[identityKey(rows.Index(i), fields)] = true
	}
	return set
}
