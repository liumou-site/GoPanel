// Package assetpack 导入导出服务：导出资产（可选带数据库快照）、引用校验、
// 按 uuid 幂等 upsert、以及全量包的库文件恢复。
//
// 两档范围（见 model/assetpack.Scope）：
//   - 仅资产：只搬运业务资产（DNS 账号 / 证书 / 上游 / 站点 / 主机 / 数据库…），
//     落库走幂等 upsert，可反复导入同一份包；
//   - 全量：资产记录 + SQLite 整库快照 + 配置文件，恢复时整库覆盖，
//     等价于此前的「数据备份与恢复」。
package assetpack

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Service 导入导出服务。
type Service struct{}

// New 创建导入导出服务。
func New() *Service { return &Service{} }

// Export 导出资产；scope 为 full 时附带数据库快照（快照写盘后需调用方清理）。
func (s *Service) Export(scope string) (*assetpack.Package, error) {
	scope = NormalizeScope(scope)
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	pkg := &assetpack.Package{
		Kind:       assetpack.PackageKind,
		Version:    assetpack.PackageVersion,
		Scope:      scope,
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
	if scope == assetpack.ScopeFull {
		dump, err := snapshotAssets()
		if err != nil {
			return nil, err
		}
		pkg.Database = dump
	}
	return pkg, nil
}

// Validate 校验包引用完整性（不落库）。
func (s *Service) Validate(pkg *assetpack.Package) (*assetpack.Report, error) {
	decoded, err := s.decode(pkg)
	if err != nil {
		return nil, err
	}
	dbSets, err := s.dbIdentitySets()
	if err != nil {
		return nil, err
	}
	report := s.check(decoded, dbSets)
	report.Scope = NormalizeScope(pkg.Scope)
	if pkg.Database != nil {
		report.Scope = assetpack.ScopeFull
	}
	return report, nil
}

// Import 校验并导入。
//
// 两档走两条路，互不叠加：
//   - 仅资产：引用校验通过后按 uuid 幂等 upsert，同一份包可反复导入；
//   - 全量（包内带库快照）：只覆盖库文件 —— 快照里已经有同一份资产，
//     再 upsert 一遍就是拿两份数据互相打架，因此资产部分只校验不写库。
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
	report.Scope = assetpack.ScopeAssets
	full := pkg.Database != nil && pkg.Database.TmpPath != ``
	if full {
		report.Scope = assetpack.ScopeFull
	}
	if !report.Ok || opts.DryRun {
		return report, nil
	}
	if full {
		// 库文件此刻可能正被写入：先停住连接上的写入，再换文件
		if err := dbx.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`).Error; err != nil {
			return nil, fmt.Errorf(`准备覆盖数据库失败: %v`, err)
		}
		backup, err := s.restore(pkg.Database)
		if err != nil {
			return nil, err
		}
		report.Restarted = true
		report.BackupPath = backup
		report.Warnings = append(report.Warnings,
			`已用包内数据库快照覆盖当前库：请立即重启面板，导入前数据已备份到 `+backup)
		return report, nil
	}
	// 包内没有的分区不参与写入：手写的部分资产包也能直接导入
	for _, sec := range sections() {
		if _, ok := pkg.Assets[sec.key]; !ok {
			continue
		}
		rows := decoded[sec.key]
		if err := importSection(dbx, sec, rows, findStat(report, sec.key), dbSets[sec.key], opts.Overwrite); err != nil {
			return nil, err
		}
	}
	return report, nil
}

// importSection 写入单个分区（新增走 DoNothing、更新走 UpdateAll，冲突键为分区幂等键）。
func importSection(dbx *gorm.DB, sec section, rows reflect.Value, stat *assetpack.SectionStat, existing map[string]bool, overwrite bool) error {
	createVals := reflect.MakeSlice(reflect.SliceOf(rows.Type().Elem()), 0, rows.Len())
	updateVals := reflect.MakeSlice(reflect.SliceOf(rows.Type().Elem()), 0, rows.Len())
	for i := 0; i < rows.Len(); i++ {
		elem := rows.Index(i) // *T
		ident := identityKey(elem, sec.idFields)
		zeroId(elem) // 导入记录不带源库自增主键，避免主键冲突
		if existing[ident] {
			if overwrite {
				updateVals = reflect.Append(updateVals, elem)
			} else {
				stat.Skipped++
			}
			continue
		}
		createVals = reflect.Append(createVals, elem)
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
			return err
		}
		stat.Created = createVals.Len()
	}
	if updateVals.Len() > 0 {
		if err := dbx.Clauses(clause.OnConflict{
			Columns:   conflictCols,
			UpdateAll: true,
		}).Create(updateVals.Interface()).Error; err != nil {
			return err
		}
		stat.Updated = updateVals.Len()
	}
	return nil
}

// restore 覆盖库文件：先给当前库留一份备份，再写入快照。
// 先备份后覆盖的顺序不能反 —— 覆盖失败时备份是唯一的退路。
func (s *Service) restore(dump *assetpack.DatabaseDump) (string, error) {
	backup, err := store.BackupBeforeRestore()
	if err != nil {
		return ``, err
	}
	if err := store.ReplaceSQLite(dump.TmpPath); err != nil {
		return backup, err
	}
	return backup, nil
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
