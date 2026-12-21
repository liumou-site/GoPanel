// Package kv 元数据（gopanel_kv）仓储。
//
// 迁移自 backend/repository/kv.go：去掉 webcore/echo 依赖，
// DB 经 store.GetDB 获取，分页用 util.Paginate（gin 版 handler 组装响应）。
package kv

import (
	"errors"
	"strings"
	"time"

	kvdata "cnb.cool/liumou178/GoPanel/internal/model/kv"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// RootType 类型定义行的 type 值（与旧库约定一致）。
const RootType = `root`

// DataType 值的数据类型定义。
type DataType struct {
	Value string // 类型标识（number/text/json）
	Label string // 类型中文显示名（数字/文本/JSON）
}

// DataTypes 值的数据类型清单（与旧库 echo.NewKVData 等价）。
var DataTypes = []DataType{
	{`number`, `数字`},
	{`text`, `文本`},
	{`json`, `JSON`},
}

// Repo KV 仓储。
type Repo struct{}

// New 创建 KV 仓储。
func New() *Repo { return &Repo{} }

// Get 按 ID 获取。
// Ready 数据库连接是否就绪（启动探测与配置落库前置判断）。
func (r *Repo) Ready() error {
	_, err := store.GetDB()
	return err
}

func (r *Repo) Get(id uint) (*kvdata.KV, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &kvdata.KV{}
	if err = dbx.First(m, `id`, id).Error; err != nil {
		return nil, err
	}
	return m, nil
}

// GetByKey 按类型与键名获取。
func (r *Repo) GetByKey(typ, key string) (*kvdata.KV, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &kvdata.KV{}
	// key 为 mysql 保留字，用 map 条件让 GORM 按方言引用列名。
	// 用 Find + RowsAffected 代替 First：First 查不到时 GORM 会把
	// ErrRecordNotFound 当错误打到日志里，而可选键（如 agent 的 apikey /
	// node_uuid）未配置是正常状态，每轮探测都刷一条会让日志失真。
	// 对外仍返回 gorm.ErrRecordNotFound，调用方语义不变。
	tx := dbx.Where(map[string]interface{}{`type`: typ, `key`: key}).Limit(1).Find(m)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return m, nil
}

// GetByKeyOptional 按类型与键名获取；不存在时返回 (nil, nil)。
// 供「首次写入或更新」这类场景使用，避免调用方感知底层 not found 错误。
func (r *Repo) GetByKeyOptional(typ, key string) (*kvdata.KV, error) {
	row, err := r.GetByKey(typ, key)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return row, nil
}

// Create 新增（自动填充时间戳）。
func (r *Repo) Create(m *kvdata.KV) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	if m.Created == 0 {
		m.Created = now
	}
	m.Updated = now
	return dbx.Create(m).Error
}

// Update 保存修改（全字段）。
func (r *Repo) Update(m *kvdata.KV) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Model(m).Updates(map[string]interface{}{
		`key`:            m.Key,
		`value`:          m.Value,
		`type`:           m.Type,
		`child_key_type`: m.ChildKeyType,
		`description`:    m.Description,
		`help`:           m.Help,
		`sort`:           m.Sort,
		`updated`:        m.Updated,
	}).Error
}

// Delete 按 ID 删除。
func (r *Repo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&kvdata.KV{}, `id`, id).Error
}

// TypeList 类型定义行清单（type='root'，按 sort 排序；excludeID 编辑页排除自身）。
func (r *Repo) TypeList(excludeIDs ...uint) ([]*kvdata.KV, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	query := dbx.Where(`type`, RootType)
	if len(excludeIDs) > 0 && excludeIDs[0] > 0 {
		query = query.Where(`id <> ?`, excludeIDs[0])
	}
	rows := []*kvdata.KV{}
	if err = query.Order(`sort`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// IsRootType 判断是否为根类型（类型定义行）。
func (r *Repo) IsRootType(typ string) bool { return strings.Compare(typ, RootType) == 0 }

// ListToMap 类型清单转 map（key → 行）。
func (r *Repo) ListToMap(typeList []*kvdata.KV) map[string]*kvdata.KV {
	out := map[string]*kvdata.KV{}
	for _, row := range typeList {
		out[row.Key] = row
	}
	return out
}

// List 分页列表（typ/q 为空表示不过滤）。
func (r *Repo) List(typ, q string, page, size int) ([]*kvdata.KV, *util.Page, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, nil, err
	}
	query := dbx.Model(&kvdata.KV{})
	if len(typ) > 0 {
		query = query.Where(`type`, typ)
	}
	if len(q) > 0 {
		sub := dbx.Session(&gorm.Session{}).Model(&kvdata.KV{}).
			Where(map[string]interface{}{`key`: q}).
			Or(`value LIKE ?`, `%`+q+`%`)
		query = query.Where(sub)
	}
	rows := []*kvdata.KV{}
	p, err := util.Paginate(query, &pagination.Params{Page: page, Size: size, Order: `-id`}, &rows)
	if err != nil {
		return nil, nil, err
	}
	return rows, p, nil
}

// ---- 单键读写语义（供「配置存 KV」场景统一复用）----
//
// 背景（ISSUE #213）：ipwhitelist / safeentry / ssl 续期 / sysconfig 各子域
// 曾各自复制一套「读 KV → 解密/反序列化 → 不存在则创建 → 更新」逻辑，
// 8 处重复且直接 import gorm。这里收口成两个语义方法：
//   GetValue  读单键，不存在返回 ("", false, nil)
//   SetValue  写单键，不存在则创建、存在则就地更新 value
// 调用方只关心 value 字符串（JSON 序列化等由调用方自理）。

// GetValue 读取指定 type/key 的 value；不存在时返回 ("", false, nil)。
func (r *Repo) GetValue(typ, key string) (string, bool, error) {
	row, err := r.GetByKeyOptional(typ, key)
	if err != nil {
		return ``, false, err
	}
	if row == nil {
		return ``, false, nil
	}
	return row.Value, true, nil
}

// SetValue 写入指定 type/key 的 value：不存在则创建，存在则原地更新。
// childKeyType 仅创建时使用（如 json / text）；已存在时保留原有定义。
func (r *Repo) SetValue(typ, key, value, childKeyType string) error {
	row, err := r.GetByKeyOptional(typ, key)
	if err != nil {
		return err
	}
	if row == nil {
		return r.Create(&kvdata.KV{
			Key:          key,
			Type:         typ,
			ChildKeyType: childKeyType,
			Value:        value,
		})
	}
	row.Value = value
	return r.Update(row)
}

// DeleteValue 按 type/key 删除记录；不存在时不报错（幂等）。
func (r *Repo) DeleteValue(typ, key string) error {
	row, err := r.GetByKeyOptional(typ, key)
	if err != nil {
		return err
	}
	if row == nil {
		return nil
	}
	return r.Delete(row.Id)
}
