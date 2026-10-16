// Package firewall 防火墙域数据仓储。
//
// 当前只承载端口转发规则（port_forward 表）的 CRUD；防火墙规则本身不落库
// （读的是系统实时规则集），与旧版保持一致的边界。
package firewall

import (
	"errors"
	"time"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// Repo 端口转发数据访问。
type Repo struct{}

// New 创建端口转发文仓储。
func New() *Repo { return &Repo{} }

// Ready 数据库连接是否就绪。
func (r *Repo) Ready() error {
	_, err := store.GetDB()
	return err
}

// Create 新增端口转发规则。
func (r *Repo) Create(m *firewalldata.PortForwardRecord) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	m.Updated = m.Created
	return dbx.Create(m).Error
}

// Update 全量更新端口转发规则。
func (r *Repo) Update(m *firewalldata.PortForwardRecord) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// UpdateRuntime 更新运行态字段（enabled / pid / last_error / unit_name）。
//
// 刻意用 map 精确指定列：规则的「配置五要素」与「运行态」更新路径不同
// （一个是用户编辑，一个是启停/恢复回写），Save 全量写回会把并发编辑的
// 配置字段覆盖回旧值。
func (r *Repo) UpdateRuntime(p *firewalldata.RuntimeUpdate) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&firewalldata.PortForwardRecord{}).Where(`uuid = ?`, p.Uuid).
		Updates(map[string]interface{}{
			`enabled`:      p.Enabled,
			`pid`:          p.PID,
			`last_error`:   p.LastError,
			`unit_name`:    p.UnitName,
			`persist_mode`: p.PersistMode,
		}).Error
}

// GetByUuid 按 uuid 取单条规则；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetByUuid(uuid string) (*firewalldata.PortForwardRecord, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &firewalldata.PortForwardRecord{}
	if err := dbx.Where(`uuid = ?`, uuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// GetBySrcPort 按「协议 + 源端口」取规则（占用预检：同一端口同一协议只允许一条）。
func (r *Repo) GetBySrcPort(protocol, srcPort string) (*firewalldata.PortForwardRecord, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &firewalldata.PortForwardRecord{}
	err = dbx.Where(`protocol = ? AND src_port = ?`, protocol, srcPort).First(m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return m, nil
}

// List 全部规则（按创建顺序；规则数为个位数到几十条，无需分页）。
func (r *Repo) List() ([]*firewalldata.PortForwardRecord, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*firewalldata.PortForwardRecord{}
	if err := dbx.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// Delete 按 uuid 删除规则。
func (r *Repo) Delete(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&firewalldata.PortForwardRecord{}).Error
}
