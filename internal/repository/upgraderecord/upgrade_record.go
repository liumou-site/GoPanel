// Package upgraderecord 升级记录（upgrade_record）仓储。
//
// 与操作日志仓储同构：分页参数显式传入（不依赖 gin 上下文），
// 排序固定 created DESC（升级记录永远先看最近发生的动作）。
package upgraderecord

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 升级记录数据访问。
type Repo struct{}

// New 创建升级记录仓储。
func New() *Repo { return &Repo{} }

// List 分页列表（过滤项为空串表示不过滤；非法取值在归一化时清空）。
func (r *Repo) List(params *upgradedata.UpgradeRecordListParams) ([]*upgradedata.UpgradeRecord, *util.Page, error) {
	params.Normalize()
	dbx, err := store.GetDB()
	if err != nil {
		return nil, nil, err
	}
	query := dbx.Model(&upgradedata.UpgradeRecord{})
	if strings.Compare(params.Channel, ``) != 0 {
		query = query.Where(`channel`, params.Channel)
	}
	if strings.Compare(params.Action, ``) != 0 {
		query = query.Where(`action`, params.Action)
	}
	if strings.Compare(params.Source, ``) != 0 {
		query = query.Where(`source`, params.Source)
	}
	rows := []*upgradedata.UpgradeRecord{}
	p, err := util.Paginate(query, &pagination.Params{Page: params.Page, Size: params.Size, Order: `-created`}, &rows)
	if err != nil {
		return nil, nil, err
	}
	return rows, p, nil
}

// Add 写入一条升级记录；Created 未填时自动补当前时间。
func (r *Repo) Add(m *upgradedata.UpgradeRecord) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	if m.Created == 0 {
		m.Created = time.Now().Unix()
	}
	return dbx.Create(m).Error
}
