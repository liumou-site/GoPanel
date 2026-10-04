// migrate_upstream_bind.go 一次性数据迁移：旧版后端节点 → 节点资源 + 绑定关系。
//
// 旧模型中节点行内嵌 upstream_id（节点属于唯一上游）并自带 weight/backup；
// 新模型节点是全局基础资源（upstream_node 去掉 upstream_id 语义），
// 上游经 upstream_node_bind 绑定节点，权重/备用在绑定上配置。
//
// 迁移口径：仅当遗留列 upstream_id 仍存在且存在未迁移行（upstream_id != 0）
// 时执行——逐行生成绑定（weight/backup 原值迁移，空值走默认），随后清零
// 遗留列防止重启后重复迁移。全新安装建表时已无该列，直接跳过。
package store

import (
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"go.uber.org/zap"
)

// legacyNodeRow 旧版 upstream_node 行中参与迁移的字段
// （新结构体已不含这些列，用裸结构直读，避免依赖遗留模型定义）。
type legacyNodeRow struct {
	Id         uint   `gorm:"column:id"`
	UpstreamId uint   `gorm:"column:upstream_id"`
	Weight     int    `gorm:"column:weight"`
	Backup     string `gorm:"column:backup"`
}

// migrateLegacyUpstreamNodes 迁移旧节点行为绑定关系（幂等：迁移后清零遗留列）。
func migrateLegacyUpstreamNodes(db *gorm.DB) error {
	// 遗留列不存在（全新安装 / 已迁移并清列）→ 跳过
	if !db.Migrator().HasColumn(`upstream_node`, `upstream_id`) {
		logger.DBInit(`上游节点绑定迁移跳过：无遗留 upstream_id 列`)
		return nil
	}
	rows := []legacyNodeRow{}
	if err := db.Raw(`SELECT id, upstream_id, weight, backup FROM upstream_node WHERE upstream_id IS NOT NULL AND upstream_id != 0`).Scan(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		logger.DBInit(`上游节点绑定迁移跳过：无待迁移的遗留节点行`)
		return nil
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			bind := upstreamdata.NodeBind{
				UpstreamId: row.UpstreamId,
				NodeId:     row.Id,
				Weight:     row.Weight,
				Backup:     row.Backup,
			}
			bind.ApplyDefaults()
			if err := tx.Create(&bind).Error; err != nil {
				return err
			}
		}
		// 清零遗留列：既是迁移完成标记，也防止绑定被删后重启触发重复迁移
		return tx.Exec(`UPDATE upstream_node SET upstream_id = 0 WHERE upstream_id IS NOT NULL AND upstream_id != 0`).Error
	})
	if err != nil {
		return err
	}
	logger.DBInit(`上游节点绑定迁移完成`,
		zap.Int(`rows`, len(rows)), zap.String(`table`, `upstream_node_bind`))
	return nil
}
