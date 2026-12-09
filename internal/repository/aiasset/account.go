package aiasset

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// ListAccounts 按筛选返回账户列表（最新的在前）。
func (r *Repo) ListAccounts(q *aiassetdata.AccountQuery) ([]*aiassetdata.Account, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	tx := dbx.Model(&aiassetdata.Account{})
	if q != nil {
		if keyword := strings.TrimSpace(q.Keyword); strings.Compare(keyword, ``) != 0 {
			like := `%` + keyword + `%`
			tx = tx.Where(`name LIKE ? OR model LIKE ? OR remark LIKE ?`, like, like, like)
		}
		if strings.Compare(q.PlatformUuid, ``) != 0 {
			tx = tx.Where(`platform_uuid = ?`, q.PlatformUuid)
		}
		if q.VerifiedOnly {
			tx = tx.Where(`verified = ?`, true)
		}
	}
	rows := []*aiassetdata.Account{}
	if err = tx.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// AllAccountUuids 返回全部账户 UUID（后台巡检用）。
func (r *Repo) AllAccountUuids() ([]string, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []string{}
	err = dbx.Model(&aiassetdata.Account{}).Where(`enabled = ?`, aiassetdata.EnabledOn).
		Pluck(`uuid`, &rows).Error
	return rows, err
}

// GetAccount 按 UUID 取账户；不存在返回 berrors.ErrNotFound。
func (r *Repo) GetAccount(uuid string) (*aiassetdata.Account, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &aiassetdata.Account{}
	if err = dbx.Where(`uuid = ?`, uuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// SaveAccount 新增或全量更新账户。
func (r *Repo) SaveAccount(m *aiassetdata.Account) error {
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

// DeleteAccount 按 UUID 删除账户。
func (r *Repo) DeleteAccount(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&aiassetdata.Account{}).Error
}

// CountAccounts 统计 AI 平台账户总数（首页资源统计用）。
func (r *Repo) CountAccounts() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&aiassetdata.Account{}).Count(&total).Error
	return total, err
}

// CountInstalledBindings 统计已安装应用中绑定该账户的数量。
// 直接查询 store_installed 表，避免 service 层反向依赖商店域。
func (r *Repo) CountInstalledBindings(uuid string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Table(`store_installed`).Where(`ai_account_uuid = ?`, uuid).Count(&total).Error
	return total, err
}
