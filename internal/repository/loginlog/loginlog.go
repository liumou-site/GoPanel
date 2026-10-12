// Package loginlog 登录日志（nging_login_log）仓储。
//
// 迁移自 backend/repository/login_log.go：
// 分页参数改为显式 page/size（不再依赖 echo.Context），
// 列表排序/过滤条件与旧行为一致。
package loginlog

import (
	"time"

	ngingdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nging"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/model/loginlog"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/model/pagination"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// Repo 登录日志数据访问。
type Repo struct{}

// New 创建登录日志仓储。
func New() *Repo { return &Repo{} }

// List 分页列表（ownerType/username/success 为空串表示不过滤）。
func (r *Repo) List(params *loginlog.ListParams) ([]*ngingdata.LoginLog, *util.Page, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, nil, err
	}
	query := dbx.Model(&ngingdata.LoginLog{})
	if len(params.OwnerType) > 0 {
		query = query.Where(`owner_type`, params.OwnerType)
	}
	if len(params.Username) > 0 {
		query = query.Where(`username`, params.Username)
	}
	if len(params.Success) > 0 {
		query = query.Where(`success`, params.Success)
	}
	rows := []*ngingdata.LoginLog{}
	p, err := util.Paginate(query, &pagination.Params{Page: params.Page, Size: params.Size, Order: `-created`}, &rows)
	if err != nil {
		return nil, nil, err
	}
	return rows, p, nil
}

// Add 记录一条登录日志。
func (r *Repo) Add(m *ngingdata.LoginLog) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	if m.Created == 0 {
		m.Created = util.ToUint(time.Now().Unix())
	}
	return dbx.Create(m).Error
}

// DeleteBefore 删除指定时间之前的日志。
func (r *Repo) DeleteBefore(t time.Time) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&ngingdata.LoginLog{}, `created < ?`, t.Unix()).Error
}
