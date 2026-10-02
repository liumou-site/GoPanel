// store_database.go 商店应用的数据库关联（声明层）：[database] 单组与
// [[databases]] 多组段解析、变量名绑定与取值校验。多组用于一个应用同时
// 关联多类实例（如堡垒机同时关联 PostgreSQL 与 Redis）。
// 安装期的实例选择与创建见 store_database_install.go。
package service

import (
	"fmt"
	"regexp"
	"strings"

	databasemodel "cnb.cool/liumou.site/GoPanel/internal/model/database"
)

// storeDatabaseEnvDefaults 连接信息五个槽位的默认变量名：
// 应用未在 [database.env] 绑定时，对应槽位回退到这些内置名。
var storeDatabaseEnvDefaults = map[string]string{
	`host`:     `DB_HOST`,
	`port`:     `DB_PORT`,
	`name`:     `DB_NAME`,
	`user`:     `DB_USER`,
	`password`: `DB_PASSWORD`,
}

// storeDBEnvNamePattern 绑定变量名取值规则（合法环境变量标识符）
var storeDBEnvNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// 关联创建的库/账号取值规则：
//   - 库名/用户名：字母数字下划线（库名最长 64，用户名最长 32）；
//   - 密码：仅字母数字（8-64 位），规避 compose ${} 插值、.env 注释与 SQL 转义三类问题。
var (
	storeDBNamePattern     = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
	storeDBUserPattern     = regexp.MustCompile(`^[a-zA-Z0-9_]{1,32}$`)
	storeDBPasswordPattern = regexp.MustCompile(`^[A-Za-z0-9]{8,64}$`)
)

// normalizeStoreDatabases 规范化数据库关联声明：兼容 [database] 单组写法与
// [[databases]] 多组写法（一个应用需要同时关联多类实例时使用，如堡垒机同时
// 关联 PostgreSQL 与 Redis），两者不允许同时声明。未声明返回 nil。
func normalizeStoreDatabases(raw *appFileRaw, ident string) ([]*StoreDatabase, error) {
	if raw.Database != nil && len(raw.Databases) > 0 {
		return nil, fmt.Errorf(`[database] 与 [[databases]] 只能声明其一（单组用 [database]，多组用 [[databases]]）`)
	}
	raws := raw.Databases
	if raw.Database != nil {
		raws = []appDatabaseRaw{*raw.Database}
	}
	groups := make([]*StoreDatabase, 0, len(raws))
	for i := range raws {
		group, err := normalizeStoreDatabase(&raws[i], ident)
		if err != nil {
			return nil, err
		}
		if group != nil {
			groups = append(groups, group)
		}
	}
	if len(groups) == 0 {
		return nil, nil
	}
	if len(groups) > 1 {
		if err := rejectStoreDatabaseVarConflict(groups); err != nil {
			return nil, err
		}
	}
	return groups, nil
}

// normalizeStoreDatabase 规范化单组 [database] / [[databases]] 声明；空组返回 nil。
// types 仅允许 mysql / mariadb / postgresql / redis / valkey
// （mariadb 归 mysql 组、valkey 归 redis 组，同组实例互相兼容），空缺省 mysql/mariadb；
// 声明了 name 时立即校验，空则由安装期取应用 ident。
func normalizeStoreDatabase(raw *appDatabaseRaw, ident string) (*StoreDatabase, error) {
	if raw == nil {
		return nil, nil
	}
	types := make([]string, 0, len(raw.Types)+1)
	if t := strings.ToLower(strings.TrimSpace(raw.Type)); t != `` {
		types = append(types, t)
	}
	for _, t := range raw.Types {
		types = append(types, strings.ToLower(strings.TrimSpace(t)))
	}
	seen := map[string]bool{}
	final := make([]string, 0, len(types))
	for _, t := range types {
		if t == `` || seen[t] {
			continue
		}
		if !storeDatabaseTypeAllowed(t) {
			return nil, fmt.Errorf(`[database] types 不支持的数据库类型 %q（仅允许 mysql / mariadb / postgresql / redis / valkey）`, t)
		}
		seen[t] = true
		final = append(final, t)
	}
	if len(final) == 0 {
		final = []string{databasemodel.TypeMySQL, databasemodel.TypeMariaDB}
	}
	name := strings.TrimSpace(raw.Name)
	if name == `` {
		name = strings.TrimSpace(ident)
	}
	if name != `` && !storeDBNamePattern.MatchString(name) {
		return nil, fmt.Errorf(`[database] name %q 不合法（仅允许字母、数字、下划线，最长 64 字符）`, raw.Name)
	}
	env, err := normalizeStoreDatabaseEnv(raw.Env)
	if err != nil {
		return nil, err
	}
	return &StoreDatabase{Types: final, Name: name, Required: raw.Required, Env: env}, nil
}

// normalizeStoreDatabaseEnv 规范化连接信息绑定的变量名：
// 空槽位保持空（安装期回退默认名 DB_*）；声明的名字必须是合法环境变量
// 标识符，且不同槽位不允许绑定同一个变量名（否则同名变量值会互相冲突）。
func normalizeStoreDatabaseEnv(raw *appDatabaseEnvRaw) (StoreDatabaseEnv, error) {
	env := StoreDatabaseEnv{}
	if raw == nil {
		return env, nil
	}
	declared := map[string]bool{}
	for slot, name := range map[string]string{
		`host`:     strings.TrimSpace(raw.Host),
		`port`:     strings.TrimSpace(raw.Port),
		`name`:     strings.TrimSpace(raw.Name),
		`user`:     strings.TrimSpace(raw.User),
		`password`: strings.TrimSpace(raw.Password),
	} {
		if name == `` {
			continue
		}
		if !storeDBEnvNamePattern.MatchString(name) {
			return env, fmt.Errorf(`[database.env] %s 绑定的变量名 %q 不合法（须为字母、数字、下划线组成的环境变量名）`, slot, name)
		}
		if declared[name] {
			return env, fmt.Errorf(`[database.env] 变量名 %q 被多个参数绑定，请检查 host / port / name / user / password`, name)
		}
		declared[name] = true
		switch slot {
		case `host`:
			env.Host = name
		case `port`:
			env.Port = name
		case `name`:
			env.Name = name
		case `user`:
			env.User = name
		case `password`:
			env.Password = name
		}
	}
	return env, nil
}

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
		if name != `` {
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
		if values[slot] == `` {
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
		if databasemodel.NormalizeType(t) != databasemodel.TypeRedis {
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
		databasemodel.TypePostgresql, databasemodel.TypeRedis, `valkey`:
		return true
	default:
		return false
	}
}

// storeTypeAllowed 判断实例类型是否在应用声明的可关联类型内
// （mariadb 与 mysql、valkey 与 redis 归同组，声明任一即可关联两者）
func storeTypeAllowed(instanceType string, allowed []string) bool {
	normalized := databasemodel.NormalizeType(instanceType)
	for _, t := range allowed {
		if databasemodel.NormalizeType(t) == normalized {
			return true
		}
	}
	return false
}

// StoreDatabaseDefaultName 返回关联库的默认库名：声明值 → 应用 ident
func StoreDatabaseDefaultName(spec *StoreAppSpec, group *StoreDatabase) string {
	if group != nil && group.Name != `` {
		return group.Name
	}
	return spec.Ident
}
