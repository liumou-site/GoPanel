// store_database_vars.go 数据库关联的变量注入绑定层：连接信息五槽位的
// 变量名解析（声明绑定优先、回退 DB_* 默认名）、值绑定（空槽位不注入）与
// 多组/参数冲突校验。声明层的解析与规范化见 store_database.go。
package service

import (
	"fmt"
	"strings"

	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// storeDatabaseVarNames 返回五个槽位最终生效的变量名（声明值优先，回退默认名）
func storeDatabaseVarNames(db *StoreDatabase) map[string]string {
	names := make(map[string]string, len(storeDatabaseEnvDefaults))
	for slot, name := range storeDatabaseEnvDefaults {
		names[slot] = name
	}
	if db == nil {
		return names
	}
	for slot, name := range map[string]string{
		`host`:     db.Env.Host,
		`port`:     db.Env.Port,
		`name`:     db.Env.Name,
		`user`:     db.Env.User,
		`password`: db.Env.Password,
	} {
		if strings.Compare(name, ``) != 0 {
			names[slot] = name
		}
	}
	return names
}

// buildStoreDatabaseVars 把连接信息的值绑定到应用声明的变量名上
// （values 的键为槽位名 host / port / name / user / password）。
// 值为空的槽位不注入：SQL 类库五槽均有值；Redis/valkey 关联没有库与账号
// 概念，name / user 槽位为空（免密实例的 password 亦为空），注入空串变量
// 会覆盖应用镜像内的合理缺省值。
func buildStoreDatabaseVars(db *StoreDatabase, values map[string]string) map[string]string {
	vars := make(map[string]string, len(storeDatabaseEnvDefaults))
	for slot, name := range storeDatabaseVarNames(db) {
		if strings.Compare(values[slot], ``) == 0 {
			continue
		}
		vars[name] = values[slot]
	}
	return vars
}

// rejectStoreDatabaseOptionConflict 声明了数据库关联的应用不允许定义与注入变量
// 同名的安装参数（默认 DB_* 及各组绑定的变量名），否则渲染时会被覆盖
func rejectStoreDatabaseOptionConflict(options []StoreOption, groups []*StoreDatabase) error {
	reserved := map[string]bool{}
	for _, group := range groups {
		for _, name := range storeDatabaseVarNames(group) {
			reserved[name] = true
		}
	}
	for _, opt := range options {
		if reserved[opt.Key] {
			return fmt.Errorf(`安装参数 %s 与数据库注入变量冲突，请在 [database.env] 之外改名或直接引用该变量`,
				opt.Key)
		}
	}
	return nil
}

// rejectStoreDatabaseVarConflict 多组关联时校验各组注入变量名互不冲突：
// SQL 组可能注入全部五槽，恒为 Redis/valkey 的组只注入 host / port / password
// 三槽（name / user 槽位恒为空不注入）；不同组占用同一个变量名时拒绝。
func rejectStoreDatabaseVarConflict(groups []*StoreDatabase) error {
	owner := map[string]int{}
	for i, group := range groups {
		for _, slot := range storeDatabaseInjectableSlots(group) {
			name := storeDatabaseVarNames(group)[slot]
			if prev, ok := owner[name]; ok && prev != i {
				return fmt.Errorf(`第 %d 组与第 %d 组的数据库注入变量名 %s 冲突，请在 [[databases.env]] 中为不同组绑定不同的变量名`,
					prev+1, i+1, name)
			}
			owner[name] = i
		}
	}
	return nil
}

// storeDatabaseInjectableSlots 返回该组实际会注入值的槽位集合：
// 恒为 Redis/valkey 的组没有库与账号概念（仅 host / port / password），
// 其余组（含 SQL 与 redis 混合声明，安装期才确定实例类型）按五槽保守处理。
func storeDatabaseInjectableSlots(group *StoreDatabase) []string {
	if storeDatabaseGroupRedisOnly(group) {
		return []string{`host`, `port`, `password`}
	}
	return []string{`host`, `port`, `name`, `user`, `password`}
}

// storeDatabaseGroupRedisOnly 判断该组声明的类型是否全部为 Redis/valkey
func storeDatabaseGroupRedisOnly(group *StoreDatabase) bool {
	if len(group.Types) == 0 {
		return false
	}
	for _, t := range group.Types {
		if strings.Compare(databasemodel.NormalizeType(t), databasemodel.TypeRedis) != 0 {
			return false
		}
	}
	return true
}

// storeDatabaseTypeAllowed 校验 [database] types 取值（声明值保留原文，
// 安装期经 NormalizeType 归组比较：mariadb↔mysql、valkey↔redis 互相兼容）
func storeDatabaseTypeAllowed(t string) bool {
	switch t {
	case databasemodel.TypeMySQL, databasemodel.TypeMariaDB,
		databasemodel.TypePostgresql, databasemodel.TypeRedis, databasemodel.TypeValkey:
		return true
	default:
		return false
	}
}
