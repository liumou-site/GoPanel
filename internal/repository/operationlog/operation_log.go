// Package operationlog 操作日志（gopanel_operation_log）仓储。
//
// 与登录日志仓储同构：分页参数显式传入（不依赖 gin 上下文），
// 排序固定 created DESC（审计视角永远先看最近发生的事）。
package operationlog

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/operationlog"
	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
)

// Repo 操作日志数据访问。
type Repo struct{}

// New 创建操作日志仓储。
func New() *Repo { return &Repo{} }

// List 分页列表（过滤项为空串表示不过滤，Path 为模糊匹配）。
func (r *Repo) List(params *operationlog.ListParams) ([]*ngingdata.OperationLog, *util.Page, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, nil, err
	}
	query := dbx.Model(&ngingdata.OperationLog{})
	if strings.Compare(params.Category, ``) != 0 {
		query = query.Where(`category`, params.Category)
	}
	if strings.Compare(params.Action, ``) != 0 {
		query = query.Where(`action`, params.Action)
	}
	if strings.Compare(params.Username, ``) != 0 {
		query = query.Where(`username`, params.Username)
	}
	if strings.Compare(params.IP, ``) != 0 {
		query = query.Where(`ip_address`, params.IP)
	}
	if strings.Compare(params.Success, ``) != 0 {
		query = query.Where(`success`, params.Success)
	}
	if strings.Compare(params.Day, ``) != 0 {
		query = query.Where(`day`, params.Day)
	}
	if strings.Compare(params.Path, ``) != 0 {
		// 路径关键字：% 与 _ 是 LIKE 通配符，用户输入里出现就转义，
		// 否则搜 "/api/a_b" 会把 "/api/axb" 一起捞出来。
		// SQLite 的 LIKE 默认无转义字符（MySQL / PostgreSQL 默认为 \），
		// 必须显式 ESCAPE 才能让 \_ 生效。
		like := `%` + escapeLike(params.Path) + `%`
		query = query.Where(`path LIKE ? ESCAPE '\'`, like)
	}
	rows := []*ngingdata.OperationLog{}
	p, err := util.Paginate(query, &pagination.Params{Page: params.Page, Size: params.Size, Order: `-created`}, &rows)
	if err != nil {
		return nil, nil, err
	}
	return rows, p, nil
}

// Add 写入一条操作日志。
func (r *Repo) Add(m *ngingdata.OperationLog) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	if m.Created == 0 {
		m.Created = util.ToUint(time.Now().Unix())
	}
	return dbx.Create(m).Error
}

// DeleteBefore 删除指定时间之前（可按分类收窄）的日志。
func (r *Repo) DeleteBefore(t time.Time, category string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	query := dbx.Where(`created < ?`, t.Unix())
	if strings.Compare(category, ``) != 0 {
		query = query.Where(`category`, category)
	}
	result := query.Delete(&ngingdata.OperationLog{})
	return result.RowsAffected, result.Error
}

// escapeLike 转义 LIKE 通配符（MySQL / PostgreSQL / SQLite 通用写法）。
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	return strings.ReplaceAll(s, `_`, `\_`)
}
