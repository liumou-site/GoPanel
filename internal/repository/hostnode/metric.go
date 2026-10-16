// metric.go 节点性能时序样本仓储（表 node_metric）。
//
// 与 hostnode.go 同包同类型（*Repo）跨文件扩展：节点域只有一份数据访问入口，
// service 层不必为时序数据多持一个仓储字段。
package hostnode

import (
	"time"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// metricBatchSize 批量插入的批大小（一轮采样最多几十行，留足余量即可）。
const metricBatchSize = 200

// SaveMetrics 批量写入样本（同一批共用一次事务；空切片视为成功）。
func (r *Repo) SaveMetrics(rows []*hostnodedata.NodeMetric) error {
	if len(rows) == 0 {
		return nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	now := util.ToUint(time.Now().Unix())
	for _, row := range rows {
		row.Created = now
	}
	return dbx.CreateInBatches(rows, metricBatchSize).Error
}

// ListMetrics 取指定节点在 [from, to] 内的样本（按采集时间升序）。
func (r *Repo) ListMetrics(uuid string, from, to uint) ([]*hostnodedata.NodeMetric, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*hostnodedata.NodeMetric{}
	if err := dbx.
		Where(`node_uuid = ? AND collected_at >= ? AND collected_at <= ?`, uuid, from, to).
		Order(`collected_at ASC`).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// DeleteMetricsBefore 清理早于 before 的样本，返回删除行数。
func (r *Repo) DeleteMetricsBefore(before uint) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	tx := dbx.Where(`collected_at < ?`, before).Delete(&hostnodedata.NodeMetric{})
	return tx.RowsAffected, tx.Error
}

// DeleteMetricsByNode 清理指定节点的全部样本（节点删除时调用），返回删除行数。
func (r *Repo) DeleteMetricsByNode(uuid string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	tx := dbx.Where(`node_uuid = ?`, uuid).Delete(&hostnodedata.NodeMetric{})
	return tx.RowsAffected, tx.Error
}
