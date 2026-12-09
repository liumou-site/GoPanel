// store_redis.go 商店应用安装的 Redis/valkey 联动：连通性确认。
//
// Redis/valkey 没有独立的库与账号概念（逻辑库 0-15 无需创建，ACL 不在面板
// 管理范围），关联实例时不创建任何资源：应用直接以实例的访问密码（requirepass）
// 连接，安装期仅确认实例可达，避免把连不通的连接信息注入应用编排。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// StoreRedisEnsure 商店应用关联 Redis/valkey 实例（幂等，不创建资源）：
// 读取实例运行状态确认连通；实例免密（requirepass 为空）时同样可达即通过。
func (s *Service) StoreRedisEnsure(instance *database.Database) error {
	if instance == nil {
		return ErrNotFound
	}
	if strings.Compare(database.NormalizeType(instance.Type), database.TypeRedis) != 0 {
		return ErrUnsupportedType
	}
	executor, err := redisExecFrom(instance)
	if err != nil {
		return err
	}
	_, err = executor.Status()
	return err
}
