package aiasset

import (
	"errors"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// GetStatus 按账户 UUID 取最近一次状态；不存在返回 berrors.ErrNotFound。
func (r *Repo) GetStatus(uuid string) (*aiassetdata.AccountStatus, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &aiassetdata.AccountStatus{}
	if err = dbx.Where(`account_uuid = ?`, uuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// StatusesByUuids 批量取状态，避免列表页 N+1 查询。
func (r *Repo) StatusesByUuids(uuids []string) (map[string]*aiassetdata.AccountStatus, error) {
	result := make(map[string]*aiassetdata.AccountStatus)
	if len(uuids) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*aiassetdata.AccountStatus{}
	if err = dbx.Where(`account_uuid IN ?`, uuids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.AccountUuid] = row
	}
	return result, nil
}

// CountAccountsByHealth 统计健康状态为指定值的账户数（首页资源统计用）。
//
// 走 ai_account JOIN ai_account_status 而不是只数状态表：状态表可能残留
// 已删账户的行，只数状态行会把首页数字算大。账户没有状态行时不计入任何
// 状态（未检测由调用方用「总数 - ok - failed」推导）。
func (r *Repo) CountAccountsByHealth(health string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&aiassetdata.Account{}).
		Joins(`JOIN ai_account_status ON ai_account_status.account_uuid = ai_account.uuid`).
		Where(`ai_account_status.health_status = ?`, health).
		Count(&total).Error
	return total, err
}

// SaveStatus 按账户 UUID upsert 状态（每行只保留最近一次结果）。
func (r *Repo) SaveStatus(m *aiassetdata.AccountStatus) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	existing := &aiassetdata.AccountStatus{}
	err = dbx.Where(`account_uuid = ?`, m.AccountUuid).First(existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return dbx.Create(m).Error
	}
	m.Id = existing.Id
	return dbx.Save(m).Error
}

// DeleteStatus 删除账户时同步清理状态行。
func (r *Repo) DeleteStatus(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`account_uuid = ?`, uuid).Delete(&aiassetdata.AccountStatus{}).Error
}
