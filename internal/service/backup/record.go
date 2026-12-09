// record.go 备份记录：分页查询、删除（含远端对象）、取包到本地。
package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
)

// ListRecords 分页查询记录并回填账号名 / 计划名。
func (s *Service) ListRecords(query *backupdata.RecordQuery) ([]*backupdata.RecordView, int64, error) {
	query.Normalize()
	rows, total, err := s.records.List(query)
	if err != nil {
		return nil, 0, err
	}
	accountNames := s.accountNameMap()
	planNames := s.planNameMap()
	views := make([]*backupdata.RecordView, 0, len(rows))
	for _, m := range rows {
		view := &backupdata.RecordView{BackupRecord: *m}
		view.AccountName = accountNames[m.AccountId]
		view.PlanName = planNames[m.PlanId]
		views = append(views, view)
	}
	return views, total, nil
}

// accountNameMap 账号 ID → 名称。
func (s *Service) accountNameMap() map[uint]string {
	rows, err := s.accounts.List(nil)
	if err != nil {
		return map[uint]string{}
	}
	names := make(map[uint]string, len(rows))
	for _, m := range rows {
		names[m.Id] = m.Name
	}
	return names
}

// planNameMap 计划 ID → 名称。
func (s *Service) planNameMap() map[uint]string {
	rows, err := s.plans.List()
	if err != nil {
		return map[uint]string{}
	}
	names := make(map[uint]string, len(rows))
	for _, m := range rows {
		names[m.Id] = m.Name
	}
	return names
}

// RecordDetail 记录详情（含 manifest）。
func (s *Service) RecordDetail(id uint) (*backupdata.BackupRecord, error) {
	return s.records.GetBy(id)
}

// MaterializeRecord 把记录对应的备份包落到本地路径（远端先下载到缓存目录）。
// 供下载接口使用。
func (s *Service) MaterializeRecord(rec *backupdata.BackupRecord, cacheDir string) (string, error) {
	if err := os.MkdirAll(cacheDir, 0o750); err != nil {
		return ``, err
	}
	return s.materializeRecord(rec, cacheDir)
}

// DeleteRecord 删除记录：先删本地 / 远端备份对象，再删记录行。
func (s *Service) DeleteRecord(id uint) error {
	rec, err := s.records.GetBy(id)
	if err != nil {
		return err
	}
	key := objectKey(rec.TargetType, rec.TargetName, rec.FileName)
	if err = s.deleteObjectEverywhere(rec, key); err != nil {
		return err
	}
	return s.records.Delete(id)
}

// deleteObjectEverywhere 在记录涉及的所有账号上删除对象（best-effort：
// 单账号失败记录日志但继续，避免残留记录无法删除）。
func (s *Service) deleteObjectEverywhere(rec *backupdata.BackupRecord, key string) error {
	ids := parseAccountIds(rec)
	for _, id := range ids {
		acc, err := s.accounts.GetBy(id)
		if err != nil {
			continue
		}
		st, stErr := NewStorage(acc)
		if stErr != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if delErr := st.Delete(ctx, key); delErr != nil {
			loggerRecordDelete(rec.Id, acc.Name, delErr)
		}
		cancel()
	}
	return nil
}

// parseAccountIds 记录的全部账号 ID（AccountIds 优先，回退主账号）。
func parseAccountIds(rec *backupdata.BackupRecord) []uint {
	if ids := backupdata.ParseIdList(rec.AccountIds); len(ids) > 0 {
		return ids
	}
	if rec.AccountId > 0 {
		return []uint{rec.AccountId}
	}
	return nil
}

// localRecordPath 本地账号下记录对象的落盘路径。
func localRecordPath(acc *backupdata.BackupAccount, rec *backupdata.BackupRecord) string {
	key := objectKey(rec.TargetType, rec.TargetName, rec.FileName)
	return filepath.Join(localAccountRoot(acc.RootPath), filepath.FromSlash(key))
}

// materializeRecord 把记录对应的备份包落到本地路径（远端先下载到缓存），
// 返回本地文件路径。restoreXxx 各执行体共用。
func (s *Service) materializeRecord(rec *backupdata.BackupRecord, tmpDir string) (string, error) {
	if strings.Compare(rec.Status, backupdata.StatusSuccess) != 0 {
		return ``, ErrRecordNotSuccess
	}
	if strings.Compare(rec.FileName, ``) == 0 {
		return ``, ErrManifestInvalid
	}
	acc, err := s.accounts.GetBy(rec.AccountId)
	if err != nil {
		return ``, err
	}
	if acc.IsLocal() {
		path := localRecordPath(acc, rec)
		if _, err = os.Stat(path); err != nil {
			return ``, err
		}
		return path, nil
	}
	st, err := NewStorage(acc)
	if err != nil {
		return ``, err
	}
	key := objectKey(rec.TargetType, rec.TargetName, rec.FileName)
	dst := filepath.Join(tmpDir, sanitizeDownloadName(rec.FileName))
	ctx, cancel := context.WithTimeout(context.Background(), uploadTimeout)
	defer cancel()
	if err = st.Get(ctx, key, dst); err != nil {
		return ``, err
	}
	return dst, nil
}

// sanitizeDownloadName 下载缓存文件名清洗（防路径分隔符注入）。
func sanitizeDownloadName(name string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, name)
	if strings.Compare(cleaned, ``) == 0 {
		return `backup.tar.gz`
	}
	return cleaned
}
