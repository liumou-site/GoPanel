// site.go GitHub 加速站点数据访问（仅自定义站点；内置/动态节点不落库）。
package githubsite

import (
	"errors"
	"time"

	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"gorm.io/gorm"
)

// Repo 加速站点仓储。
type Repo struct{}

// New 创建站点仓储。
func New() *Repo { return &Repo{} }

// Create 新增站点（uuid 由 GORM 回调统一填充）。
func (r *Repo) Create(m *githubsitedata.Site) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(time.Now().Unix())
	m.Id = 0
	return dbx.Create(m).Error
}

// Update 全量更新站点（保留健康字段由 Save/Edit 时带出）。
func (r *Repo) Update(m *githubsitedata.Site) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按 uuid 删除站点。
func (r *Repo) Delete(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&githubsitedata.Site{}).Error
}

// GetByUuid 按 uuid 取单条；未找到返回 errors.ErrNotFound。
func (r *Repo) GetByUuid(uuid string) (*githubsitedata.Site, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &githubsitedata.Site{}
	if err := dbx.Where(`uuid = ?`, uuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// GetByPrefix 按加速前缀取单条（去重判断用）。
func (r *Repo) GetByPrefix(prefix string) (*githubsitedata.Site, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &githubsitedata.Site{}
	if err := dbx.Where(`prefix = ?`, prefix).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 全量列出站点（按创建顺序；站点数量有限，不分页）。
func (r *Repo) List() ([]*githubsitedata.Site, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*githubsitedata.Site{}
	if err := dbx.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateHealth 更新在线状态与最后检测时间（健康巡检/单站探测落库）。
func (r *Repo) UpdateHealth(uuid, online string, lastCheckAt uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&githubsitedata.Site{}).Where(`uuid = ?`, uuid).
		Updates(map[string]interface{}{`online`: online, `last_check_at`: lastCheckAt}).Error
}

// IncrFailCount 累计连续失败次数并写冷却截止时间；返回累计后的次数。
func (r *Repo) IncrFailCount(uuid string, cooldownUntil uint) (int, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	res := dbx.Model(&githubsitedata.Site{}).Where(`uuid = ?`, uuid).
		Updates(map[string]interface{}{
			`fail_count`:     gorm.Expr(`fail_count + 1`),
			`cooldown_until`: cooldownUntil,
			`updated`:        util.ToUint(time.Now().Unix()),
		})
	if res.Error != nil {
		return 0, res.Error
	}
	m := &githubsitedata.Site{}
	if err := dbx.Select(`fail_count`).Where(`uuid = ?`, uuid).First(m).Error; err != nil {
		return 0, err
	}
	return m.FailCount, nil
}

// ResetHealth 半开探测成功或手动重置：清零失败次数与冷却。
func (r *Repo) ResetHealth(uuid, online string, lastCheckAt uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&githubsitedata.Site{}).Where(`uuid = ?`, uuid).
		Updates(map[string]interface{}{
			`online`:         online,
			`fail_count`:     0,
			`cooldown_until`: 0,
			`last_check_at`:  lastCheckAt,
			`updated`:        util.ToUint(time.Now().Unix()),
		}).Error
}
