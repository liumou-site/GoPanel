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
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	"cnb.cool/liumou178/GoPanel/internal/service/maintenance"
	"cnb.cool/liumou178/GoPanel/internal/store"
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
	if strings.Compare(scope, assetpack.ScopeFull) == 0 {
		dump, err := snapshotAssets()
		if err != nil {
			return nil, err
		}
		pkg.Database = dump
	}
	return pkg, nil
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
	report := s.report(decoded, dbSets, pkg)
	full := strings.Compare(report.Scope, assetpack.ScopeFull) == 0
	if !report.Ok || opts.DryRun {
		return report, nil
	}
	if full {
		// 进入维护模式：中间件拒绝所有写请求，避免恢复期间写入旧连接/旧文件。
		maintenance.Set(true)
		// 库文件此刻可能正被写入：先停住连接上的写入，再换文件
		if err := dbx.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`).Error; err != nil {
			maintenance.Set(false)
			return nil, fmt.Errorf(`准备覆盖数据库失败: %v`, err)
		}
		backup, err := s.restore(pkg.Database)
		if err != nil {
			maintenance.Set(false)
			return nil, err
		}
		report.Restarted = true
		report.BackupPath = backup
		report.Warnings = append(report.Warnings,
			`已用包内数据库快照覆盖当前库，系统已进入维护模式：请立即重启面板，导入前数据已备份到 `+backup)
		return report, nil
	}
	// 包内没有的分区不参与写入：手写的部分资产包也能直接导入
	for _, sec := range sections() {
		if _, ok := pkg.Assets[sec.key]; !ok {
			continue
		}
		if err := importSection(assetpack.ImportSectionParams{
			DB:        dbx,
			Rows:      decoded[sec.key],
			Stat:      findStat(report, sec.key),
			Existing:  dbSets[sec.key],
			Columns:   conflictColumns(sec),
			Fields:    sec.id.fields,
			Overwrite: opts.Overwrite,
		}); err != nil {
			return nil, err
		}
	}
	return report, nil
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
