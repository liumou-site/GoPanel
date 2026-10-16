// join.go 节点注册令牌（node_join）的数据访问。
//
// 与 hostnode.go 分离：这里是「待领取的入场券」的存取，语义围绕
// 签发 / 列举 / 消费 / 作废，与节点实体（host_node）的查询无关。
package hostnode

import (
	"time"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// CreateJoin 签发一枚注册令牌。
func (r *Repo) CreateJoin(m *hostnodedata.NodeJoin) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(time.Now().Unix())
	m.Id = 0
	return dbx.Create(m).Error
}

// ListJoins 列举全部注册令牌（按签发顺序；规模为「签发过多少枚」，必然很小）。
func (r *Repo) ListJoins() ([]*hostnodedata.NodeJoin, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*hostnodedata.NodeJoin{}
	if err := dbx.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// UpdateJoin 全量更新注册令牌（消费回写 used_at / node_uuid）。
func (r *Repo) UpdateJoin(m *hostnodedata.NodeJoin) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// DeleteJoin 按 uuid 删除注册令牌。
func (r *Repo) DeleteJoin(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&hostnodedata.NodeJoin{}).Error
}

// DeleteJoinsByNode 删除某节点已消费的注册令牌（重置令牌 / 删除节点时调用）。
//
// 为什么必须删：消费过的令牌行仍指向该节点，同一枚旧命令重复执行会走
// 「刷新既有节点」路径把节点重新拉回线——重置令牌要的就是旧令牌彻底失效。
func (r *Repo) DeleteJoinsByNode(nodeUuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`node_uuid = ?`, nodeUuid).Delete(&hostnodedata.NodeJoin{}).Error
}
