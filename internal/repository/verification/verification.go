// Package verification 验证码与发信日志（gopanel_code_verification / gopanel_sending_log）仓储。
//
// 迁移自 backend/repository/verification.go：
// 分页参数改为显式 page/size，查询与 JOIN 条件保持旧行为一致。
package verification

import (
	"strings"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 验证码数据访问。
type Repo struct{}

// New 创建验证码仓储。
func New() *Repo { return &Repo{} }

// sendingLogSelect 发信日志字段选择列表。
//
// `b.to` 是 SQL 保留字（TO），必须加反引号转义；直接写裸 to 会在
// SQLite 下报语法错误，导致列表与详情接口整体失败。
const sendingLogSelect = "b.sent_at, b.method, b.`to`, b.provider, b.result, b.status, b.retries, b.content, b.params, b.appointment_time"

// Filter 验证码列表筛选参数。
type Filter struct {
	SendStatus string // 发送状态（空串不过滤）
	SendTo     string // 接收对象
	UsedStatus string // `1` 已使用、其余未使用（空串不过滤）
	Q          string // 验证码关键词
}

// List 分页列表：验证码 LEFT JOIN 发信日志（一码多投取日志明细行）。
func (r *Repo) List(f Filter, page, size int) ([]map[string]interface{}, *util.Page, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, nil, err
	}
	query := dbx.Table(`gopanel_code_verification AS a`).
		Select(`a.*, a.created AS createdAt, ` + sendingLogSelect).
		Joins(`LEFT JOIN gopanel_sending_log b ON b.source_type = 'code_verification' AND b.source_id = a.id`)
	if len(f.Q) > 0 {
		query = query.Where(`a.code = ?`, f.Q)
	}
	if len(f.SendStatus) > 0 {
		query = query.Where(`b.status = ?`, f.SendStatus)
	}
	if len(f.SendTo) > 0 {
		query = query.Where(`a.send_to = ?`, f.SendTo)
	}
	if len(f.UsedStatus) > 0 {
		if strings.Compare(f.UsedStatus, `1`) == 0 {
			query = query.Where(`a.used > 0`)
		} else {
			query = query.Where(`a.used = 0`)
		}
	}
	rows := []map[string]interface{}{}
	p, err := util.PaginateMaps(query, &pagination.Params{Page: page, Size: size, Order: `-a.id`}, &rows)
	if err != nil {
		return nil, nil, err
	}
	return rows, p, nil
}

// Detail 单条验证码详情（含发信日志正文）。
//
// 一个验证码可能对应多条发信日志（多次投递），此处取最近一条的正文
// （sent_at 最大，兜底 id 最大），字段与 List 保持一致，
// 便于前端「查看发送内容」直接读取 content。
func (r *Repo) Detail(id uint64) (map[string]interface{}, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var row map[string]interface{}
	err = dbx.Table(`gopanel_code_verification AS a`).
		Select(`a.*, a.created AS createdAt, `+sendingLogSelect).
		Joins(`LEFT JOIN gopanel_sending_log b ON b.source_type = 'code_verification' AND b.source_id = a.id`).
		Where(`a.id = ?`, id).
		Order(`b.sent_at DESC, b.id DESC`).
		Limit(1).
		Find(&row).Error
	if err != nil {
		return nil, err
	}
	return row, nil
}

// DeleteWithLogs 删除验证码及其关联发信日志。
func (r *Repo) DeleteWithLogs(id uint64) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	if err = dbx.Delete(&ngingdata.CodeVerification{}, `id`, id).Error; err != nil {
		return err
	}
	return dbx.Where(`source_type`, `code_verification`).Where(`source_id`, id).
		Delete(&ngingdata.SendingLog{}).Error
}
