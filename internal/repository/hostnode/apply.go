// apply.go 节点接入申请的数据访问（表 node_apply）。
package hostnode

import (
	"errors"
	"strings"
	"time"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// CreateApply 新增接入申请。
func (r *Repo) CreateApply(m *hostnodedata.NodeApply) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(time.Now().Unix())
	m.Id = 0
	return dbx.Create(m).Error
}

// UpdateApply 全量更新接入申请。
func (r *Repo) UpdateApply(m *hostnodedata.NodeApply) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// GetApplyByUuid 按申请 ID 取单条；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetApplyByUuid(uuid string) (*hostnodedata.NodeApply, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &hostnodedata.NodeApply{}
	if err := dbx.Where(`uuid = ?`, uuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// GetApplyByRequestId 按子节点幂等键取单条；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetApplyByRequestId(requestId string) (*hostnodedata.NodeApply, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &hostnodedata.NodeApply{}
	if err := dbx.Where(`request_id = ?`, requestId).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// ListApplies 分页查询接入申请（按创建时间倒序，最新申请排在最前）。
func (r *Repo) ListApplies(q *hostnodedata.ApplyQuery) ([]*hostnodedata.NodeApply, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := dbx.Model(&hostnodedata.NodeApply{})
	if q != nil && strings.Compare(q.Status, ``) != 0 {
		db = db.Where(`status = ?`, q.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if q != nil && q.Size > 0 {
		db = db.Offset((q.Page - 1) * q.Size).Limit(q.Size)
	}
	rows := []*hostnodedata.NodeApply{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// CountPendingApplies 待审批申请数量（首页统计用）。
func (r *Repo) CountPendingApplies() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&hostnodedata.NodeApply{}).
		Where(`status = ?`, hostnodedata.ApplyPending).Count(&total).Error
	return total, err
}

// DeleteAppliesByNode 删除指向某节点的申请记录。
//
// 节点被删除时调用：API Key 随节点记录一并失效，申请记录也不再保留，
// 保证「Key 只能随节点删除而失效，且不可复用」。
func (r *Repo) DeleteAppliesByNode(nodeUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`node_uuid = ?`, nodeUuid).Delete(&hostnodedata.NodeApply{}).Error
}

// ReplacePendingByAddress 把同地址、同申请凭据（secret_hash 一致）的其它待审批申请标为已拒绝。
//
// 同一台机器重复点「申请接入」会不断产生新申请：只保留最新一张，
// 避免主节点管理员面对一列重复条目。
//
// 必须同时匹配 secret_hash：address 是申请方自报字段，若仅按地址匹配，
// 任何人提交一条同地址申请就能把他人（含已通过审批的合法节点）的待审批记录作废（SEC-03）。
func (r *Repo) ReplacePendingByAddress(address, secretHash, keepUuid string) error {
	if strings.Compare(address, ``) == 0 || strings.Compare(secretHash, ``) == 0 {
		return nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&hostnodedata.NodeApply{}).
		Where(`address = ? AND secret_hash = ? AND status = ? AND uuid <> ?`,
			address, secretHash, hostnodedata.ApplyPending, keepUuid).
		Updates(map[string]interface{}{
			`status`:  hostnodedata.ApplyRejected,
			`remark`:  `同地址重复申请已被新申请替换`,
			`updated`: util.ToUint(time.Now().Unix()),
		}).Error
}
