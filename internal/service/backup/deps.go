// deps.go 备份中心对其它域服务的引用与通用小工具。
package backup

import (
	"encoding/json"

	dbsvc "cnb.cool/liumou178/GoPanel/internal/service/database"
)

// dbSvc 返回数据库管理服务单例（dump / 恢复引擎复用）。
func dbSvc() *dbsvc.Service { return dbsvc.Svc }

// jsonMarshal JSON 序列化。
func jsonMarshal(v interface{}) ([]byte, error) { return json.Marshal(v) }
