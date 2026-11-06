// db_target.go 数据库备份目标枚举与概览统计。
package backup

import (
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	dbmodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	dbrepo "cnb.cool/liumou178/GoPanel/internal/repository/database"
)

// ListDatabaseTargets 列出数据库实例目标（备份 / 计划表单的目标下拉）。
func (s *Service) ListDatabaseTargets() ([]*backupdata.TargetView, error) {
	rows, err := dbrepo.New().ListAll(``)
	if err != nil {
		return nil, err
	}
	views := make([]*backupdata.TargetView, 0, len(rows))
	for _, m := range rows {
		views = append(views, &backupdata.TargetView{
			Id:     m.Id,
			Name:   m.Name,
			Detail: dbmodel.NormalizeType(m.Type) + ` ` + m.Address,
		})
	}
	return views, nil
}

// Stats 概览统计（记录总数 / 成功 / 失败 / 总大小 / 最近备份时间）。
func (s *Service) Stats() (*backupdata.StatsView, error) {
	return s.records.Stats()
}
