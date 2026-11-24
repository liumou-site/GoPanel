package aiasset

import (
	"errors"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// ListPlatforms 按排序返回全部平台。
func (r *Repo) ListPlatforms() ([]*aiassetdata.Platform, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*aiassetdata.Platform{}
	if err = dbx.Order(`sort ASC, id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetPlatform 按 UUID 取平台；不存在返回 berrors.ErrNotFound。
func (r *Repo) GetPlatform(uuid string) (*aiassetdata.Platform, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &aiassetdata.Platform{}
	if err = dbx.Where(`uuid = ?`, uuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// GetPlatformByKey 按标识取平台。
func (r *Repo) GetPlatformByKey(key string) (*aiassetdata.Platform, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &aiassetdata.Platform{}
	if err = dbx.Where(`key = ?`, key).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// SavePlatform 新增或全量更新平台。
func (r *Repo) SavePlatform(m *aiassetdata.Platform) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = now()
	if m.Id == 0 {
		m.Created = now()
		return dbx.Create(m).Error
	}
	return dbx.Save(m).Error
}

// DeletePlatform 按 UUID 删除平台。
func (r *Repo) DeletePlatform(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&aiassetdata.Platform{}).Error
}

// CountPlatforms 统计 AI 平台总数（首页资源统计用）。
func (r *Repo) CountPlatforms() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&aiassetdata.Platform{}).Count(&total).Error
	return total, err
}

// CountPlatformAccounts 统计平台下的账户数（删除前引用校验）。
func (r *Repo) CountPlatformAccounts(uuid string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&aiassetdata.Account{}).Where(`platform_uuid = ?`, uuid).Count(&total).Error
	return total, err
}

// EnsureBuiltins 幂等写入内置平台：已存在则保留用户编辑结果。
func (r *Repo) EnsureBuiltins(items []aiassetdata.Platform) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	for i := range items {
		item := items[i]
		var count int64
		if err = dbx.Model(&aiassetdata.Platform{}).Where(`key = ?`, item.Key).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		item.ApplyDefaults()
		item.Created = now()
		if err = dbx.Create(&item).Error; err != nil {
			return err
		}
	}
	return nil
}
