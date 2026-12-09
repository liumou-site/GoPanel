// Package waf WAF 域数据访问（全局设置 / 自定义规则 / 站点级规则）。
package waf

import (
	"errors"
	"strings"
	"time"

	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo WAF 数据访问。
type Repo struct{}

// New 创建 WAF 仓储。
func New() *Repo { return &Repo{} }

// GetSetting 读取全局设置（不存在时返回缺省结构，不落库）。
func (r *Repo) GetSetting() (*wafdata.WafSetting, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	s := &wafdata.WafSetting{Id: 1}
	if err := dbx.First(s, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return s, nil // 未初始化：返回缺省（全局关闭）
		}
		return nil, err
	}
	return s, nil
}

// SaveSetting 保存全局设置（单行 upsert，主键恒为 1）。
func (r *Repo) SaveSetting(s *wafdata.WafSetting) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	if s.Created == 0 {
		s.Created = now
	}
	s.Updated = now
	s.Id = 1
	return dbx.Save(s).Error
}

// ListCustomRules 分页查询自定义规则。
func (r *Repo) ListCustomRules(query *wafdata.WafRuleQuery) ([]wafdata.WafCustomRule, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	q := dbx.Model(&wafdata.WafCustomRule{})
	if strings.Compare(query.Enabled, ``) != 0 && strings.Compare(query.Enabled, `all`) != 0 {
		q = q.Where(`enabled = ?`, query.Enabled)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, size := query.Page, query.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	rows := []wafdata.WafCustomRule{}
	if err := q.Order(`id DESC`).Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// GetCustomRule 按 id 读取自定义规则。
func (r *Repo) GetCustomRule(id uint) (*wafdata.WafCustomRule, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &wafdata.WafCustomRule{}
	if err := dbx.First(m, id).Error; err != nil {
		return nil, err
	}
	return m, nil
}

// CreateCustomRule 新增自定义规则，回填主键。
func (r *Repo) CreateCustomRule(m *wafdata.WafCustomRule) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	m.Created, m.Updated = now, now
	m.Id = 0
	return dbx.Create(m).Error
}

// UpdateCustomRule 更新自定义规则。
func (r *Repo) UpdateCustomRule(m *wafdata.WafCustomRule) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// DeleteCustomRule 删除自定义规则。
func (r *Repo) DeleteCustomRule(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&wafdata.WafCustomRule{}, id).Error
}

// CountCustomRules 自定义规则条数（状态概览用）。
func (r *Repo) CountCustomRules() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var n int64
	if err := dbx.Model(&wafdata.WafCustomRule{}).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// ListSiteRules 站点级规则（按 site_uuid 建索引）。
func (r *Repo) ListSiteRules() ([]wafdata.WafSiteRule, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []wafdata.WafSiteRule{}
	if err := dbx.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetSiteRule 按站点 uuid 读取站点规则。
func (r *Repo) GetSiteRule(siteUuid string) (*wafdata.WafSiteRule, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &wafdata.WafSiteRule{}
	if err := dbx.Where(`site_uuid = ?`, siteUuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // 未绑定：返回 nil
		}
		return nil, err
	}
	return m, nil
}

// SaveSiteRule 保存站点级规则（按 site_uuid upsert）。
func (r *Repo) SaveSiteRule(m *wafdata.WafSiteRule) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	if m.Id == 0 {
		existing, err := r.GetSiteRule(m.SiteUuid)
		if err != nil {
			return err
		}
		if existing != nil {
			m.Id = existing.Id
			m.Created = existing.Created
		} else {
			m.Created = now
		}
	}
	m.Updated = now
	return dbx.Save(m).Error
}
