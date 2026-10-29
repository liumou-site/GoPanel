// Package bastionwatermark 堡垒机终端水印设置的仓储（单行配置）。
package bastionwatermark

import (
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 水印设置数据访问。
type Repo struct{}

// New 创建仓储。
func New() *Repo { return &Repo{} }

// GetOrCreate 读取设置；不存在时落库并返回默认值。
func (r *Repo) GetOrCreate() (*bastiondata.WatermarkSetting, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var m bastiondata.WatermarkSetting
	if err = dbx.Order(`id asc`).First(&m).Error; err == nil {
		return &m, nil
	}
	seed := bastiondata.DefaultWatermark()
	now := util.ToUint(time.Now().Unix())
	seed.Created, seed.Updated = now, now
	if cerr := dbx.Create(seed).Error; cerr != nil {
		return nil, cerr
	}
	return seed, nil
}

// Save 保存设置（无记录则新建）。
func (r *Repo) Save(m *bastiondata.WatermarkSetting) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	if m.Id == 0 {
		m.Created = m.Updated
		return dbx.Create(m).Error
	}
	return dbx.Save(m).Error
}
