// Package bastioncommand 堡垒机命令规则与命令审计记录的仓储。
//
// 与 bastionsession 仓储同口径：DB 经 store.GetDB 获取，只做数据访问，
// 匹配判定与命中处置由 service 层负责。
package bastioncommand

import (
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 命令规则/审计记录数据访问。
type Repo struct{}

// New 创建仓储。
func New() *Repo { return &Repo{} }

// ListRules 返回全部规则（按 ID 升序，预置项在前）。
func (r *Repo) ListRules() ([]*bastiondata.CommandRule, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var rows []*bastiondata.CommandRule
	if err := dbx.Order(`id asc`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// EnabledRules 返回启用中的规则（会话建立时一次载入）。
func (r *Repo) EnabledRules() ([]*bastiondata.CommandRule, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var rows []*bastiondata.CommandRule
	if err := dbx.Where(`enable = ?`, true).Order(`id asc`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetRule 按主键取规则。
func (r *Repo) GetRule(id uint) (*bastiondata.CommandRule, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var m bastiondata.CommandRule
	if err := dbx.First(&m, id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// CreateRule 新增规则。
func (r *Repo) CreateRule(m *bastiondata.CommandRule) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	m.Id = 0
	m.Touch(now)
	return dbx.Create(m).Error
}

// UpdateRule 全字段保存规则。
func (r *Repo) UpdateRule(m *bastiondata.CommandRule) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Touch(util.ToUint(time.Now().Unix()))
	return dbx.Save(m).Error
}

// DeleteRule 删除规则（系统预置项由 service 层拒绝）。
func (r *Repo) DeleteRule(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&bastiondata.CommandRule{}, id).Error
}

// CountRules 规则总数（用于首次启动播种判断）。
func (r *Repo) CountRules() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var n int64
	if err := dbx.Model(&bastiondata.CommandRule{}).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// SeedRules 批量播种预置规则（同 cmd 且同匹配方式的已存在则跳过）。
func (r *Repo) SeedRules(rows []*bastiondata.CommandRule) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	for _, m := range rows {
		var exists bastiondata.CommandRule
		if err := dbx.Where(`cmd = ? AND match = ?`, m.Cmd, m.Match).First(&exists).Error; err == nil {
			continue
		}
		m.Id = 0
		m.Touch(now)
		if err := dbx.Create(m).Error; err != nil {
			return err
		}
	}
	return nil
}
