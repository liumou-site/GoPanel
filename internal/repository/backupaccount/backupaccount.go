// Package backupaccount 备份账号仓储。
package backupaccount

import (
	"errors"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"gorm.io/gorm"
)

// Repo 备份账号仓储
type Repo struct{}

// New 创建仓储
func New() *Repo { return &Repo{} }

// timeNow 当前时间（测试可替换）
var timeNow = time.Now

// db 获取数据库连接
func (r *Repo) db() (*gorm.DB, error) { return store.GetDB() }

// Create 新建账号
func (r *Repo) Create(m *backupdata.BackupAccount) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(timeNow().Unix())
	m.Updated = m.Created
	return dbx.Create(m).Error
}

// Update 保存账号
func (r *Repo) Update(m *backupdata.BackupAccount) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(timeNow().Unix())
	return dbx.Save(m).Error
}

// Delete 删除账号（内置 LOCAL 由服务层拦截，这里不做类型判断）
func (r *Repo) Delete(id uint) error {
	dbx, err := r.db()
	if err != nil {
		return err
	}
	return dbx.Where(`id = ?`, id).Delete(&backupdata.BackupAccount{}).Error
}

// GetBy 按 ID 查询账号
func (r *Repo) GetBy(id uint) (*backupdata.BackupAccount, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	var m backupdata.BackupAccount
	if err := dbx.Where(`id = ?`, id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// GetByName 按名称查询账号
func (r *Repo) GetByName(name string) (*backupdata.BackupAccount, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	var m backupdata.BackupAccount
	if err := dbx.Where(`name = ?`, name).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// List 查询账号集合（按条件）
func (r *Repo) List(query *backupdata.AccountQuery) ([]*backupdata.BackupAccount, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	tx := dbx.Model(&backupdata.BackupAccount{})
	if query != nil {
		if strings.Compare(query.Type, ``) != 0 {
			tx = tx.Where(`type = ?`, query.Type)
		}
		if query.Enabled != nil {
			tx = tx.Where(`enabled = ?`, *query.Enabled)
		}
	}
	rows := make([]*backupdata.BackupAccount, 0, 8)
	if err := tx.Order(`type DESC, id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListEnabled 查询全部启用账号（备份上传时取凭据用）
func (r *Repo) ListEnabled(ids []uint) ([]*backupdata.BackupAccount, error) {
	dbx, err := r.db()
	if err != nil {
		return nil, err
	}
	tx := dbx.Model(&backupdata.BackupAccount{}).Where(`enabled = ?`, true)
	if len(ids) > 0 {
		tx = tx.Where(`id IN ?`, ids)
	}
	rows := make([]*backupdata.BackupAccount, 0, len(ids)+1)
	if err := tx.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// CountByStatus 统计各连通性状态账号数
func (r *Repo) CountByType(typ string) (int64, error) {
	dbx, err := r.db()
	if err != nil {
		return 0, err
	}
	var count int64
	tx := dbx.Model(&backupdata.BackupAccount{})
	if strings.Compare(typ, ``) != 0 {
		tx = tx.Where(`type = ?`, typ)
	}
	err = tx.Count(&count).Error
	return count, err
}
