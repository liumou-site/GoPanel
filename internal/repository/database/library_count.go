// library_count.go 库记录跨类型汇总统计。
//
// 从 library.go 拆出：库记录仓储按类型分文件后，跨类型的聚合口径单独成篇，
// 免得两边任何一处改动都要去挤同一个文件的行数上限。
package database

import (
	dbmodel "cnb.cool/liumou178/GoPanel/internal/model/database"

	"cnb.cool/liumou178/GoPanel/internal/store"
)

// CountLibraries 统计全部纳管实例内的库记录总数（MySQL / PostgreSQL / MongoDB 三类合计）。
//
// 首页「应用数据库」卡片的口径：纳管实例里一共有多少个库，
// 与「实例数量」（db_database）和「商店收录应用数」都不是一回事。
// Redis / Valkey 的逻辑库不落库（由服务端固定 0-15 号库承载），不参与统计。
func CountLibraries() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	models := []any{
		&dbmodel.DatabaseMysql{},
		&dbmodel.DatabasePostgresql{},
		&dbmodel.DatabaseMongodb{},
	}
	var total int64
	for _, model := range models {
		var n int64
		if err := dbx.Model(model).Count(&n).Error; err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}
